// Package backup 提供数据库备份管理：手动/自动创建 SQLite 快照、列表、
// 下载与删除，并按保留数量自动清理。
//
// 备份文件放在 <data-dir>/backups 下，命名为 backup_YYYYMMDD_HHMMSS.db，
// 由 SQLite 的 VACUUM INTO 生成一致性快照（WAL 模式下也安全）。
package backup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"smallgo/server/audit"
	"smallgo/server/logger"
	"smallgo/server/response"
	"smallgo/server/scheduler"
	"smallgo/server/sysconfig"
)

const dirName = "backups"

// backup_YYYYMMDD_HHMMSS.db；同秒多次备份时追加 -N 序号（见 Create）。
var namePattern = regexp.MustCompile(`^backup_\d{8}_\d{6}(?:-\d+)?\.db$`)

var (
	dbRef   *gorm.DB
	dataRef string
)

// Dir 返回备份目录路径并确保存在。
//
// 目录来源优先级：系统配置 backup_dir（用户可自定义）> 数据目录下的 backups/。
// 自定义目录允许填绝对路径（飞牛的 /vol1 共享目录、Docker 的映射目录），
// 这样备份可以落在宿主机的可见位置，换机时直接拷走。
func Dir(dataDir string) string {
	dir := resolveDir(dataDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		logger.Error("创建备份目录失败: %v", err)
	}
	return dir
}

// resolveDir 解析当前生效的备份目录（不做创建）。
func resolveDir(dataDir string) string {
	if dbRef != nil {
		if v, err := sysconfig.GetConfig(dbRef, "backup_dir", 0); err == nil {
			if p := strings.TrimSpace(v); p != "" {
				return filepath.Clean(p)
			}
		}
	}
	return defaultDir(dataDir)
}

