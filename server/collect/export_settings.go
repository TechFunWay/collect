package collect

import (
	"fmt"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"smallgo/server/config"
	"smallgo/server/database"
	"smallgo/server/logger"
	"smallgo/server/response"
	"smallgo/server/scheduler"
	"smallgo/server/sysconfig"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	cfgAutoExportEnabled      = "auto_export_enabled"
	cfgAutoExportTime         = "auto_export_time"
	cfgAutoExportDays         = "auto_export_days"
	cfgAutoExportScope        = "auto_export_scope"
	cfgAutoExportKeepDays     = "auto_export_keep_days"
	cfgAutoExportEmailEnabled = "auto_export_email_enabled"
	cfgMailProvider           = "mail_provider"
	cfgMailFromAddress        = "mail_from_address"
	cfgMailFromName           = "mail_from_name"
	cfgMailToAddress          = "mail_to_address"
	cfgMailHost               = "mail_host"
	cfgMailPort               = "mail_port"
	cfgMailAuthCode           = "smtp_auth_code"
	cfgAutoExportLastAt       = "auto_export_last_at"
	cfgAutoExportLastStatus   = "auto_export_last_status"
	cfgAutoExportLastError    = "auto_export_last_error"
	cfgManualExportLastAt     = "manual_export_last_at"
	cfgManualExportLastStatus = "manual_export_last_status"
	cfgManualExportLastError  = "manual_export_last_error"
)

var exportTimePattern = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

func allExportDays() []int {
	days := make([]int, 31)
	for i := range days {
		days[i] = i + 1
	}
	return days
}

func normalizeExportDays(days []int) ([]int, error) {
	if len(days) == 0 {
		return allExportDays(), nil
	}
	seen := make(map[int]struct{}, len(days))
	for _, day := range days {
		if day < 0 || day > 31 {
			return nil, fmt.Errorf("导出日期须在 0 到 31 之间")
		}
		seen[day] = struct{}{}
	}
	normalized := make([]int, 0, len(seen))
	for day := range seen {
		normalized = append(normalized, day)
	}
	sort.Ints(normalized)
	return normalized, nil
}

func exportDaysString(days []int) string {
	normalized, err := normalizeExportDays(days)
	if err != nil {
		normalized = allExportDays()
	}
	parts := make([]string, 0, len(normalized))
	for _, day := range normalized {
		parts = append(parts, strconv.Itoa(day))
	}
	return strings.Join(parts, ",")
}

func parseExportDays(value string) []int {
	if strings.TrimSpace(value) == "" {
		return allExportDays()
	}
	seen := make(map[int]struct{})
	for _, part := range strings.Split(value, ",") {
		day, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || day < 0 || day > 31 {
			continue
		}
		seen[day] = struct{}{}
	}
	if len(seen) == 0 {
		return allExportDays()
	}
	days := make([]int, 0, len(seen))
	for day := range seen {
		days = append(days, day)
	}
	sort.Ints(days)
	return days
}

func exportDayMatches(now time.Time, days []int) bool {
	if len(days) == 0 {
		days = allExportDays()
	}
	lastDay := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, now.Location()).Day()
	for _, day := range days {
		if day == 0 && now.Day() == lastDay {
			return true
		}
		if day == now.Day() {
			return true
		}
	}
	return false
}

var (
	exportSchedulerDBMu sync.RWMutex
	exportSchedulerDB   *gorm.DB
)

type exportSettings struct {
	Enabled          bool
	Time             string
	Days             []int
	Scope            string
	KeepDays         int
	EmailEnabled     bool
	MailProvider     string
	MailFromAddress  string
	MailFromName     string
	MailToAddress    string
	MailHost         string
	MailPort         int
	MailPassword     string
	LastExportAt     string
	LastExportStatus string
	LastExportError  string
}

type exportMailView struct {
	Provider    string `json:"provider"`
	FromAddress string `json:"from_address"`
	FromName    string `json:"from_name"`
	ToAddress   string `json:"to_address"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Configured  bool   `json:"configured"`
}

type exportSettingsView struct {
	Enabled          bool           `json:"enabled"`
	Time             string         `json:"time"`
	Days             []int          `json:"days"`
	Scope            string         `json:"scope"`
	KeepDays         int            `json:"keep_days"`
	EmailEnabled     bool           `json:"email_enabled"`
	Mail             exportMailView `json:"mail"`
	LastExportAt     string         `json:"last_export_at"`
	LastExportStatus string         `json:"last_export_status"`
	LastExportError  string         `json:"last_export_error"`
}

type exportMailRequest struct {
	Provider    string `json:"provider"`
	FromAddress string `json:"from_address"`
	FromName    string `json:"from_name"`
	ToAddress   string `json:"to_address"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
}

