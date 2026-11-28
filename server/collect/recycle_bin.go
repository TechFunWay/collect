package collect

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"smallgo/server/config"
	"smallgo/server/database"
	"smallgo/server/logger"
	"smallgo/server/response"
	"smallgo/server/scheduler"
	"smallgo/server/sysconfig"
	"smallgo/server/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	recycleBinTypeCollection = "collection"
	recycleBinTypeRecord     = "record"

	recycleBinRetentionKey         = "recycle_bin_retention_days"
	defaultRecycleBinRetentionDays = 30
)

type recycleBinItem struct {
	ID            uint      `json:"id"`
	Type          string    `json:"type"`
	Title         string    `json:"title"`
	Subtitle      string    `json:"subtitle"`
	DeletedAt     time.Time `json:"deleted_at"`
	ResponseCount int64     `json:"response_count"`
	CollectionID  uint      `json:"collection_id"`
}

type recycleBinRestoreRequest struct {
	Type string `json:"type"`
	ID   uint   `json:"id"`
}

func init() {
	scheduler.Register(scheduler.Job{
		Name:  "collect_recycle_bin_cleanup",
		Daily: "04:00",
		Run:   runRecycleBinCleanup,
	})
}

func recycleBinRetentionDays(db *gorm.DB) int {
	value, err := sysconfig.GetConfig(db, recycleBinRetentionKey, 0)
	if err != nil {
		return defaultRecycleBinRetentionDays
	}
	days, err := strconv.Atoi(value)
	if err != nil || days < 0 || days > 3650 {
		return defaultRecycleBinRetentionDays
	}
	return days
}

// handleListRecycleBin 返回当前用户的软删除搜集与记录，按删除时间倒序。
func handleListRecycleBin(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		itemType := strings.TrimSpace(c.DefaultQuery("type", "all"))
		if itemType == "" {
			itemType = "all"
		}
		if itemType != "all" && itemType != recycleBinTypeCollection && itemType != recycleBinTypeRecord {
			response.ErrorBadRequest(c, "类型无效")
			return
		}

		page := utils.Atoi(c.Query("page"), 1)
		pageSize := utils.Atoi(c.Query("pageSize"), 20)
		page, pageSize = utils.NormalizePage(page, pageSize)
		userID := currentUserID(c)
		items := make([]recycleBinItem, 0)

		if itemType == "all" || itemType == recycleBinTypeCollection {
			var collections []Collection
			if err := db.Unscoped().
				Where("user_id = ? AND deleted_at IS NOT NULL", userID).
				Order("deleted_at DESC").
				Find(&collections).Error; err != nil {
				response.ErrorInternal(c, "查询失败")
				return
			}
			for i := range collections {
				var count int64
				db.Model(&Response{}).Where("collection_id = ?", collections[i].ID).Count(&count)
				items = append(items, recycleBinItem{
					ID:            collections[i].ID,
					Type:          recycleBinTypeCollection,
					Title:         collections[i].Title,
					DeletedAt:     collections[i].DeletedAt.Time,
					ResponseCount: count,
					CollectionID:  collections[i].ID,
				})
			}
		}

		if itemType == "all" || itemType == recycleBinTypeRecord {
			var rows []struct {
				Response
				CollectionTitle string `gorm:"column:collection_title"`
			}
			if err := db.Unscoped().Model(&Response{}).
				Select("responses.*, collections.title AS collection_title").
				Joins("JOIN collections ON collections.id = responses.collection_id").
				Where("collections.user_id = ? AND responses.deleted_at IS NOT NULL", userID).
				Order("responses.deleted_at DESC").
				Scan(&rows).Error; err != nil {
				response.ErrorInternal(c, "查询失败")
				return
			}
			for i := range rows {
				subtitle := strings.TrimSpace(rows[i].DedupValue)
				if subtitle == "" {
					subtitle = fmt.Sprintf("记录 #%d", rows[i].ID)
				}
				items = append(items, recycleBinItem{
					ID:           rows[i].ID,
					Type:         recycleBinTypeRecord,
					Title:        rows[i].CollectionTitle,
					Subtitle:     subtitle,
					DeletedAt:    rows[i].DeletedAt.Time,
					CollectionID: rows[i].CollectionID,
				})
			}
		}

		sort.SliceStable(items, func(i, j int) bool {
			if items[i].DeletedAt.Equal(items[j].DeletedAt) {
				if items[i].Type == items[j].Type {
					return items[i].ID > items[j].ID
				}
				return items[i].Type > items[j].Type
			}
			return items[i].DeletedAt.After(items[j].DeletedAt)
		})

		total := len(items)
		start := utils.Offset(page, pageSize)
		if start > total {
			start = total
		}
		end := start + pageSize
		if end > total {
			end = total
		}
		response.Success(c, gin.H{
			"items":          items[start:end],
			"total":          total,
			"page":           page,
			"pageSize":       pageSize,
			"retention_days": recycleBinRetentionDays(db),
		})
	}
}