// defaultDir 返回内置的默认备份目录（数据目录下的 backups/）。
//
// 一律返回绝对路径：数据目录可能是相对路径（如 ./demo-data-8912），
// 而自定义目录要求绝对路径，两边口径不一致会导致「选中默认目录却保存失败」。
func defaultDir(dataDir string) string {
	p := filepath.Join(dataDir, dirName)
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// ValidateDir 校验自定义备份目录：必须是绝对路径、不能是文件、父目录要能创建、
// 且必须真的可写（创建目录 + 写探针文件）。任何一项不满足都返回中文原因。
//
// 这是「允许用户自由填路径」的安全底线：填错或没权限时要当场报错，
// 而不是等到半夜自动备份时才失败。
func ValidateDir(path string) (string, error) {
	p := strings.TrimSpace(path)
	if p == "" {
		return "", errors.New("目录不能为空")
	}
	if !filepath.IsAbs(p) {
		return "", errors.New("请填写绝对路径，例如 /vol1/techfunway-collect")
	}
	clean := filepath.Clean(p)
	if clean == "/" {
		return "", errors.New("不能直接用根目录，请指定一个子目录")
	}
	// 已存在但不能是文件
	if info, err := os.Stat(clean); err == nil {
		if !info.IsDir() {
			return "", errors.New("该路径是一个文件，不是目录")
		}
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("无法访问该路径：%v", err)
	}
	// 创建目录（含中间层）
	if err := os.MkdirAll(clean, 0o755); err != nil {
		return "", fmt.Errorf("无法创建目录：%v", err)
	}
	// 写探针验证真实可写：只 stat 不写会漏掉只读挂载与权限位问题
	probe := filepath.Join(clean, ".write_probe")
	if err := os.WriteFile(probe, []byte("ok"), 0o644); err != nil {
		return "", fmt.Errorf("目录不可写：%v", err)
	}
	_ = os.Remove(probe)
	return clean, nil
}

// DirCandidate 一个可选的备份目录，供前端下拉提示。
type DirCandidate struct {
	Path  string `json:"path"`
	Label string `json:"label"`
	Kind  string `json:"kind"` // fnos / docker / data / home
}

// Candidates 枚举当前环境下推荐的备份目录。
//
// 只作为前端提示，不限制用户输入（用户明确要求可自由填）：
//   - fnos：飞牛应用，/vol1/<包名> 是 data-share 授权的共享目录
//   - docker：容器内检测到的挂载点（映射出来的宿主机目录）
//   - data：内置默认目录
//   - home：当前用户主目录下的 backups
func Candidates(dataDir string) []DirCandidate {
	out := make([]DirCandidate, 0, 6)
	seen := map[string]bool{}
	add := func(path, label, kind string) {
		p := filepath.Clean(path)
		if seen[p] {
			return
		}
		seen[p] = true
		out = append(out, DirCandidate{Path: p, Label: label, Kind: kind})
	}

	add(defaultDir(dataDir), "默认：数据目录下 backups/", "data")

	// 飞牛：数据目录形如 /vol1/@appdata/<包名>，共享目录是 /vol1/<包名>
	if strings.HasPrefix(dataDir, "/vol1/@appdata/") {
		pkg := strings.TrimPrefix(dataDir, "/vol1/@appdata/")
		pkg = strings.SplitN(pkg, "/", 2)[0]
		if pkg != "" {
			add("/vol1/"+pkg, "飞牛共享目录（data-share 授权）", "fnos")
			add("/vol1/"+pkg+"/backups", "飞牛共享目录下的 backups/", "fnos")
		}
	}

	// Docker：/proc/self/mountinfo 里除系统目录外的挂载点
	if inContainer() {
		for _, m := range containerMounts() {
			add(m, "Docker 映射目录", "docker")
		}
	}

	if home, err := os.UserHomeDir(); err == nil && home != "" && home != "/" {
		add(filepath.Join(home, "backups"), "当前用户主目录下的 backups/", "home")
	}
	return out
}

// inContainer 粗判是否跑在容器里：存在 /.dockerenv 或 /run/.containerenv。
func inContainer() bool {
	for _, p := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

// containerMounts 从 mountinfo 里挑出「像数据卷」的挂载点。
// 过滤掉系统目录与伪文件系统，只留用户挂进来的目录。
func containerMounts() []string {
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil
	}
	skip := []string{"/", "/proc", "/sys", "/dev", "/etc/hosts", "/etc/hostname",
		"/etc/resolv.conf", "/dev/shm", "/dev/mqueue", "/sys/fs/cgroup", "/run"}
	out := make([]string, 0, 4)
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		mountPoint := fields[4]
		if !filepath.IsAbs(mountPoint) {
			continue
		}
		if strings.HasPrefix(mountPoint, "/proc") || strings.HasPrefix(mountPoint, "/sys") ||
			strings.HasPrefix(mountPoint, "/dev") {
			continue
		}
		skipped := false
		for _, s := range skip {
			if mountPoint == s {
				skipped = true
				break
			}
		}
		if skipped {
			continue
		}
		// 只留看起来像数据目录的挂载（长度 > 1）
		if len(mountPoint) > 1 {
			out = append(out, mountPoint)
		}
	}
	return out
}

// Create 生成一个一致性数据库快照，返回文件名。
// 时间戳精确到秒，同秒内再次备份时自动追加 -1/-2 序号避免覆盖。
func Create(db *gorm.DB, dataDir string) (string, error) {
	dir := Dir(dataDir)
	base := "backup_" + time.Now().Format("20060102_150405")
	target := filepath.Join(dir, base+".db")
	if _, err := os.Stat(target); err == nil {
		for i := 1; ; i++ {
			name := fmt.Sprintf("%s-%d.db", base, i)
			p := filepath.Join(dir, name)
			if _, err := os.Stat(p); os.IsNotExist(err) {
				target = p
				break
			}
			if i >= 99 {
				return "", fmt.Errorf("备份文件名冲突过多")
			}
		}
	}
	if err := db.Exec("VACUUM INTO ?", target).Error; err != nil {
		return "", fmt.Errorf("VACUUM INTO 失败: %w", err)
	}
	return filepath.Base(target), nil
}