type exportSettingsRequest struct {
	Enabled      bool              `json:"enabled"`
	Time         string            `json:"time"`
	Days         []int             `json:"days"`
	Scope        string            `json:"scope"`
	KeepDays     int               `json:"keep_days"`
	EmailEnabled bool              `json:"email_enabled"`
	Mail         exportMailRequest `json:"mail"`
	MailPassword string            `json:"mail_password"`
}

type exportRunResult struct {
	FileName   string `json:"file_name"`
	Records    int    `json:"records"`
	Emailed    bool   `json:"emailed"`
	EmailError string `json:"email_error,omitempty"`
}

func init() {
	registerExportConfigs()
	scheduler.Register(scheduler.Job{
		Name:     "collect_auto_export",
		Interval: time.Minute,
		Run:      runScheduledExportJob,
	})
}

func registerExportConfigs() {
	defs := []sysconfig.ConfigDef{
		{Key: cfgAutoExportEnabled, Scope: sysconfig.ScopeUser, Type: sysconfig.TypeBool, Default: "false", Internal: true},
		{Key: cfgAutoExportTime, Scope: sysconfig.ScopeUser, Type: sysconfig.TypeString, Default: "20:00", Internal: true},
		{Key: cfgAutoExportDays, Scope: sysconfig.ScopeUser, Type: sysconfig.TypeString, Default: exportDaysString(allExportDays()), Internal: true},
		{Key: cfgAutoExportScope, Scope: sysconfig.ScopeUser, Type: sysconfig.TypeSelect, Default: "month", Options: []string{"month", "all"}, Internal: true},
		{Key: cfgAutoExportKeepDays, Scope: sysconfig.ScopeUser, Type: sysconfig.TypeInt, Default: "30", Internal: true},
		{Key: cfgAutoExportEmailEnabled, Scope: sysconfig.ScopeUser, Type: sysconfig.TypeBool, Default: "false", Internal: true},
		{Key: cfgMailProvider, Scope: sysconfig.ScopeUser, Type: sysconfig.TypeSelect, Default: "qq", Options: []string{"qq", "163", "gmail", "custom"}, Internal: true},
		{Key: cfgMailFromAddress, Scope: sysconfig.ScopeUser, Type: sysconfig.TypeString, Default: "", Internal: true},
		{Key: cfgMailFromName, Scope: sysconfig.ScopeUser, Type: sysconfig.TypeString, Default: "搜集通", Internal: true},
		{Key: cfgMailToAddress, Scope: sysconfig.ScopeUser, Type: sysconfig.TypeString, Default: "", Internal: true},
		{Key: cfgMailHost, Scope: sysconfig.ScopeUser, Type: sysconfig.TypeString, Default: "", Internal: true},
		{Key: cfgMailPort, Scope: sysconfig.ScopeUser, Type: sysconfig.TypeInt, Default: "465", Internal: true},
		{Key: cfgMailAuthCode, Scope: sysconfig.ScopeUser, Type: sysconfig.TypeString, Default: "", Internal: true, Secret: true},
		{Key: cfgAutoExportLastAt, Scope: sysconfig.ScopeUser, Type: sysconfig.TypeString, Default: "", Internal: true},
		{Key: cfgAutoExportLastStatus, Scope: sysconfig.ScopeUser, Type: sysconfig.TypeString, Default: "", Internal: true},
		{Key: cfgAutoExportLastError, Scope: sysconfig.ScopeUser, Type: sysconfig.TypeString, Default: "", Internal: true},
		{Key: cfgManualExportLastAt, Scope: sysconfig.ScopeUser, Type: sysconfig.TypeString, Default: "", Internal: true},
		{Key: cfgManualExportLastStatus, Scope: sysconfig.ScopeUser, Type: sysconfig.TypeString, Default: "", Internal: true},
		{Key: cfgManualExportLastError, Scope: sysconfig.ScopeUser, Type: sysconfig.TypeString, Default: "", Internal: true},
	}
	for _, def := range defs {
		sysconfig.RegisterConfig(def)
	}
}

