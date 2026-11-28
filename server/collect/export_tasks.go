package collect

import (
	"fmt"
	"strings"
	"time"

	"smallgo/server/database"
	"smallgo/server/logger"
	"smallgo/server/response"
	"smallgo/server/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	ExportKindManual    = "manual"
	ExportKindScheduled = "scheduled"
	ExportKindTest      = "test"

	ExportStatusRunning = "running"
	ExportStatusSuccess = "success"
	ExportStatusFailed  = "failed"

	ExportEmailDisabled = "disabled"
	ExportEmailSending  = "sending"
	ExportEmailSent     = "sent"
	ExportEmailFailed   = "failed"
)

type ExportTask struct {
	ID          uint      `gorm:"primarykey" json:"id"`
	UserID      uint      `gorm:"index;not null" json:"user_id"`
	Kind        string    `gorm:"size:16;not null" json:"kind"`
	Status      string    `gorm:"size:16;not null" json:"status"`
	FileName    string    `gorm:"size:255" json:"file_name"`
	RecordCount int       `gorm:"default:0" json:"record_count"`
	EmailStatus string    `gorm:"size:16" json:"email_status"`
	Error       string    `gorm:"type:text" json:"error"`
	CreatedAt   time.Time `gorm:"index" json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type exportTaskView struct {
	ID          uint      `json:"id"`
	Kind        string    `json:"kind"`
	Status      string    `json:"status"`
	FileName    string    `json:"file_name"`
	RecordCount int       `json:"record_count"`
	EmailStatus string    `json:"email_status"`
	Error       string    `json:"error"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func init() {
	database.RegisterModels(&ExportTask{})
}

func newExportTaskView(task ExportTask) exportTaskView {
	return exportTaskView{
		ID:          task.ID,
		Kind:        task.Kind,
		Status:      task.Status,
		FileName:    task.FileName,
		RecordCount: task.RecordCount,
		EmailStatus: task.EmailStatus,
		Error:       task.Error,
		CreatedAt:   task.CreatedAt,
		UpdatedAt:   task.UpdatedAt,
	}
}

func handleExportHistory(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		page := utils.Atoi(c.Query("page"), 1)
		pageSize := utils.Atoi(c.Query("pageSize"), 20)
		page, pageSize = utils.NormalizePage(page, pageSize)
		userID := currentUserID(c)

		var total int64
		if err := db.Model(&ExportTask{}).Where("user_id = ?", userID).Count(&total).Error; err != nil {
			response.ErrorInternal(c, "查询导出历史失败")
			return
		}
		var tasks []ExportTask
		if err := db.Where("user_id = ?", userID).
			Order("created_at DESC, id DESC").
			Offset(utils.Offset(page, pageSize)).
			Limit(pageSize).
			Find(&tasks).Error; err != nil {
			response.ErrorInternal(c, "查询导出历史失败")
			return
		}
		items := make([]exportTaskView, 0, len(tasks))
		for i := range tasks {
			items = append(items, newExportTaskView(tasks[i]))
		}
		response.SuccessPage(c, items, total, page, pageSize)
	}
}

func createExportTask(db *gorm.DB, userID uint, kind, status, emailStatus string) (ExportTask, error) {
	task := ExportTask{
		UserID:      userID,
		Kind:        kind,
		Status:      status,
		EmailStatus: emailStatus,
	}
	err := db.Create(&task).Error
	return task, err
}

func updateExportTask(db *gorm.DB, taskID uint, updates map[string]interface{}) error {
	return db.Model(&ExportTask{}).Where("id = ?", taskID).Updates(updates).Error
}

func scheduledExportTaskExists(db *gorm.DB, userID uint, slot time.Time) (bool, error) {
	start := time.Date(slot.Year(), slot.Month(), slot.Day(), slot.Hour(), slot.Minute(), 0, 0, slot.Location())
	var count int64
	err := db.Model(&ExportTask{}).
		Where("user_id = ? AND kind = ? AND created_at >= ? AND created_at < ?", userID, ExportKindScheduled, start, start.Add(24*time.Hour)).
		Count(&count).Error
	return count > 0, err
}