// handleRestoreRecycleBin 恢复软删除搜集或记录；记录恢复前要求所属搜集已恢复。
func handleRestoreRecycleBin(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req recycleBinRestoreRequest
		if err := c.ShouldBindJSON(&req); err != nil || req.ID == 0 {
			response.ErrorBadRequest(c, "请求格式不正确")
			return
		}
		userID := currentUserID(c)

		switch req.Type {
		case recycleBinTypeCollection:
			var coll Collection
			if err := db.Unscoped().Where("id = ? AND user_id = ?", req.ID, userID).First(&coll).Error; err != nil {
				response.ErrorNotFound(c, "搜集不存在")
				return
			}
			if !coll.DeletedAt.Valid {
				response.ErrorBadRequest(c, "该搜集未在回收站")
				return
			}
			if err := db.Unscoped().Model(&Collection{}).Where("id = ?", coll.ID).Update("deleted_at", nil).Error; err != nil {
				response.ErrorInternal(c, "恢复失败")
				return
			}
		case recycleBinTypeRecord:
			var resp Response
			if err := db.Unscoped().Where("id = ?", req.ID).First(&resp).Error; err != nil {
				response.ErrorNotFound(c, "记录不存在")
				return
			}
			var coll Collection
			if err := db.Unscoped().Where("id = ?", resp.CollectionID).First(&coll).Error; err != nil || coll.UserID != userID {
				response.ErrorNotFound(c, "记录不存在")
				return
			}
			if coll.DeletedAt.Valid {
				response.ErrorBadRequest(c, "请先恢复所属搜集")
				return
			}
			if !resp.DeletedAt.Valid {
				response.ErrorBadRequest(c, "该记录未在回收站")
				return
			}
			if err := db.Unscoped().Model(&Response{}).Where("id = ?", resp.ID).Update("deleted_at", nil).Error; err != nil {
				response.ErrorInternal(c, "恢复失败")
				return
			}
		default:
			response.ErrorBadRequest(c, "类型无效")
			return
		}
		response.Success(c, nil)
	}
}

// handlePurgeRecycleBinItem 彻底删除回收站项，并级联清理数据库行与附件文件。
func handlePurgeRecycleBinItem(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil || id == 0 {
			response.ErrorBadRequest(c, "无效的 ID")
			return
		}
		userID := currentUserID(c)

		switch c.Param("type") {
		case recycleBinTypeCollection:
			var coll Collection
			if err := db.Unscoped().Where("id = ? AND user_id = ?", id, userID).First(&coll).Error; err != nil {
				response.ErrorNotFound(c, "搜集不存在")
				return
			}
			if !coll.DeletedAt.Valid {
				response.ErrorBadRequest(c, "该搜集未在回收站")
				return
			}
			purged, err := purgeCollectionData(db, coll.ID, nil, true)
			if err != nil {
				response.ErrorInternal(c, "彻底删除失败")
				return
			}
			if !purged {
				response.ErrorNotFound(c, "搜集不存在或已恢复")
				return
			}
		case recycleBinTypeRecord:
			var resp Response
			if err := db.Unscoped().Where("id = ?", id).First(&resp).Error; err != nil {
				response.ErrorNotFound(c, "记录不存在")
				return
			}
			var coll Collection
			if err := db.Unscoped().Where("id = ?", resp.CollectionID).First(&coll).Error; err != nil || coll.UserID != userID {
				response.ErrorNotFound(c, "记录不存在")
				return
			}
			if !resp.DeletedAt.Valid {
				response.ErrorBadRequest(c, "该记录未在回收站")
				return
			}
			purged, err := purgeResponseData(db, coll.ID, resp.ID, nil, true)
			if err != nil {
				response.ErrorInternal(c, "彻底删除失败")
				return
			}
			if !purged {
				response.ErrorNotFound(c, "记录不存在或已恢复")
				return
			}
		default:
			response.ErrorBadRequest(c, "类型无效")
			return
		}
		response.Success(c, nil)
	}
}

func runRecycleBinCleanup() {
	db, err := database.InitDB(config.C.DBPath)
	if err != nil {
		logger.Error("回收站清理打开数据库失败: %v", err)
		return
	}
	defer database.CloseDB(db)

	days := recycleBinRetentionDays(db)
	if days == 0 {
		return
	}
	collections, records, err := purgeExpiredRecycleBin(db, days, time.Now())
	if err != nil {
		logger.Error("回收站清理失败: %v", err)
		return
	}
	if collections > 0 || records > 0 {
		logger.Info("回收站清理完成：彻底删除 %d 个搜集、%d 条记录", collections, records)
	}
}

// purgeExpiredRecycleBin 先清理过期搜集，再清理独立的过期记录，避免重复处理。
func purgeExpiredRecycleBin(db *gorm.DB, days int, now time.Time) (int, int, error) {
	if days <= 0 {
		return 0, 0, nil
	}
	cutoff := now.AddDate(0, 0, -days)

	var collections []Collection
	if err := db.Unscoped().
		Where("deleted_at IS NOT NULL AND deleted_at < ?", cutoff).
		Find(&collections).Error; err != nil {
		return 0, 0, err
	}
	collectionCount := 0
	for i := range collections {
		purged, err := purgeCollectionData(db, collections[i].ID, &cutoff, true)
		if err != nil {
			return collectionCount, 0, err
		}
		if purged {
			collectionCount++
		}
	}

	var responses []Response
	if err := db.Unscoped().
		Where("deleted_at IS NOT NULL AND deleted_at < ?", cutoff).
		Find(&responses).Error; err != nil {
		return collectionCount, 0, err
	}
	responseCount := 0
	for i := range responses {
		purged, err := purgeResponseData(db, responses[i].CollectionID, responses[i].ID, &cutoff, true)
		if err != nil {
			return collectionCount, responseCount, err
		}
		if purged {
			responseCount++
		}
	}
	return collectionCount, responseCount, nil
}