func setExportSchedulerDB(db *gorm.DB) {
	exportSchedulerDBMu.Lock()
	exportSchedulerDB = db
	exportSchedulerDBMu.Unlock()
}

func getExportSchedulerDB() *gorm.DB {
	exportSchedulerDBMu.RLock()
	defer exportSchedulerDBMu.RUnlock()
	return exportSchedulerDB
}

func exportConfigString(db *gorm.DB, userID uint, key, fallback string) string {
	value, err := sysconfig.GetConfig(db, key, userID)
	if err != nil || value == "" {
		return fallback
	}
	return value
}

func loadExportSettings(db *gorm.DB, userID uint) (exportSettings, error) {
	settings := exportSettings{
		Enabled:          exportConfigString(db, userID, cfgAutoExportEnabled, "false") == "true",
		Time:             exportConfigString(db, userID, cfgAutoExportTime, "20:00"),
		Days:             parseExportDays(exportConfigString(db, userID, cfgAutoExportDays, exportDaysString(allExportDays()))),
		Scope:            exportConfigString(db, userID, cfgAutoExportScope, "month"),
		EmailEnabled:     exportConfigString(db, userID, cfgAutoExportEmailEnabled, "false") == "true",
		MailProvider:     exportConfigString(db, userID, cfgMailProvider, "qq"),
		MailFromAddress:  strings.TrimSpace(exportConfigString(db, userID, cfgMailFromAddress, "")),
		MailFromName:     strings.TrimSpace(exportConfigString(db, userID, cfgMailFromName, "搜集通")),
		MailToAddress:    strings.TrimSpace(exportConfigString(db, userID, cfgMailToAddress, "")),
		MailHost:         strings.TrimSpace(exportConfigString(db, userID, cfgMailHost, "")),
		MailPassword:     exportConfigString(db, userID, cfgMailAuthCode, ""),
		LastExportAt:     exportConfigString(db, userID, cfgAutoExportLastAt, ""),
		LastExportStatus: exportConfigString(db, userID, cfgAutoExportLastStatus, ""),
		LastExportError:  exportConfigString(db, userID, cfgAutoExportLastError, ""),
	}
	if !exportTimePattern.MatchString(settings.Time) {
		settings.Time = "20:00"
	}
	if settings.Scope != "month" && settings.Scope != "all" {
		settings.Scope = "month"
	}
	if days, err := strconv.Atoi(exportConfigString(db, userID, cfgAutoExportKeepDays, "30")); err == nil && days >= 0 && days <= 365 {
		settings.KeepDays = days
	} else {
		settings.KeepDays = 30
	}
	if port, err := strconv.Atoi(exportConfigString(db, userID, cfgMailPort, "465")); err == nil {
		settings.MailPort = port
	}
	if host, port, ok := mailPreset(settings.MailProvider); ok {
		settings.MailHost = host
		settings.MailPort = port
	}
	if settings.MailFromName == "" {
		settings.MailFromName = "搜集通"
	}
	return settings, nil
}

func (s exportSettings) view() exportSettingsView {
	return exportSettingsView{
		Enabled:      s.Enabled,
		Time:         s.Time,
		Days:         s.Days,
		Scope:        s.Scope,
		KeepDays:     s.KeepDays,
		EmailEnabled: s.EmailEnabled,
		Mail: exportMailView{
			Provider:    s.MailProvider,
			FromAddress: s.MailFromAddress,
			FromName:    s.MailFromName,
			ToAddress:   s.MailToAddress,
			Host:        s.MailHost,
			Port:        s.MailPort,
			Configured:  s.mailConfigured(),
		},
		LastExportAt:     s.LastExportAt,
		LastExportStatus: s.LastExportStatus,
		LastExportError:  s.LastExportError,
	}
}

func handleGetExportSettings(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		settings, err := loadExportSettings(db, currentUserID(c))
		if err != nil {
			response.ErrorInternal(c, "读取导出设置失败")
			return
		}
		response.Success(c, settings.view())
	}
}

func handleUpdateExportSettings(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req exportSettingsRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求格式不正确")
			return
		}
		settings, err := validateExportSettings(req)
		if err != nil {
			response.ErrorBadRequest(c, err.Error())
			return
		}
		if settings.MailProvider == "custom" && c.GetString("role") != "admin" {
			response.ErrorForbidden(c, "自定义 SMTP 仅管理员可配置")
			return
		}
		userID := currentUserID(c)
		if err := saveExportSettings(db, userID, settings, req.MailPassword); err != nil {
			response.ErrorInternal(c, "保存导出设置失败")
			return
		}
		saved, err := loadExportSettings(db, userID)
		if err != nil {
			response.ErrorInternal(c, "读取导出设置失败")
			return
		}
		response.Success(c, saved.view())
	}
}

