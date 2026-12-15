package collect

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"smallgo/server/database"
	"smallgo/server/realtime"
	"smallgo/server/response"
	"smallgo/server/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 搜集记录审核状态。新提交与内容修改都回到 pending，避免旧审核结果被复用。
const (
	RecordStatusPending = "pending"
	RecordStatusValid   = "valid"
	RecordStatusInvalid = "invalid"

	maxBatchRecordStatus = 500
)

var errRecordStatusNotOwned = errors.New("record does not belong to current user")

// initialRecordStatus 提交/修改后的初始审核状态：
// 搜集开了「需要审核」就是待审；关掉时直接算有效，省掉组织者逐条点通过。
func initialRecordStatus(coll *Collection) string {
	if coll != nil && !coll.RequireReview {
		return RecordStatusValid
	}
	return RecordStatusPending
}

func init() {
	// AutoMigrate 的 default:pending 只影响新列/新行；旧数据仍需显式回填。
	database.Upgrades = append(database.Upgrades, database.Upgrade{
		Version: "0.0.2",
		Name:    "collect_response_status_pending",
		Upgrade: migrateResponseStatus,
	})
}

func migrateResponseStatus(db *gorm.DB) error {
	return db.Model(&Response{}).
		Where("status IS NULL OR status = ''").
		Update("status", RecordStatusPending).Error
}

func validRecordStatus(status string) bool {
	switch status {
	case RecordStatusPending, RecordStatusValid, RecordStatusInvalid:
		return true
	default:
		return false
	}
}

func normalizeRecordStatus(status string) string {
	if validRecordStatus(status) {
		return status
	}
	return RecordStatusPending
}

func recordStatusLabel(status string) string {
	switch normalizeRecordStatus(status) {
	case RecordStatusValid:
		return "有效"
	case RecordStatusInvalid:
		return "无效"
	default:
		return "待审"
	}
}

type recordFilters struct {
	CollectionID uint
	Status       string
	Q            string
}

func parseRecordFilters(c *gin.Context) (recordFilters, bool) {
	filters := recordFilters{Q: strings.TrimSpace(c.Query("q"))}

	if raw := strings.TrimSpace(c.Query("collection_id")); raw != "" {
		id, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || id == 0 {
			response.ErrorBadRequest(c, "无效的搜集 ID")
			return recordFilters{}, false
		}
		filters.CollectionID = uint(id)
	}

	if status := strings.TrimSpace(c.Query("status")); status != "" {
		if !validRecordStatus(status) {
			response.ErrorBadRequest(c, "状态无效")
			return recordFilters{}, false
		}
		filters.Status = status
	}

	return filters, true
}

// recordsQuery 所有跨搜集查询的唯一入口：先按组织者 user_id 收敛，再叠加筛选。
func recordsQuery(db *gorm.DB, userID, collectionID uint, status, q string) *gorm.DB {
	query := db.Model(&Response{}).
		Joins("JOIN collections ON collections.id = responses.collection_id").
		Where("collections.user_id = ? AND collections.deleted_at IS NULL", userID)

	if collectionID != 0 {
		query = query.Where("responses.collection_id = ?", collectionID)
	}
	if status != "" {
		query = query.Where("responses.status = ?", status)
	}
	if q != "" {
		like := "%" + escapeLike(q) + "%"
		// values 是 SQLite 关键字，必须带引号引用列名。
		query = query.Where("(responses.`dedup_value` LIKE ? ESCAPE '\\' OR responses.`values` LIKE ? ESCAPE '\\')", like, like)
	}
	return query
}

type recordRow struct {
	Response
	CollectionTitle  string `gorm:"column:collection_title"`
	CollectionFields string `gorm:"column:collection_fields"`
}

func findRecordRows(db *gorm.DB, userID uint, filters recordFilters, order string, limit, offset int) ([]recordRow, error) {
	var rows []recordRow
	query := recordsQuery(db, userID, filters.CollectionID, filters.Status, filters.Q).
		Select("responses.*, collections.title AS collection_title, collections.fields AS collection_fields").
		Order(order)
	if limit > 0 {
		query = query.Limit(limit).Offset(offset)
	}
	err := query.Find(&rows).Error
	return rows, err
}

