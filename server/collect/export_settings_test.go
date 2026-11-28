package collect

import (
	"archive/zip"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"smallgo/server/config"
	"smallgo/server/database"
	"smallgo/server/sysconfig"

	"gorm.io/gorm"
)

func exportSettingsPayload() map[string]interface{} {
	return map[string]interface{}{
		"enabled":       true,
		"time":          "20:30",
		"scope":         "all",
		"keep_days":     0,
		"email_enabled": true,
		"mail": map[string]interface{}{
			"provider":     "qq",
			"from_address": "sender@example.com",
			"from_name":    "搜集通",
			"to_address":   "receiver@example.com",
			"host":         "",
			"port":         0,
		},
		"mail_password": "secret-auth-code",
	}
}

func TestExportSettingsValidationAndPasswordHidden(t *testing.T) {
	r, db := newTestAPI(t)
	w, parsed := doJSON(t, r, http.MethodGet, "/api/collect/export/settings", 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("default settings: %d %s", w.Code, w.Body.String())
	}
	data := dataMap(t, parsed)
	if data["enabled"] != false || data["time"] != "20:00" || data["scope"] != "month" || data["keep_days"].(float64) != 30 {
		t.Fatalf("default settings = %v", data)
	}
	mail := data["mail"].(map[string]interface{})
	if mail["provider"] != "qq" || mail["host"] != "smtp.qq.com" || mail["port"].(float64) != 465 || mail["configured"] != false {
		t.Fatalf("default mail = %v", mail)
	}
	if strings.Contains(w.Body.String(), "mail_password") || strings.Contains(w.Body.String(), "secret-auth-code") {
		t.Fatalf("settings leaked password: %s", w.Body.String())
	}

	w, parsed = doJSON(t, r, http.MethodPut, "/api/collect/export/settings", 1, exportSettingsPayload())
	if w.Code != http.StatusOK {
		t.Fatalf("save settings: %d %s", w.Code, w.Body.String())
	}
	data = dataMap(t, parsed)
	mail = data["mail"].(map[string]interface{})
	if mail["configured"] != true || mail["host"] != "smtp.qq.com" || mail["port"].(float64) != 465 {
		t.Fatalf("saved mail = %v", mail)
	}
	if strings.Contains(w.Body.String(), "mail_password") || strings.Contains(w.Body.String(), "secret-auth-code") {
		t.Fatalf("saved settings leaked password: %s", w.Body.String())
	}
	if password, err := sysconfig.GetConfig(db, cfgMailAuthCode, 1); err != nil || password != "secret-auth-code" {
		t.Fatalf("stored password = %q %v", password, err)
	}

	payload := exportSettingsPayload()
	delete(payload, "mail_password")
	w, _ = doJSON(t, r, http.MethodPut, "/api/collect/export/settings", 1, payload)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"configured":true`) {
		t.Fatalf("empty password should preserve secret: %d %s", w.Code, w.Body.String())
	}

	invalid := []func(map[string]interface{}){
		func(p map[string]interface{}) { p["time"] = "25:00" },
		func(p map[string]interface{}) { p["scope"] = "week" },
		func(p map[string]interface{}) { p["keep_days"] = 366 },
		func(p map[string]interface{}) { p["mail"].(map[string]interface{})["provider"] = "outlook" },
		func(p map[string]interface{}) {
			p["mail"].(map[string]interface{})["provider"] = "custom"
			p["mail"].(map[string]interface{})["host"] = ""
			p["mail"].(map[string]interface{})["port"] = 0
		},
		func(p map[string]interface{}) { p["mail"].(map[string]interface{})["from_address"] = "bad-email" },
	}
	for i, mutate := range invalid {
		payload := exportSettingsPayload()
		mutate(payload)
		w, _ := doJSON(t, r, http.MethodPut, "/api/collect/export/settings", 1, payload)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("invalid settings case %d = %d, want 400; body=%s", i, w.Code, w.Body.String())
		}
	}

	w, parsed = doJSON(t, r, http.MethodGet, "/api/collect/export/settings", 2, nil)
	if dataMap(t, parsed)["mail"].(map[string]interface{})["configured"] != false {
		t.Fatalf("user settings leaked across users: %v", parsed)
	}
	if def, ok := sysconfig.GetConfigDef(cfgMailAuthCode); !ok || !def.Internal || def.Scope != sysconfig.ScopeUser {
		t.Fatalf("mail password config def = %+v %v", def, ok)
	}
}

func TestManualExportCreatesFileAndRespectsMonth(t *testing.T) {
	r, db := newTestAPI(t)
	config.C.DataDir = t.TempDir()
	now := time.Now()
	coll := createDashboardCollection(t, db, 1, "手动导出")
	createDashboardResponse(t, db, coll.ID, RecordStatusPending, now)
	createDashboardResponse(t, db, coll.ID, RecordStatusValid, now.AddDate(0, -1, 0))

	payload := exportSettingsPayload()
	payload["email_enabled"] = false
	payload["scope"] = "month"
	delete(payload, "mail_password")
	w, _ := doJSON(t, r, http.MethodPut, "/api/collect/export/settings", 1, payload)
	if w.Code != http.StatusOK {
		t.Fatalf("save settings: %d %s", w.Code, w.Body.String())
	}
	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/export/run", 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("run export: %d %s", w.Code, w.Body.String())
	}
	result := dataMap(t, parsed)
	if result["status"] != ExportStatusRunning {
		t.Fatalf("manual export should return running task: %v", result)
	}
	task := waitForExportTask(t, db, uint(result["task_id"].(float64)))
	if task.Status != ExportStatusSuccess || task.RecordCount != 1 || task.EmailStatus != ExportEmailDisabled {
		t.Fatalf("manual export task = %+v", task)
	}
	path := filepath.Join(config.C.DataDir, "exports", "1", now.Format("2006-01"), task.FileName)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("export file missing: %v", err)
	}
	if !strings.HasSuffix(task.FileName, ".xlsx") {
		t.Fatalf("export file = %q, want xlsx", task.FileName)
	}

	settings, _ := loadExportSettings(db, 1)
	settings.Scope = "all"
	allResult, err := runUserExport(db, 1, settings, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("run all export: %v", err)
	}
	if allResult.Records != 2 {
		t.Fatalf("all export records = %d, want 2", allResult.Records)
	}
}

func TestManualExportReportsIncompleteMailConfiguration(t *testing.T) {
	r, db := newTestAPI(t)
	config.C.DataDir = t.TempDir()
	createDashboardCollection(t, db, 1, "邮件失败")
	payload := exportSettingsPayload()
	delete(payload, "mail_password")
	w, _ := doJSON(t, r, http.MethodPut, "/api/collect/export/settings", 1, payload)
	if w.Code != http.StatusOK {
		t.Fatalf("save settings: %d %s", w.Code, w.Body.String())
	}
	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/export/run", 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("run export: %d %s", w.Code, w.Body.String())
	}
	result := dataMap(t, parsed)
	task := waitForExportTask(t, db, uint(result["task_id"].(float64)))
	if task.Status != ExportStatusSuccess || task.EmailStatus != ExportEmailFailed || !strings.Contains(task.Error, "邮件配置不完整") {
		t.Fatalf("incomplete mail task = %+v", task)
	}
	if status, _ := sysconfig.GetConfig(db, cfgManualExportLastStatus, 1); status != "failed" {
		t.Fatalf("manual email failure status = %q, want failed", status)
	}
}

func TestScheduledExportUserIsolationAndDailyOnce(t *testing.T) {
	_, db := newTestAPI(t)
	config.C.DataDir = t.TempDir()
	user1 := database.User{Username: "u1", Password: "x", Role: "user", Status: 1, ApprovalStatus: database.UserApprovalApproved}
	user2 := database.User{Username: "u2", Password: "x", Role: "user", Status: 1, ApprovalStatus: database.UserApprovalApproved}
	pending := database.User{Username: "pending", Password: "x", Role: "user", Status: 1, ApprovalStatus: database.UserApprovalPending}
	for _, user := range []*database.User{&user1, &user2, &pending} {
		if err := db.Create(user).Error; err != nil {
			t.Fatalf("create user: %v", err)
		}
	}
	coll1 := createDashboardCollection(t, db, user1.ID, "用户一搜集")
	coll2 := createDashboardCollection(t, db, user2.ID, "用户二搜集")
	createDashboardResponse(t, db, coll1.ID, RecordStatusPending, time.Now())
	createDashboardResponse(t, db, coll2.ID, RecordStatusPending, time.Now())

	settings1 := exportSettings{Enabled: true, Time: "20:00", Scope: "all", KeepDays: 0, MailProvider: "qq", MailFromName: "搜集通"}
	settings2 := exportSettings{Enabled: true, Time: "21:00", Scope: "all", KeepDays: 0, MailProvider: "qq", MailFromName: "搜集通"}
	settingsPending := exportSettings{Enabled: true, Time: "20:00", Scope: "all", KeepDays: 0, MailProvider: "qq", MailFromName: "搜集通"}
	if err := saveExportSettings(db, user1.ID, settings1, ""); err != nil {
		t.Fatalf("save user1 settings: %v", err)
	}
	if err := saveExportSettings(db, user2.ID, settings2, ""); err != nil {
		t.Fatalf("save user2 settings: %v", err)
	}
	if err := saveExportSettings(db, pending.ID, settingsPending, ""); err != nil {
		t.Fatalf("save pending settings: %v", err)
	}

	now := time.Date(2026, 1, 2, 20, 0, 0, 0, time.Local)
	if err := runScheduledExports(db, now); err != nil {
		t.Fatalf("scheduled export: %v", err)
	}
	task1 := latestExportTask(t, db, user1.ID, ExportKindScheduled)
	waitForExportTask(t, db, task1.ID)
	if got := countExportFiles(t, exportsRoot(user1.ID)); got != 1 {
		t.Fatalf("user1 export files = %d, want 1", got)
	}
	if got := countExportFiles(t, exportsRoot(user2.ID)); got != 0 {
		t.Fatalf("user2 export files = %d, want 0", got)
	}
	if got := countExportFiles(t, exportsRoot(pending.ID)); got != 0 {
		t.Fatalf("pending export files = %d, want 0", got)
	}
	loaded1, _ := loadExportSettings(db, user1.ID)
	loaded2, _ := loadExportSettings(db, user2.ID)
	if loaded1.LastExportStatus != "success" || loaded2.LastExportStatus != "" {
		t.Fatalf("scheduled statuses user1=%q user2=%q", loaded1.LastExportStatus, loaded2.LastExportStatus)
	}
	if err := runScheduledExports(db, now); err != nil {
		t.Fatalf("scheduled export second run: %v", err)
	}
	if got := countExportFiles(t, exportsRoot(user1.ID)); got != 1 {
		t.Fatalf("same-day rerun created files: %d", got)
	}
	var taskCount int64
	db.Model(&ExportTask{}).Where("user_id = ? AND kind = ?", user1.ID, ExportKindScheduled).Count(&taskCount)
	if taskCount != 1 {
		t.Fatalf("same-day rerun created tasks: %d", taskCount)
	}
	if err := runScheduledExports(db, now.AddDate(0, 0, 1)); err != nil {
		t.Fatalf("scheduled export next day: %v", err)
	}
	task2 := latestExportTask(t, db, user1.ID, ExportKindScheduled)
	waitForExportTask(t, db, task2.ID)
	if got := countExportFiles(t, exportsRoot(user1.ID)); got != 2 {
		t.Fatalf("next-day export files = %d, want 2", got)
	}

	files, _ := filepath.Glob(filepath.Join(exportsRoot(user1.ID), "*", "*.xlsx"))
	content := readXlsxText(t, files[0])
	if !strings.Contains(content, "用户一搜集") || strings.Contains(content, "用户二搜集") {
		t.Fatalf("scheduled export user isolation failed")
	}
}

func TestScheduledExportEmailFailureMarksFailed(t *testing.T) {
	_, db := newTestAPI(t)
	config.C.DataDir = t.TempDir()
	user := database.User{Username: "mailfail", Password: "x", Role: "user", Status: 1, ApprovalStatus: database.UserApprovalApproved}
	db.Create(&user)
	createDashboardCollection(t, db, user.ID, "邮件失败定时")
	settings := exportSettings{Enabled: true, Time: "20:00", Scope: "all", KeepDays: 0, EmailEnabled: true, MailProvider: "qq", MailFromAddress: "sender@example.com", MailToAddress: "receiver@example.com", MailFromName: "搜集通"}
	if err := saveExportSettings(db, user.ID, settings, ""); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	if err := runScheduledExports(db, time.Date(2026, 1, 2, 20, 0, 0, 0, time.Local)); err != nil {
		t.Fatalf("scheduled export: %v", err)
	}
	task := latestExportTask(t, db, user.ID, ExportKindScheduled)
	waitForExportTask(t, db, task.ID)
	loaded, _ := loadExportSettings(db, user.ID)
	if loaded.LastExportStatus != "failed" || !strings.Contains(loaded.LastExportError, "邮件配置不完整") {
		t.Fatalf("email failure status = %q %q", loaded.LastExportStatus, loaded.LastExportError)
	}
}

func TestCleanupExportFilesIsolatedPerUser(t *testing.T) {
	config.C.DataDir = t.TempDir()
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.Local)
	oldPath := filepath.Join(exportsRoot(1), "2026-01", "old.xlsx")
	recentPath := filepath.Join(exportsRoot(1), "2026-01", "recent.xlsx")
	otherPath := filepath.Join(exportsRoot(2), "2026-01", "other.xlsx")
	for _, path := range []string{oldPath, recentPath, otherPath} {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(path, []byte("xlsx"), 0644); err != nil {
			t.Fatalf("write file: %v", err)
		}
	}
	old := now.AddDate(0, 0, -3)
	os.Chtimes(oldPath, old, old)
	os.Chtimes(otherPath, old, old)
	if err := cleanupExportFiles(1, 1, now); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("old user1 file should be removed: %v", err)
	}
	if _, err := os.Stat(recentPath); err != nil {
		t.Fatalf("recent user1 file should remain: %v", err)
	}
	if _, err := os.Stat(otherPath); err != nil {
		t.Fatalf("other user file should remain: %v", err)
	}
}

func TestCustomSMTPRequiresAdminAndPublicAddress(t *testing.T) {
	r, _ := newTestAPI(t)
	payload := exportSettingsPayload()
	mail := payload["mail"].(map[string]interface{})
	mail["provider"] = "custom"
	mail["host"] = "8.8.8.8"
	mail["port"] = 25

	if w, _ := doJSON(t, r, http.MethodPut, "/api/collect/export/settings", 2, payload); w.Code != http.StatusForbidden {
		t.Fatalf("non-admin custom SMTP = %d, want 403; body=%s", w.Code, w.Body.String())
	}
	mail["host"] = "127.0.0.1"
	if w, _ := doJSON(t, r, http.MethodPut, "/api/collect/export/settings", 1, payload); w.Code != http.StatusBadRequest {
		t.Fatalf("loopback custom SMTP = %d, want 400; body=%s", w.Code, w.Body.String())
	}
	mail["host"] = "8.8.8.8"
	if w, _ := doJSON(t, r, http.MethodPut, "/api/collect/export/settings", 1, payload); w.Code != http.StatusOK {
		t.Fatalf("admin public custom SMTP = %d, want 200; body=%s", w.Code, w.Body.String())
	}
}

func TestManualExportDoesNotConsumeScheduledSlot(t *testing.T) {
	_, db := newTestAPI(t)
	config.C.DataDir = t.TempDir()
	user := database.User{Username: "export-user", Password: "x", Role: "user", Status: 1, ApprovalStatus: database.UserApprovalApproved}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	coll := createDashboardCollection(t, db, user.ID, "导出时间隔离")
	createDashboardResponse(t, db, coll.ID, RecordStatusPending, time.Date(2026, 1, 2, 19, 0, 0, 0, time.Local))
	settings := exportSettings{Enabled: true, Time: "20:00", Scope: "all", KeepDays: 0, MailProvider: "qq", MailFromName: "搜集通"}
	if err := saveExportSettings(db, user.ID, settings, ""); err != nil {
		t.Fatal(err)
	}

	manualAt := time.Date(2026, 1, 2, 19, 59, 0, 0, time.Local)
	if _, err := executeUserExport(db, user.ID, settings, manualAt, exportRunManual); err != nil {
		t.Fatalf("manual export: %v", err)
	}
	if status, _ := sysconfig.GetConfig(db, cfgManualExportLastStatus, user.ID); status != "success" {
		t.Fatalf("manual status = %q, want success", status)
	}
	if _, err := sysconfig.GetConfig(db, cfgAutoExportLastAt, user.ID); err == nil {
		t.Fatal("manual export must not write scheduled last_at")
	}

	if err := runScheduledExports(db, time.Date(2026, 1, 2, 20, 3, 0, 0, time.Local)); err != nil {
		t.Fatalf("scheduled catch-up export: %v", err)
	}
	task := latestExportTask(t, db, user.ID, ExportKindScheduled)
	waitForExportTask(t, db, task.ID)
	if got := countExportFiles(t, exportsRoot(user.ID)); got != 2 {
		t.Fatalf("export files = %d, want manual + scheduled", got)
	}
	lastAt, err := sysconfig.GetConfig(db, cfgAutoExportLastAt, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantSlot := time.Date(2026, 1, 2, 20, 0, 0, 0, time.Local).Format(time.RFC3339)
	if lastAt != wantSlot {
		t.Fatalf("scheduled last_at = %q, want planned slot %q", lastAt, wantSlot)
	}
}

func TestConcurrentExportsAreSerializedAndFilesUnique(t *testing.T) {
	_, db := newTestAPI(t)
	config.C.DataDir = t.TempDir()
	user := database.User{Username: "concurrent-export", Password: "x", Role: "user", Status: 1, ApprovalStatus: database.UserApprovalApproved}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	coll := createDashboardCollection(t, db, user.ID, "并发导出")
	createDashboardResponse(t, db, coll.ID, RecordStatusPending, time.Now())
	settings := exportSettings{Enabled: true, Time: "20:00", Scope: "all", KeepDays: 0, MailProvider: "qq", MailFromName: "搜集通"}

	const runs = 4
	var wg sync.WaitGroup
	errCh := make(chan error, runs)
	for i := 0; i < runs; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := runUserExport(db, user.ID, settings, time.Now())
			errCh <- err
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatalf("concurrent export: %v", err)
		}
	}
	if got := countExportFiles(t, exportsRoot(user.ID)); got != runs {
		t.Fatalf("concurrent export files = %d, want %d", got, runs)
	}
	files, err := filepath.Glob(filepath.Join(exportsRoot(user.ID), "*", "*.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, path := range files {
		if seen[path] {
			t.Fatalf("duplicate export path %q", path)
		}
		seen[path] = true
	}
	if tmp, _ := filepath.Glob(filepath.Join(exportsRoot(user.ID), "*", ".collect-export-*.tmp")); len(tmp) != 0 {
		t.Fatalf("temporary export files left behind: %v", tmp)
	}
}

func waitForExportTask(t *testing.T, db *gorm.DB, taskID uint) ExportTask {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var task ExportTask
		if err := db.First(&task, taskID).Error; err != nil {
			t.Fatalf("read export task: %v", err)
		}
		if task.Status != ExportStatusRunning && task.EmailStatus != ExportEmailSending {
			return task
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("export task %d did not finish", taskID)
	return ExportTask{}
}

func latestExportTask(t *testing.T, db *gorm.DB, userID uint, kind string) ExportTask {
	t.Helper()
	var task ExportTask
	if err := db.Where("user_id = ? AND kind = ?", userID, kind).Order("id DESC").First(&task).Error; err != nil {
		t.Fatalf("find export task: %v", err)
	}
	return task
}

func TestExportDaysRoundTripAndValidation(t *testing.T) {
	r, db := newTestAPI(t)
	payload := exportSettingsPayload()
	payload["days"] = []int{15, 1, 0, 15}
	w, parsed := doJSON(t, r, http.MethodPut, "/api/collect/export/settings", 1, payload)
	if w.Code != http.StatusOK {
		t.Fatalf("save days: %d %s", w.Code, w.Body.String())
	}
	data := dataMap(t, parsed)
	days := data["days"].([]interface{})
	if len(days) != 3 || days[0].(float64) != 0 || days[1].(float64) != 1 || days[2].(float64) != 15 {
		t.Fatalf("saved days = %v", days)
	}
	loaded, err := loadExportSettings(db, 1)
	if err != nil || len(loaded.Days) != 3 || loaded.Days[0] != 0 || loaded.Days[1] != 1 || loaded.Days[2] != 15 {
		t.Fatalf("loaded days = %v, %v", loaded.Days, err)
	}

	payload["days"] = []int{32}
	w, _ = doJSON(t, r, http.MethodPut, "/api/collect/export/settings", 1, payload)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid day accepted: %d %s", w.Code, w.Body.String())
	}

	payload["days"] = []int{}
	w, parsed = doJSON(t, r, http.MethodPut, "/api/collect/export/settings", 1, payload)
	if w.Code != http.StatusOK {
		t.Fatalf("empty days should default to daily: %d %s", w.Code, w.Body.String())
	}
	data = dataMap(t, parsed)
	if got := len(data["days"].([]interface{})); got != 31 {
		t.Fatalf("empty days default count = %d, want 31", got)
	}
}

func TestScheduledExportSlotSelectedDaysAndMonthEnd(t *testing.T) {
	settings := exportSettings{Enabled: true, Time: "20:00", Days: []int{15}}
	if _, ok := scheduledExportSlot(settings, time.Date(2026, 1, 15, 20, 0, 0, 0, time.Local)); !ok {
		t.Fatal("selected day should be due")
	}
	if _, ok := scheduledExportSlot(settings, time.Date(2026, 1, 16, 20, 0, 0, 0, time.Local)); ok {
		t.Fatal("unselected day should not be due")
	}
	if _, ok := scheduledExportSlot(settings, time.Date(2026, 1, 15, 19, 59, 0, 0, time.Local)); ok {
		t.Fatal("before export time should not be due")
	}

	settings.Days = []int{0}
	if _, ok := scheduledExportSlot(settings, time.Date(2026, 2, 28, 20, 0, 0, 0, time.Local)); !ok {
		t.Fatal("month end should be due on Feb 28")
	}
	if _, ok := scheduledExportSlot(settings, time.Date(2026, 2, 27, 20, 0, 0, 0, time.Local)); ok {
		t.Fatal("month end should not be due before last day")
	}
	if _, ok := scheduledExportSlot(settings, time.Date(2026, 4, 30, 20, 0, 0, 0, time.Local)); !ok {
		t.Fatal("month end should be due on Apr 30")
	}

	settings.Days = nil
	if _, ok := scheduledExportSlot(settings, time.Date(2026, 1, 7, 20, 0, 0, 0, time.Local)); !ok {
		t.Fatal("empty days should keep daily behavior")
	}
}

func countExportFiles(t *testing.T, root string) int {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(root, "*", "*.xlsx"))
	if err != nil {
		t.Fatalf("glob exports: %v", err)
	}
	return len(files)
}

func readXlsxText(t *testing.T, path string) string {
	t.Helper()
	reader, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("open xlsx: %v", err)
	}
	defer reader.Close()

	var b strings.Builder
	for _, file := range reader.File {
		if !strings.HasPrefix(file.Name, "xl/worksheets/") {
			continue
		}
		entry, err := file.Open()
		if err != nil {
			t.Fatalf("open worksheet: %v", err)
		}
		data, err := io.ReadAll(entry)
		entry.Close()
		if err != nil {
			t.Fatalf("read worksheet: %v", err)
		}
		b.Write(data)
	}
	return b.String()
}