func validateExportSettings(req exportSettingsRequest) (exportSettings, error) {
	settings := exportSettings{
		Enabled:         req.Enabled,
		Time:            strings.TrimSpace(req.Time),
		Days:            req.Days,
		Scope:           strings.TrimSpace(req.Scope),
		KeepDays:        req.KeepDays,
		EmailEnabled:    req.EmailEnabled,
		MailProvider:    strings.ToLower(strings.TrimSpace(req.Mail.Provider)),
		MailFromAddress: strings.TrimSpace(req.Mail.FromAddress),
		MailFromName:    strings.TrimSpace(req.Mail.FromName),
		MailToAddress:   strings.TrimSpace(req.Mail.ToAddress),
		MailHost:        strings.TrimSpace(req.Mail.Host),
		MailPort:        req.Mail.Port,
	}
	if !exportTimePattern.MatchString(settings.Time) {
		return exportSettings{}, fmt.Errorf("导出时间格式应为 HH:MM")
	}
	days, err := normalizeExportDays(settings.Days)
	if err != nil {
		return exportSettings{}, err
	}
	settings.Days = days
	if settings.Scope != "month" && settings.Scope != "all" {
		return exportSettings{}, fmt.Errorf("导出范围无效")
	}
	if settings.KeepDays < 0 || settings.KeepDays > 365 {
		return exportSettings{}, fmt.Errorf("本地保留天数须在 0 到 365 之间")
	}
	switch settings.MailProvider {
	case "qq", "163", "gmail":
		host, port, _ := mailPreset(settings.MailProvider)
		settings.MailHost = host
		settings.MailPort = port
	case "custom":
		if settings.MailHost == "" || settings.MailPort <= 0 || settings.MailPort > 65535 {
			return exportSettings{}, fmt.Errorf("自定义 SMTP 必须填写有效主机与端口")
		}
		if err := validateSMTPHost(settings.MailHost); err != nil {
			return exportSettings{}, err
		}
	default:
		return exportSettings{}, fmt.Errorf("邮件服务商无效")
	}
	if settings.MailFromName == "" {
		settings.MailFromName = "搜集通"
	}
	if settings.MailFromAddress != "" && !validEmailAddress(settings.MailFromAddress) {
		return exportSettings{}, fmt.Errorf("发件邮箱格式不正确")
	}
	if settings.MailToAddress != "" && !validEmailAddress(settings.MailToAddress) {
		return exportSettings{}, fmt.Errorf("收件邮箱格式不正确")
	}
	if settings.EmailEnabled && (settings.MailFromAddress == "" || settings.MailToAddress == "") {
		return exportSettings{}, fmt.Errorf("开启邮件备份时必须填写发件与收件邮箱")
	}
	return settings, nil
}

func validEmailAddress(address string) bool {
	parsed, err := mail.ParseAddress(address)
	return err == nil && strings.EqualFold(parsed.Address, address)
}

func saveExportSettings(db *gorm.DB, userID uint, settings exportSettings, mailPassword string) error {
	values := map[string]string{
		cfgAutoExportEnabled:      strconv.FormatBool(settings.Enabled),
		cfgAutoExportTime:         settings.Time,
		cfgAutoExportDays:         exportDaysString(settings.Days),
		cfgAutoExportScope:        settings.Scope,
		cfgAutoExportKeepDays:     strconv.Itoa(settings.KeepDays),
		cfgAutoExportEmailEnabled: strconv.FormatBool(settings.EmailEnabled),
		cfgMailProvider:           settings.MailProvider,
		cfgMailFromAddress:        settings.MailFromAddress,
		cfgMailFromName:           settings.MailFromName,
		cfgMailToAddress:          settings.MailToAddress,
		cfgMailHost:               settings.MailHost,
		cfgMailPort:               strconv.Itoa(settings.MailPort),
	}
	return db.Transaction(func(tx *gorm.DB) error {
		for key, value := range values {
			if err := sysconfig.UpdateConfig(tx, key, value, userID); err != nil {
				return err
			}
		}
		if strings.TrimSpace(mailPassword) != "" {
			if err := sysconfig.UpdateConfig(tx, cfgMailAuthCode, mailPassword, userID); err != nil {
				return err
			}
		}
		return nil
	})
}

