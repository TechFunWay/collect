package collect

import (
	"strings"

	"smallgo/server/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// maxCopyTitleLen 复制时追加「的副本」，标题超长就截断原题，避免撑爆 120 字上限。
const maxCopyTitleLen = MaxTitleLen

// copyTitle 生成副本标题：优先「原标题（副本）」，太长时截断原标题。
func copyTitle(src string) string {
	suffix := "（副本）"
	t := strings.TrimSpace(src)
	limit := maxCopyTitleLen - len([]rune(suffix))
	if r := []rune(t); len(r) > limit {
		t = string(r[:limit])
	}
	return t + suffix
}

// handleCopyCollection 复制搜集：字段定义、判重设置、允许修改/需要审核、
// 提交后提示照抄；不复制任何提交明细与附件，也不复制截止时间与关闭状态
// （复制出来的是可直接用的新表单，创建时间就是复制时间）。
func handleCopyCollection(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		src, ok := collectionForOrganizer(db, c, "id")
		if !ok {
			return
		}

		copyColl := Collection{
			UserID:        currentUserID(c),
			Token:         newShareToken(),
			Title:         copyTitle(src.Title),
			Description:   src.Description,
			Fields:        src.Fields,
			Status:        StatusOpen,
			AllowEdit:     src.AllowEdit,
			RequireReview: src.RequireReview,
			DedupField:    src.DedupField,
			DedupStrategy: src.DedupStrategy,
			AfterMessage:  src.AfterMessage,
		}
		if err := db.Create(&copyColl).Error; err != nil {
			response.ErrorInternal(c, "复制失败")
			return
		}
		// 同 handleCreateCollection：GORM 会把 default:true 列的 false 零值跳过并回填，
		// 源表单关掉的开关必须显式写回去，否则副本会悄悄变成开启。
		if !src.AllowEdit {
			if err := db.Exec("UPDATE collections SET allow_edit = ? WHERE id = ?", false, copyColl.ID).Error; err != nil {
				response.ErrorInternal(c, "复制失败")
				return
			}
			copyColl.AllowEdit = false
		}
		if !src.RequireReview {
			if err := db.Exec("UPDATE collections SET require_review = ? WHERE id = ?", false, copyColl.ID).Error; err != nil {
				response.ErrorInternal(c, "复制失败")
				return
			}
			copyColl.RequireReview = false
		}
		copyColl.ResponseCount = 0
		if fields, err := ParseFields(copyColl.Fields); err == nil {
			copyColl.FieldsList = fields
		}
		response.Success(c, copyColl)
	}
}
