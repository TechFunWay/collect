// Package collect 实现搜集通的业务模块：组织者创建搜集（自定义表单字段）、
// 分享链接给填写者免登录填写（支持附件），并按判重策略控制重复写入
// （允许 / 拒绝 / 覆盖），组织者在汇总页查看、导出回收结果。
//
// 数据形态：Collection（搜集，含字段定义快照）→ Response（一次提交，
// 值为 JSON）→ Attachment（附件元数据，文件落盘在 uploads/collect/ 下）。
package collect

import (
	"os"
	"time"

	"smallgo/server/apps"
	"smallgo/server/database"
	"smallgo/server/scheduler"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 搜集状态（手动开关）与判重策略枚举。
const (
	StatusOpen   = "open"
	StatusClosed = "closed"

	DedupAllow     = "allow"     // 允许重复（默认）
	DedupReject    = "reject"    // 拒绝重复提交
	DedupOverwrite = "overwrite" // 覆盖旧记录

	// DedupScopeUnit 判重范围：按「维度组合 + 判重字段」判重。
	// 扫码场景下每个产品各自独立判重，而不是全表共用一个判重值。
	DedupScopeUnit = "unit"
)

// Collection 搜集：字段定义的快照随搜集保存，提交后冻结（见 collection.go），
// 保证任何时刻都能按 Fields 渲染出全部回收数据。
type Collection struct {
	ID          uint       `gorm:"primarykey" json:"id"`
	UserID      uint       `gorm:"index;not null" json:"user_id"`
	Token       string     `gorm:"uniqueIndex;size:32;not null" json:"token"`
	Title       string     `gorm:"not null" json:"title"`
	Description string     `json:"description"`
	Fields      string     `gorm:"type:text" json:"-"`
	Status      string     `gorm:"index;default:open" json:"status"`
	Deadline    *time.Time `json:"deadline"` // 截止时间；nil 表示不限
	AllowEdit   bool       `gorm:"default:true" json:"allow_edit"`
	// RequireReview 提交后是否需要组织者审核。关掉时新提交直接置为「有效」，
	// 省掉人工逐条通过的步骤（报名、签到这类无需甄别的场景）。
	RequireReview bool   `gorm:"default:true" json:"require_review"`
	DedupField    string `gorm:"size:32;default:''" json:"dedup_field"`
	DedupStrategy string `gorm:"size:16;default:allow" json:"dedup_strategy"`
	// DedupScope 判重范围：空或 record 表示按判重字段全表判重（原有行为）；
	// unit 表示按「维度组合 + 判重字段」判重，即每个产品每天可以各交一条。
	DedupScope string `gorm:"size:16;default:''" json:"dedup_scope"`
	// DedupDaily 按天判重：开启后判重值会带上提交日期，同一组合每天只允许一条。
	// 典型用于「每天统计产量」，第二天可以再交。
	DedupDaily   bool           `gorm:"default:false" json:"dedup_daily"`
	AfterMessage string         `gorm:"default:''" json:"after_message"` // 提交成功页展示的回执提示
	CreatedAt    time.Time      `gorm:"index" json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`

	// ResponseCount 与 FieldsList 由接口实时填充，不入库。
	ResponseCount int64   `gorm:"-" json:"response_count"`
	FieldsList    []Field `gorm:"-" json:"fields,omitempty"`

	// ShareBase 分享链接基址，由 handleGetCollection 实时填充（见 share_link.go）。
	// 网关域上必须是应用直连地址——飞牛网关会先校验 NAS 登录态，没有 NAS 账号的
	// 队员打开网关路径只会拿到 "invalid token"。
	ShareBase string `gorm:"-" json:"share_base,omitempty"`
}

// Response 一次提交。DedupValue 冗余存储判重字段的值（索引），避免判重时
// 解析全表的 JSON；EditCode 供填写者修改自己的提交。
type Response struct {
	ID           uint   `gorm:"primarykey" json:"id"`
	CollectionID uint   `gorm:"index:idx_collect_resp_dedup,priority:1;not null" json:"collection_id"`
	DedupValue   string `gorm:"index:idx_collect_resp_dedup,priority:2;size:255;default:''" json:"-"`
	Values       string `gorm:"type:text" json:"-"`
	EditCode     string `gorm:"index;size:16;not null" json:"edit_code"`
	// UnitID 扫码提交时属于哪个维度组合；非扫码提交为 0。
	// 统计按维度聚合时走这个字段的索引，不解析 Values 的 JSON。
	UnitID      uint           `gorm:"index:idx_resp_unit,priority:2;default:0" json:"unit_id"`
	SubmitterIP string         `gorm:"size:64" json:"submitter_ip"`
	Status      string         `gorm:"index;size:16;default:pending" json:"status"`
	ReviewNote  string         `gorm:"size:1000" json:"review_note"`
	SubmittedAt time.Time      `gorm:"index" json:"submitted_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
}

// Attachment 附件元数据。文件实体在 <UploadDir>/collect/<collectionID>/<responseID>/
// 下，StoredName 为服务端生成的 UUID 文件名，OriginalName 仅作展示。
type Attachment struct {
	ID           uint      `gorm:"primarykey" json:"id"`
	CollectionID uint      `gorm:"index;not null" json:"collection_id"`
	ResponseID   uint      `gorm:"index;not null" json:"response_id"`
	FieldKey     string    `gorm:"index;size:32;not null" json:"field_key"`
	OriginalName string    `gorm:"size:255" json:"name"`
	StoredName   string    `gorm:"size:128;not null" json:"-"`
	Size         int64     `json:"size"`
	ContentType  string    `gorm:"size:128" json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

func init() {
	database.RegisterModels(&Collection{}, &Response{}, &Attachment{}, &Unit{}, &Dataset{}, &DatasetItem{})

	// 名下仍有搜集的用户不可删除，避免留下悬空的业务数据。
	database.RegisterUserDeleteGuard(func(db *gorm.DB, userID uint) (bool, error) {
		var n int64
		if err := db.Model(&Collection{}).Where("user_id = ?", userID).Count(&n).Error; err != nil {
			return false, err
		}
		return n > 0, nil
	})
	// 删除用户时级联清理搜集、提交、附件行与附件文件。
	database.RegisterUserDeleteCleanup(func(db *gorm.DB, userID uint) error {
		var colls []Collection
		if err := db.Unscoped().Where("user_id = ?", userID).Find(&colls).Error; err != nil {
			return err
		}
		for _, coll := range colls {
			if err := deleteCollectionData(db, &coll); err != nil {
				return err
			}
		}
		if err := os.RemoveAll(exportsRoot(userID)); err != nil {
			return err
		}
		if err := db.Where("user_id = ?", userID).Delete(&ExportTask{}).Error; err != nil {
			return err
		}
		return nil
	})

	// 每日清理超过 24 小时仍未落位的临时附件。
	scheduler.Register(scheduler.Job{
		Name:  "collect_tmp_clean",
		Daily: "03:30",
		Run:   func() { cleanTmpFiles(tmpRetention) },
	})

	apps.Register(apps.App{
		Name:        "collect",
		DisplayName: "搜集通",
		Icon:        "clipboard",
		NavPosition: 10,
		Setup:       setupPublicRoutes,
		SetupAuth:   setupRoutes,
		SetupAdmin:  setupAdminRoutes, // 备份恢复接口（见 restore.go）
		// Migrate 在 AutoMigrate 之后执行：把历史 JSON 条目搬进 dataset_items 表。
		// 幂等，每次启动跑一遍没有副作用。
		Migrate: func(db *gorm.DB) error {
			RunDatasetItemMigration(db)
			return nil
		},
	})
}

// setupRoutes 挂组织者接口（authGroup：登录可用 + 审计中间件），数据按
// user_id 隔离。
func setupRoutes(api *gin.RouterGroup, db *gorm.DB) {
	setExportSchedulerDB(db)

	api.GET("/collect/dashboard", handleDashboard(db))

	api.GET("/collect/records", handleListRecords(db))
	api.PATCH("/collect/records/status", handleBatchRecordStatus(db))
	api.GET("/collect/records/export", handleExportRecords(db))
	api.GET("/collect/export/settings", handleGetExportSettings(db))
	api.PUT("/collect/export/settings", handleUpdateExportSettings(db))
	api.GET("/collect/export/history", handleExportHistory(db))
	api.POST("/collect/export/test-mail", handleTestExportMail(db))
	api.POST("/collect/export/run", handleRunExport(db))

	api.GET("/collect/recycle-bin", handleListRecycleBin(db))
	api.POST("/collect/recycle-bin/restore", handleRestoreRecycleBin(db))
	api.DELETE("/collect/recycle-bin/:type/:id", handlePurgeRecycleBinItem(db))

	api.GET("/collect/collections", handleListCollections(db))
	api.POST("/collect/collections", handleCreateCollection(db))
	api.GET("/collect/collections/:id", handleGetCollection(db))
	api.PUT("/collect/collections/:id", handleUpdateCollection(db))
	api.DELETE("/collect/collections/:id", handleDeleteCollection(db))
	api.POST("/collect/collections/:id/reset-token", handleResetToken(db))
	api.POST("/collect/collections/:id/copy", handleCopyCollection(db))

	api.GET("/collect/collections/:id/responses", handleListResponses(db))
	api.DELETE("/collect/responses/:id", handleDeleteResponse(db))
	api.POST("/collect/responses/batch-delete", handleBatchDeleteResponses(db))
	api.GET("/collect/collections/:id/stats", handleStats(db))

	// 数据集：可复用的选项库，供单选/多选字段关联
	api.GET("/collect/datasets", handleListDatasets(db))
	api.POST("/collect/datasets", handleCreateDataset(db))
	api.GET("/collect/datasets/:id", handleGetDataset(db))
	api.PUT("/collect/datasets/:id", handleUpdateDataset(db))
	api.DELETE("/collect/datasets/:id", handleDeleteDataset(db))
	api.POST("/collect/datasets/:id/import", handleDatasetImport(db))
	// 从 Excel / CSV 文件导入：先 preview 选列，再 import 写入
	api.POST("/collect/datasets/:id/import/preview", handlePreviewDatasetImport(db))
	api.POST("/collect/datasets/:id/import/file", handleImportDatasetFile(db))
	// 条目单条操作：上千条时逐个改，不能整体重写
	api.GET("/collect/datasets/:id/items", handleListDatasetItems(db))
	api.POST("/collect/datasets/:id/items", handleCreateDatasetItem(db))
	api.PUT("/collect/datasets/:id/items/:itemId", handleUpdateDatasetItem(db))
	api.DELETE("/collect/datasets/:id/items/:itemId", handleDeleteDatasetItem(db))
	// 反查：哪些表单引用了这个数据集
	api.GET("/collect/datasets/:id/usage", handleDatasetUsage(db))

	// 维度组合（扫码二维码背后的产品/车间等组合）
	api.GET("/collect/collections/:id/units", handleListUnits(db))
	api.POST("/collect/collections/:id/units", handleCreateUnit(db))
	api.POST("/collect/collections/:id/units/import", handleImportUnits(db))
	api.PUT("/collect/collections/:id/units/:unitId", handleUpdateUnit(db))
	api.DELETE("/collect/collections/:id/units/:unitId", handleDeleteUnit(db))
	api.GET("/collect/collections/:id/units/stats", handleUnitStats(db))
	// 从数据集一键生成维度组合（单维度或笛卡尔积）
	api.POST("/collect/collections/:id/units/generate", handleGenerateUnitsFromDatasets(db))

	api.POST("/collect/collections/:id/roster-check", handleRosterCheck(db))

	api.GET("/collect/collections/:id/export", handleExport(db))
	api.GET("/collect/collections/:id/attachments.zip", handleZipExport(db))
	api.GET("/collect/attachments/:id/download", handleDownloadAttachment(db))

	// 二维码图片（认证版，路径带 -auth 后缀与公开版区分）。
	//
	// 标签页一次要几百张图，公开组 20 次/分钟的限流会让整页二维码变空白，
	// 所以后台页面走这个认证接口：前端用 axios 取回 blob 再转 URL，
	// 既带上了 token，也不占用公开限流额度。
	// 注意路径必须与公开组的 /collect/qrcode 不同——同一路径在两处注册
	// Gin 会冲突，实际只有先注册的那个生效（踩过）。
	api.GET("/collect/qrcode-auth", handleQRCode)
}

// setupPublicRoutes 挂填写者接口（publicGroup：免登录，走框架 IP 限流）。
// 全部以分享 token 寻址，token 不可枚举（22 位随机串）。
func setupPublicRoutes(api *gin.RouterGroup, db *gorm.DB) {
	// 二维码图片：填写页分享弹窗、扫码页与维度页预览都要用，内容由调用方给定，
	// 不含任何数据，所以放公开组（否则未登录的填写页拿不到图）。
	//
	// 注意：公开组有 IP 限流（默认 20 次/分钟），标签页一次要几百张图会 429。
	// 所以标签页与维度页改走认证组的 /collect/qrcode-auth，
	// 用 axios 带 token 取回后转 blob URL，绕开限流。
	api.GET("/collect/qrcode", handleQRCode)

	api.GET("/collect/public/:token", handlePublicView(db))
	api.POST("/collect/public/:token", handlePublicSubmit(db))
	api.POST("/collect/public/:token/upload", handlePublicUpload(db))
	api.GET("/collect/public/:token/mine", handlePublicMine(db))
	api.PUT("/collect/public/:token/mine", handlePublicUpdateMine(db))
	// 扫码短码：二维码只带 8 位短码，服务端反查维度组合后预填并锁定维度字段
	api.GET("/collect/scan/:code", handlePublicScanView(db))
	api.POST("/collect/scan/:code", handlePublicScanSubmit(db))
	api.GET("/collect/scan/:code/mine", handlePublicScanMine(db))
	api.PUT("/collect/scan/:code/mine", handlePublicScanUpdateMine(db))
}