var exportUserLocks [64]sync.Mutex

func lockUserExport(userID uint) func() {
	mu := &exportUserLocks[uint64(userID)%uint64(len(exportUserLocks))]
	mu.Lock()
	return mu.Unlock
}

type exportRunKind int

const (
	exportRunManual exportRunKind = iota
	exportRunScheduled
)

func handleRunExport(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := currentUserID(c)
		settings, err := loadExportSettings(db, userID)
		if err != nil {
			response.ErrorInternal(c, "读取导出设置失败")
			return
		}
		task, err := createExportTask(db, userID, ExportKindManual, ExportStatusRunning, ExportEmailDisabled)
		if err != nil {
			response.ErrorInternal(c, "创建导出任务失败")
			return
		}
		go executeExportTask(db, task.ID, userID, settings, time.Now(), exportRunManual)
		response.Success(c, gin.H{"task_id": task.ID, "status": ExportStatusRunning})
	}
}

func executeUserExport(db *gorm.DB, userID uint, settings exportSettings, now time.Time, kind exportRunKind) (exportRunResult, error) {
	unlock := lockUserExport(userID)
	defer unlock()

	result, runErr := runUserExportLocked(db, userID, settings, now)
	status, errMessage := exportStatusForResult(runErr, result)
	if writeErr := writeExportStatusByKind(db, userID, now, kind, status, errMessage); writeErr != nil {
		return result, writeErr
	}
	return result, runErr
}

func exportStatusForResult(runErr error, result exportRunResult) (string, string) {
	if runErr != nil {
		return "failed", runErr.Error()
	}
	if result.EmailError != "" {
		return "failed", result.EmailError
	}
	return "success", ""
}

func runUserExport(db *gorm.DB, userID uint, settings exportSettings, now time.Time) (exportRunResult, error) {
	unlock := lockUserExport(userID)
	defer unlock()
	return runUserExportLocked(db, userID, settings, now)
}

func generateUserExportFile(db *gorm.DB, userID uint, settings exportSettings, now time.Time) (string, []byte, int, error) {
	filters := recordFilters{}
	rows, err := findRecordRows(db, userID, filters, "responses.submitted_at ASC, responses.id ASC", 0, 0)
	if err != nil {
		return "", nil, 0, err
	}
	if settings.Scope == "month" {
		start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		rows = filterRecordRowsByMonth(rows, start, start.AddDate(0, 1, 0))
	}
	data, err := buildRecordsXLSX(db, userID, filters, rows, now)
	if err != nil {
		return "", nil, 0, err
	}
	// 直接用 Excel 文件本身做备份：手机端邮件里点开即用，不必再解压压缩包。
	filename := newExportFilename(now)
	if _, err := saveExportFile(userID, now, filename, data); err != nil {
		return "", nil, 0, err
	}
	return filename, data, len(rows), nil
}

func runUserExportLocked(db *gorm.DB, userID uint, settings exportSettings, now time.Time) (exportRunResult, error) {
	filename, data, records, err := generateUserExportFile(db, userID, settings, now)
	if err != nil {
		return exportRunResult{}, err
	}
	result := exportRunResult{FileName: filename, Records: records}
	if settings.EmailEnabled {
		if !settings.mailConfigured() {
			result.EmailError = "邮件配置不完整"
		} else {
			subject := fmt.Sprintf("搜集通数据备份 %s", now.Format("2006-01-02"))
			body := fmt.Sprintf("共导出 %d 条搜集记录，附件为 Excel 文件，可直接打开。", records)
			if err := sendMail(settings.smtpConfig(), subject, body, filename, data); err != nil {
				result.EmailError = err.Error()
			} else {
				result.Emailed = true
			}
		}
	}
	return result, nil
}

var exportFileSequence uint64

func newExportFilename(now time.Time) string {
	sequence := atomic.AddUint64(&exportFileSequence, 1)
	return fmt.Sprintf("搜集记录-%s-%d-%d.xlsx", now.Format("20060102-150405"), time.Now().UnixNano(), sequence)
}

func exportsRoot(userID uint) string {
	root := "data"
	if config.C.DataDir != "" {
		root = config.C.DataDir
	}
	return filepath.Join(root, "exports", strconv.FormatUint(uint64(userID), 10))
}