// Item 是备份文件的列表视图。
type Item struct {
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
}

// List 返回全部备份，新在前。
func List(dataDir string) ([]Item, error) {
	return ListIn(Dir(dataDir))
}

// ListIn 列出指定目录里的备份文件，不做创建。
// 用于「切换目录时统计旧目录还剩多少份」这类只读场景。
func ListIn(dir string) ([]Item, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	items := make([]Item, 0)
	for _, e := range entries {
		if e.IsDir() || !namePattern.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		items = append(items, Item{
			Name:      e.Name(),
			Size:      info.Size(),
			CreatedAt: info.ModTime(),
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name > items[j].Name })
	return items, nil
}

// Prune 按保留数量清理最旧的备份，返回删除的文件数。
func Prune(dataDir string, keep int) (int, error) {
	if keep < 1 {
		keep = 1
	}
	items, err := List(dataDir)
	if err != nil {
		return 0, err
	}
	removed := 0
	for i := keep; i < len(items); i++ {
		if err := os.Remove(filepath.Join(Dir(dataDir), items[i].Name)); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

// keepCount 读取保留数量配置，非法值回退默认 7。
func keepCount(db *gorm.DB) int {
	keep := 7
	if db == nil {
		return keep
	}
	if v, err := sysconfig.GetConfig(db, "backup_keep_count", 0); err == nil && v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 {
			keep = n
		}
	}
	return keep
}

// autoEnabled 读取自动备份开关（默认开启）。
func autoEnabled(db *gorm.DB) bool {
	if db == nil {
		return false
	}
	v, err := sysconfig.GetConfig(db, "backup_auto_enabled", 0)
	if err != nil || v == "" {
		return true
	}
	return v != "false"
}

func runAutoBackup() {
	db, dataDir := dbRef, dataRef
	if db == nil || dataDir == "" {
		return
	}
	if !autoEnabled(db) {
		return
	}
	name, err := Create(db, dataDir)
	if err != nil {
		logger.Error("自动备份失败: %v", err)
		return
	}
	if n, err := Prune(dataDir, keepCount(db)); err != nil {
		logger.Error("备份清理失败: %v", err)
	} else if n > 0 {
		logger.Info("自动备份 %s 完成，清理了 %d 个过期备份", name, n)
	}
}

// RegisterRoutes 挂载管理员备份接口，并记住运行时依赖供自动备份任务使用。
func RegisterRoutes(admin *gin.RouterGroup, db *gorm.DB, dataDir string) {
	dbRef, dataRef = db, dataDir

	admin.GET("/backups", func(c *gin.Context) {
		items, err := List(dataDir)
		if err != nil {
			response.ErrorInternal(c, "读取备份列表失败")
			return
		}
		current := resolveDir(dataDir)
		response.Success(c, gin.H{
			"items":        items,
			"dir":          current,
			"default_dir":  defaultDir(dataDir),
			"is_custom":    current != filepath.Clean(defaultDir(dataDir)),
			"candidates":   Candidates(dataDir),
			"auto_enabled": autoEnabled(db),
			"keep_count":   keepCount(db),
		})
	})

	// 校验并保存备份目录。自由填路径但必须当场验证可写，避免半夜备份才发现失败。
	admin.PUT("/backups/dir", func(c *gin.Context) {
		var req struct {
			Dir string `json:"dir"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求格式不正确")
			return
		}
		raw := strings.TrimSpace(req.Dir)
		// 空值 = 恢复默认
		if raw == "" {
			if err := sysconfig.UpdateConfig(db, "backup_dir", "", 0); err != nil {
				response.ErrorInternal(c, "保存失败")
				return
			}
			response.Success(c, gin.H{"dir": defaultDir(dataDir), "is_custom": false})
			return
		}
		clean, err := ValidateDir(raw)
		if err != nil {
			response.ErrorBadRequest(c, err.Error())
			return
		}
		old := resolveDir(dataDir)
		if err := sysconfig.UpdateConfig(db, "backup_dir", clean, 0); err != nil {
			response.ErrorInternal(c, "保存失败")
			return
		}
		// 老备份留在旧目录：明确提示用户手动迁移，不自动搬（搬一半失败更难收拾）。
		oldCount := 0
		if items, err := ListIn(old); err == nil {
			oldCount = len(items)
		}
		audit.Log(db, c, "backup_dir_update", "backup", 0, clean)
		response.Success(c, gin.H{
			"dir":              clean,
			"is_custom":        true,
			"old_dir":          old,
			"old_backup_count": oldCount,
		})
	})

	admin.POST("/backups", func(c *gin.Context) {
		name, err := Create(db, dataDir)
		if err != nil {
			logger.Error("手动备份失败: %v", err)
			response.ErrorInternal(c, "备份失败："+err.Error())
			return
		}
		if n, err := Prune(dataDir, keepCount(db)); err == nil && n > 0 {
			logger.Info("备份 %s 完成，清理了 %d 个过期备份", name, n)
		}
		audit.Log(db, c, "backup_create", "backup", 0, name)
		response.Success(c, gin.H{"name": name})
	})

	admin.GET("/backups/:name/download", func(c *gin.Context) {
		name := c.Param("name")
		if !namePattern.MatchString(name) {
			response.ErrorBadRequest(c, "无效的备份文件名")
			return
		}
		path := filepath.Join(Dir(dataDir), name)
		if _, err := os.Stat(path); err != nil {
			response.ErrorNotFound(c, "备份不存在")
			return
		}
		c.FileAttachment(path, name)
	})

	admin.DELETE("/backups/:name", func(c *gin.Context) {
		name := c.Param("name")
		if !namePattern.MatchString(name) {
			response.ErrorBadRequest(c, "无效的备份文件名")
			return
		}
		path := filepath.Join(Dir(dataDir), name)
		if _, err := os.Stat(path); err != nil {
			response.ErrorNotFound(c, "备份不存在")
			return
		}
		if err := os.Remove(path); err != nil {
			response.ErrorInternal(c, "删除备份失败")
			return
		}
		audit.Log(db, c, "backup_delete", "backup", 0, name)
		response.Success(c, gin.H{"ok": true})
	})
}

func init() {
	scheduler.Register(scheduler.Job{
		Name: "auto_backup",
		// 每天低峰期执行一次；是否真正备份由 backup_auto_enabled 决定
		Daily: "03:00",
		Run:   runAutoBackup,
	})

	sysconfig.RegisterConfig(sysconfig.ConfigDef{
		Key:         "backup_auto_enabled",
		Scope:       sysconfig.ScopeSystem,
		Type:        sysconfig.TypeBool,
		Default:     "true",
		Group:       "backup",
		Label:       "自动备份",
		Description: "每天 03:00 自动创建一次数据库快照，存放于数据目录 backups/ 下",
	})
	sysconfig.RegisterConfig(sysconfig.ConfigDef{
		Key:         "backup_keep_count",
		Scope:       sysconfig.ScopeSystem,
		Type:        sysconfig.TypeInt,
		Default:     "7",
		Group:       "backup",
		Label:       "备份保留数量",
		Description: "自动/手动备份超出该数量时自动清理最旧的备份",
	})
	sysconfig.RegisterConfig(sysconfig.ConfigDef{
		Key:         "backup_dir",
		Scope:       sysconfig.ScopeSystem,
		Type:        sysconfig.TypeString,
		Default:     "",
		Group:       "backup",
		Label:       "备份存放目录",
		Description: "留空则用数据目录下的 backups/。可填绝对路径，例如飞牛的 /vol1/techfunway-collect 共享目录或 Docker 的映射目录；切换后旧目录里的备份需手动迁移",
	})
}
