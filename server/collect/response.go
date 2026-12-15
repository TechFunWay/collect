package collect

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"smallgo/server/response"
	"smallgo/server/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// handleListResponses 分页回收列表：值 + 附件摘要，按提交时间倒序。
// ?q= 关键词可选：对判重值与提交内容（Values JSON 文本）做包含匹配，
// 供组织者在手机上快速定位某人的提交。
func handleListResponses(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		coll, ok := collectionForOrganizer(db, c, "id")
		if !ok {
			return
		}

		status := strings.TrimSpace(c.Query("status"))
		if status != "" && !validRecordStatus(status) {
			response.ErrorBadRequest(c, "状态无效")
			return
		}

		page := utils.Atoi(c.Query("page"), 1)
		pageSize := utils.Atoi(c.Query("pageSize"), 20)
		page, pageSize = utils.NormalizePage(page, pageSize)

		query := db.Model(&Response{}).Where("collection_id = ?", coll.ID)
		if status != "" {
			query = query.Where("status = ?", status)
		}
		if q := strings.TrimSpace(c.Query("q")); q != "" {
			like := "%" + escapeLike(q) + "%"
			// values 是 SQLite 关键字，必须带引号引用列名。
			query = query.Where("`dedup_value` LIKE ? ESCAPE '\\' OR `values` LIKE ? ESCAPE '\\'", like, like)
		}
		var total int64
		if err := query.Count(&total).Error; err != nil {
			response.ErrorInternal(c, "查询失败")
			return
		}

		// 排序走统一解析，与导出、打印保持一致
		sortSpec := parseRecordSort(c)
		var rows []Response
		if err := query.Order(sortSpec.OrderBy()).
			Offset(utils.Offset(page, pageSize)).
			Limit(pageSize).
			Find(&rows).Error; err != nil {
			response.ErrorInternal(c, "查询失败")
			return
		}

		items := make([]gin.H, 0, len(rows))
		for i := range rows {
			items = append(items, responseItem(db, &rows[i]))
		}
		response.SuccessPage(c, items, total, page, pageSize)
	}
}

// escapeLike 转义 LIKE 通配符，用户输入的 % _ 按字面匹配。
func escapeLike(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "%", "\\%")
	return strings.ReplaceAll(s, "_", "\\_")
}

// responseItem 组装单条回收记录的输出（值 + 附件摘要 + 修改码）。
func responseItem(db *gorm.DB, resp *Response) gin.H {
	type attInfo struct {
		ID       uint   `json:"id"`
		FieldKey string `json:"field_key"`
		Name     string `json:"name"`
		Size     int64  `json:"size"`
	}
	var atts []Attachment
	db.Where("response_id = ?", resp.ID).Order("id ASC").Find(&atts)
	attList := make([]attInfo, 0, len(atts))
	for _, a := range atts {
		attList = append(attList, attInfo{ID: a.ID, FieldKey: a.FieldKey, Name: a.OriginalName, Size: a.Size})
	}

	var raw json.RawMessage
	if resp.Values != "" {
		raw = json.RawMessage(resp.Values)
	} else {
		raw = json.RawMessage("{}")
	}
	return gin.H{
		"id":           resp.ID,
		"values":       raw,
		"attachments":  attList,
		"dedup_value":  resp.DedupValue,
		"edit_code":    resp.EditCode,
		"submitter_ip": resp.SubmitterIP,
		"status":       normalizeRecordStatus(resp.Status),
		"review_note":  resp.ReviewNote,
		"submitted_at": resp.SubmittedAt,
		"updated_at":   resp.UpdatedAt,
	}
}

// handleDeleteResponse 软删除单条提交，附件保留供回收站恢复。
func handleDeleteResponse(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil || id == 0 {
			response.ErrorBadRequest(c, "无效的 ID")
			return
		}
		var resp Response
		if err := db.First(&resp, uint(id)).Error; err != nil {
			response.ErrorNotFound(c, "提交不存在")
			return
		}
		var coll Collection
		if err := db.First(&coll, resp.CollectionID).Error; err != nil || coll.UserID != currentUserID(c) {
			response.ErrorNotFound(c, "提交不存在")
			return
		}
		if err := db.Delete(&resp).Error; err != nil {
			response.ErrorInternal(c, "删除失败")
			return
		}
		response.Success(c, nil)
	}
}

// handleBatchDeleteResponses 批量软删除提交，语义与单条删除一致：
// 附件保留，回收站可恢复。事务内一次校验全部归属，任一条越权则整体回滚，
// 不留下「删了一半」的中间状态。
func handleBatchDeleteResponses(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			IDs []uint `json:"ids"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求格式不正确")
			return
		}
		if len(req.IDs) == 0 || len(req.IDs) > maxBatchRecordStatus {
			response.ErrorBadRequest(c, fmt.Sprintf("记录数量须在 1 到 %d 之间", maxBatchRecordStatus))
			return
		}

		ids := make([]uint, 0, len(req.IDs))
		seen := make(map[uint]struct{}, len(req.IDs))
		for _, id := range req.IDs {
			if id == 0 {
				response.ErrorBadRequest(c, "无效的记录 ID")
				return
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}

		userID := currentUserID(c)
		err := db.Transaction(func(tx *gorm.DB) error {
			var owned []Response
			if err := tx.Joins("JOIN collections ON collections.id = responses.collection_id").
				Where("responses.id IN ? AND collections.user_id = ? AND collections.deleted_at IS NULL", ids, userID).
				Find(&owned).Error; err != nil {
				return err
			}
			if len(owned) != len(ids) {
				return errRecordStatusNotOwned
			}
			return tx.Where("id IN ?", ids).Delete(&Response{}).Error
		})
		if err != nil {
			if err == errRecordStatusNotOwned {
				response.ErrorNotFound(c, "部分提交不存在或不属于当前用户")
				return
			}
			response.ErrorInternal(c, "批量删除失败")
			return
		}
		response.Success(c, gin.H{"deleted": len(ids)})
	}
}