func saveExportFile(userID uint, now time.Time, filename string, data []byte) (string, error) {
	dir := filepath.Join(exportsRoot(userID), now.Format("2006-01"))
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".collect-export-*.tmp")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}()
	if _, err := tmp.Write(data); err != nil {
		return "", err
	}
	if err := tmp.Sync(); err != nil {
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Chmod(tmpName, 0644); err != nil {
		return "", err
	}
	path := filepath.Join(dir, filename)
	if err := os.Rename(tmpName, path); err != nil {
		return "", err
	}
	return path, nil
}

func writeExportStatusByKind(db *gorm.DB, userID uint, now time.Time, kind exportRunKind, status, errMessage string) error {
	atKey, statusKey, errorKey := cfgAutoExportLastAt, cfgAutoExportLastStatus, cfgAutoExportLastError
	if kind == exportRunManual {
		atKey, statusKey, errorKey = cfgManualExportLastAt, cfgManualExportLastStatus, cfgManualExportLastError
	}
	values := map[string]string{
		atKey:     now.Format(time.RFC3339),
		statusKey: status,
		errorKey:  errMessage,
	}
	for key, value := range values {
		if err := sysconfig.UpdateConfig(db, key, value, userID); err != nil {
			return err
		}
	}
	return nil
}

func writeExportStatus(db *gorm.DB, userID uint, now time.Time, status, errMessage string) error {
	return writeExportStatusByKind(db, userID, now, exportRunScheduled, status, errMessage)
}

func runScheduledExportJob() {
	db := getExportSchedulerDB()
	if db == nil {
		return
	}
	if err := runScheduledExports(db, time.Now()); err != nil {
		logger.Error("定时导出失败: %v", err)
	}
}

func scheduledExportSlot(settings exportSettings, now time.Time) (time.Time, bool) {
	if !settings.Enabled || !exportTimePattern.MatchString(settings.Time) {
		return time.Time{}, false
	}
	var hour, minute int
	if _, err := fmt.Sscanf(settings.Time, "%d:%d", &hour, &minute); err != nil {
		return time.Time{}, false
	}
	if !exportDayMatches(now, settings.Days) {
		return time.Time{}, false
	}
	slot := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location())
	if now.Before(slot) {
		return time.Time{}, false
	}
	if last, err := time.Parse(time.RFC3339, settings.LastExportAt); err == nil && !last.Before(slot) {
		return time.Time{}, false
	}
	return slot, true
}

func runScheduledExports(db *gorm.DB, now time.Time) error {
	var users []database.User
	if err := db.Where("status = ? AND approval_status = ?", 1, database.UserApprovalApproved).Find(&users).Error; err != nil {
		return err
	}
	for _, user := range users {
		settings, err := loadExportSettings(db, user.ID)
		if err != nil {
			logger.Error("读取用户 %d 导出设置失败: %v", user.ID, err)
			continue
		}
		slot, due := scheduledExportSlot(settings, now)
		if !due {
			continue
		}
		exists, err := scheduledExportTaskExists(db, user.ID, slot)
		if err != nil {
			logger.Error("检查用户 %d 定时导出任务失败: %v", user.ID, err)
			continue
		}
		if exists {
			continue
		}
		task, err := createExportTask(db, user.ID, ExportKindScheduled, ExportStatusRunning, ExportEmailDisabled)
		if err != nil {
			logger.Error("创建用户 %d 定时导出任务失败: %v", user.ID, err)
			continue
		}
		if err := writeExportStatusByKind(db, user.ID, slot, exportRunScheduled, ExportStatusRunning, ""); err != nil {
			logger.Error("更新用户 %d 定时导出状态失败: %v", user.ID, err)
		}
		go executeExportTask(db, task.ID, user.ID, settings, slot, exportRunScheduled)
	}
	return nil
}

func exportAlreadyRunToday(lastExportAt string, now time.Time) bool {
	last, err := time.Parse(time.RFC3339, lastExportAt)
	if err != nil {
		return false
	}
	return last.In(now.Location()).Format("2006-01-02") == now.Format("2006-01-02")
}

func cleanupExportFiles(userID uint, keepDays int, now time.Time) error {
	if keepDays <= 0 {
		return nil
	}
	root := exportsRoot(userID)
	if _, err := os.Stat(root); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	cutoff := now.AddDate(0, 0, -keepDays)
	return filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".zip" && ext != ".xlsx" {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.ModTime().Before(cutoff) {
			return os.Remove(path)
		}
		return nil
	})
}
