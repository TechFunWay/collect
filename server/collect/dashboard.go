package collect

import (
	"time"

	"smallgo/server/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const dashboardTrendDays = 14

type dashboardCollection struct {
	ID            uint   `json:"id"`
	Title         string `json:"title"`
	Status        string `json:"status"`
	ResponseCount int64  `json:"response_count"`
}

type dashboardTrendPoint struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

type dashboardData struct {
	TotalCollections int64                 `json:"total_collections"`
	TotalRecords     int64                 `json:"total_records"`
	StatusCounts     map[string]int64      `json:"status_counts"`
	Collections      []dashboardCollection `json:"collections"`
	Trend            []dashboardTrendPoint `json:"trend"`
}

// handleDashboard 返回当前用户的搜集概览、审核状态分布、搜集提交量 Top 8 与近 14 天趋势。
func handleDashboard(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		data, err := buildDashboard(db, currentUserID(c), time.Now())
		if err != nil {
			response.ErrorInternal(c, "查询失败")
			return
		}
		response.Success(c, data)
	}
}

func buildDashboard(db *gorm.DB, userID uint, now time.Time) (dashboardData, error) {
	data := dashboardData{
		StatusCounts: map[string]int64{
			RecordStatusPending: 0,
			RecordStatusValid:   0,
			RecordStatusInvalid: 0,
		},
		Collections: make([]dashboardCollection, 0),
	}

	if err := db.Model(&Collection{}).Where("user_id = ?", userID).Count(&data.TotalCollections).Error; err != nil {
		return dashboardData{}, err
	}
	if err := recordsQuery(db, userID, 0, "", "").Count(&data.TotalRecords).Error; err != nil {
		return dashboardData{}, err
	}
	counts, err := recordStatusCounts(db, userID, 0, "")
	if err != nil {
		return dashboardData{}, err
	}
	data.StatusCounts = counts

	if err := db.Model(&Collection{}).
		Select("collections.id, collections.title, collections.status, COUNT(responses.id) AS response_count").
		Joins("LEFT JOIN responses ON responses.collection_id = collections.id AND responses.deleted_at IS NULL").
		Where("collections.user_id = ? AND collections.deleted_at IS NULL", userID).
		Group("collections.id").
		Order("response_count DESC, collections.id DESC").
		Limit(8).
		Scan(&data.Collections).Error; err != nil {
		return dashboardData{}, err
	}

	trend, err := buildDashboardTrend(db, userID, now)
	if err != nil {
		return dashboardData{}, err
	}
	data.Trend = trend
	return data, nil
}

func buildDashboardTrend(db *gorm.DB, userID uint, now time.Time) ([]dashboardTrendPoint, error) {
	loc := now.Location()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	start := today.AddDate(0, 0, -(dashboardTrendDays - 1))
	end := today.AddDate(0, 0, 1)

	points := make([]dashboardTrendPoint, dashboardTrendDays)
	indexByDate := make(map[string]int, dashboardTrendDays)
	for i := 0; i < dashboardTrendDays; i++ {
		date := start.AddDate(0, 0, i).Format("2006-01-02")
		indexByDate[date] = i
		points[i] = dashboardTrendPoint{Date: date}
	}

	var rows []Response
	if err := recordsQuery(db, userID, 0, "", "").
		Where("responses.submitted_at >= ? AND responses.submitted_at < ?", start, end).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		date := rows[i].SubmittedAt.In(loc).Format("2006-01-02")
		if idx, ok := indexByDate[date]; ok {
			points[idx].Count++
		}
	}
	return points, nil
}