func recordStatusCounts(db *gorm.DB, userID, collectionID uint, q string) (map[string]int64, error) {
	counts := map[string]int64{
		RecordStatusPending: 0,
		RecordStatusValid:   0,
		RecordStatusInvalid: 0,
	}
	var grouped []struct {
		Status string
		Count  int64
	}
	if err := recordsQuery(db, userID, collectionID, "", q).
		Select("responses.status AS status, COUNT(*) AS count").
		Group("responses.status").
		Scan(&grouped).Error; err != nil {
		return nil, err
	}
	for _, row := range grouped {
		status := normalizeRecordStatus(row.Status)
		if _, ok := counts[status]; ok {
			counts[status] += row.Count
		}
	}
	return counts, nil
}

func recordListItem(db *gorm.DB, row *recordRow) gin.H {
	fields := []Field{}
	if parsed, err := ParseFields(row.CollectionFields); err == nil && parsed != nil {
		fields = parsed
	}
	item := responseItem(db, &row.Response)
	item["collection_id"] = row.CollectionID
	item["collection_title"] = row.CollectionTitle
	item["fields"] = fields
	item["status"] = normalizeRecordStatus(row.Status)
	return item
}

// handleListRecords 跨搜集分页列表；status_counts 忽略 status，但遵守 collection_id/q。
func handleListRecords(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		filters, ok := parseRecordFilters(c)
		if !ok {
			return
		}
		page := utils.Atoi(c.Query("page"), 1)
		pageSize := utils.Atoi(c.Query("pageSize"), 20)
		page, pageSize = utils.NormalizePage(page, pageSize)
		userID := currentUserID(c)

		var total int64
		if err := recordsQuery(db, userID, filters.CollectionID, filters.Status, filters.Q).Count(&total).Error; err != nil {
			response.ErrorInternal(c, "查询失败")
			return
		}
		// 排序走统一解析：这里原来写死降序，导致前端点排序后列表纹丝不动。
		// 跨表查询（join collections）列名要带 responses. 前缀。
		sortSpec := parseRecordSort(c)
		rows, err := findRecordRows(db, userID, filters, sortSpec.OrderByWithPrefix("responses."), pageSize, utils.Offset(page, pageSize))
		if err != nil {
			response.ErrorInternal(c, "查询失败")
			return
		}
		counts, err := recordStatusCounts(db, userID, filters.CollectionID, filters.Q)
		if err != nil {
			response.ErrorInternal(c, "查询失败")
			return
		}

		items := make([]gin.H, 0, len(rows))
		for i := range rows {
			items = append(items, recordListItem(db, &rows[i]))
		}
		response.Success(c, gin.H{
			"items":         items,
			"total":         total,
			"page":          page,
			"pageSize":      pageSize,
			"status_counts": counts,
		})
	}
}

type batchRecordStatusRequest struct {
	IDs    []uint `json:"ids"`
	Status string `json:"status"`
	Note   string `json:"note"`
}

// handleBatchRecordStatus 批量审核：事务内一次校验全部归属，任一失败整体回滚。
func handleBatchRecordStatus(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req batchRecordStatusRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求格式不正确")
			return
		}
		if !validRecordStatus(req.Status) {
			response.ErrorBadRequest(c, "状态无效")
			return
		}
		note := ""
		if req.Status == RecordStatusInvalid {
			note = strings.TrimSpace(req.Note)
			if note == "" {
				response.ErrorBadRequest(c, "驳回时必须填写审核说明")
				return
			}
			if len([]rune(note)) > 1000 {
				response.ErrorBadRequest(c, "审核说明不能超过 1000 字")
				return
			}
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
		groups := make(map[uint][]uint)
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
			if err := tx.Model(&Response{}).Where("id IN ?", ids).Updates(map[string]interface{}{
				"status":      req.Status,
				"review_note": note,
				"updated_at":  time.Now(),
			}).Error; err != nil {
				return err
			}
			for _, resp := range owned {
				groups[resp.CollectionID] = append(groups[resp.CollectionID], resp.ID)
			}
			return nil
		})
		if errors.Is(err, errRecordStatusNotOwned) {
			response.ErrorNotFound(c, "记录不存在")
			return
		}
		if err != nil {
			response.ErrorInternal(c, "审核失败")
			return
		}

		collectionIDs := make([]uint, 0, len(groups))
		for id := range groups {
			collectionIDs = append(collectionIDs, id)
		}
		sort.Slice(collectionIDs, func(i, j int) bool { return collectionIDs[i] < collectionIDs[j] })
		for _, collectionID := range collectionIDs {
			realtime.Publish(userID, "collect", gin.H{
				"collection_id": collectionID,
				"action":        "record_status",
				"ids":           groups[collectionID],
				"status":        req.Status,
				"review_note":   note,
			})
		}
		response.Success(c, gin.H{"updated": len(ids)})
	}
}