func sanitizeExportError(err error, secrets ...string) string {
	if err == nil {
		return ""
	}
	message := err.Error()
	for _, secret := range secrets {
		if secret = strings.TrimSpace(secret); secret != "" {
			message = strings.ReplaceAll(message, secret, "***")
		}
	}
	runes := []rune(message)
	if len(runes) > 1000 {
		message = string(runes[:1000])
	}
	return message
}

func executeExportTask(db *gorm.DB, taskID, userID uint, settings exportSettings, now time.Time, kind exportRunKind) {
	unlock := lockUserExport(userID)
	defer unlock()

	filename, data, records, err := generateUserExportFile(db, userID, settings, now)
	if err != nil {
		message := sanitizeExportError(err, settings.MailPassword)
		_ = writeExportStatusByKind(db, userID, now, kind, ExportStatusFailed, message)
		_ = updateExportTask(db, taskID, map[string]interface{}{
			"status": ExportStatusFailed,
			"error":  message,
		})
		logger.Error("用户 %d 导出任务 %d 失败: %s", userID, taskID, message)
		return
	}

	_ = updateExportTask(db, taskID, map[string]interface{}{
		"file_name":    filename,
		"record_count": records,
		"email_status": ExportEmailDisabled,
		"error":        "",
	})

	if !settings.EmailEnabled {
		_ = writeExportStatusByKind(db, userID, now, kind, ExportStatusSuccess, "")
		_ = updateExportTask(db, taskID, map[string]interface{}{"status": ExportStatusSuccess})
	} else {
		if !settings.mailConfigured() {
			message := "邮件配置不完整"
			_ = writeExportStatusByKind(db, userID, now, kind, ExportStatusFailed, message)
			_ = updateExportTask(db, taskID, map[string]interface{}{
				"status":       ExportStatusSuccess,
				"email_status": ExportEmailFailed,
				"error":        message,
			})
		} else {
			_ = updateExportTask(db, taskID, map[string]interface{}{"email_status": ExportEmailSending})
			subject := fmt.Sprintf("搜集通数据备份 %s", now.Format("2006-01-02"))
			body := fmt.Sprintf("共导出 %d 条搜集记录，附件为 Excel 文件，可直接打开。", records)
			if mailErr := sendMail(settings.smtpConfig(), subject, body, filename, data); mailErr != nil {
				message := sanitizeExportError(mailErr, settings.MailPassword)
				_ = writeExportStatusByKind(db, userID, now, kind, ExportStatusFailed, message)
				_ = updateExportTask(db, taskID, map[string]interface{}{
					"status":       ExportStatusSuccess,
					"email_status": ExportEmailFailed,
					"error":        message,
				})
			} else {
				_ = writeExportStatusByKind(db, userID, now, kind, ExportStatusSuccess, "")
				_ = updateExportTask(db, taskID, map[string]interface{}{
					"status":       ExportStatusSuccess,
					"email_status": ExportEmailSent,
					"error":        "",
				})
			}
		}
	}

	if kind == exportRunScheduled && settings.KeepDays > 0 {
		if err := cleanupExportFiles(userID, settings.KeepDays, now); err != nil {
			logger.Error("清理用户 %d 导出文件失败: %v", userID, err)
		}
	}
}

func handleTestExportMail(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := currentUserID(c)
		settings, err := loadExportSettings(db, userID)
		if err != nil {
			response.ErrorInternal(c, "读取邮件配置失败")
			return
		}
		if !settings.mailConfigured() {
			response.ErrorBadRequest(c, "邮件配置不完整")
			return
		}
		task, err := createExportTask(db, userID, ExportKindTest, ExportStatusRunning, ExportEmailSending)
		if err != nil {
			response.ErrorInternal(c, "创建测试任务失败")
			return
		}
		if err := sendMail(settings.smtpConfig(), "搜集通邮件测试", "这是一封搜集通测试邮件，收到后说明邮件配置可用。", "", nil); err != nil {
			message := sanitizeExportError(err, settings.MailPassword)
			_ = updateExportTask(db, task.ID, map[string]interface{}{
				"status":       ExportStatusFailed,
				"email_status": ExportEmailFailed,
				"error":        message,
			})
			response.ErrorInternal(c, message)
			return
		}
		_ = updateExportTask(db, task.ID, map[string]interface{}{
			"status":       ExportStatusSuccess,
			"email_status": ExportEmailSent,
			"error":        "",
		})
		response.Success(c, gin.H{"sent": true})
	}
}
