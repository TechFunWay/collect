package collect

import (
	"time"

	"smallgo/server/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 回收统计：按日趋势（近 14 天，缺数补零）+ 单选/多选选项分布 + 附件总量。
// 数据量按小微团队规模设计（几百份），直接全量取回在内存聚合。

// handleStats GET /collect/collections/:id/stats
func handleStats(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		coll, ok := collectionForOrganizer(db, c, "id")
		if !ok {
			return
		}
		fields, err := ParseFields(coll.Fields)
		if err != nil {
			response.ErrorInternal(c, "字段定义损坏")
			return
		}

		var rows []Response
		if err := db.Where("collection_id = ?", coll.ID).Find(&rows).Error; err != nil {
			response.ErrorInternal(c, "查询失败")
			return
		}

		// 近 14 天按日趋势。
		const trendDays = 14
		now := time.Now()
		todayStr := now.Format("2006-01-02")
		start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -(trendDays - 1))
		daily := make([]gin.H, trendDays)
		dayIndex := map[string]int{}
		for i := 0; i < trendDays; i++ {
			day := start.AddDate(0, 0, i).Format("2006-01-02")
			dayIndex[day] = i
			daily[i] = gin.H{"date": day, "count": 0}
		}
		todayCount := 0

		// 选项分布：单选按值、多选逐项计数；未填单独记。
		choiceFields := make([]Field, 0, 4)
		for _, f := range fields {
			if f.Type == FieldSelect || f.Type == FieldMultiselect {
				choiceFields = append(choiceFields, f)
			}
		}
		dist := make([]map[string]int, len(choiceFields))
		empties := make([]int, len(choiceFields))
		for i, f := range choiceFields {
			dist[i] = make(map[string]int, len(f.Options))
			for _, o := range f.Options {
				dist[i][o] = 0
			}
		}

		for i := range rows {
			day := rows[i].SubmittedAt.Local().Format("2006-01-02")
			if idx, ok := dayIndex[day]; ok {
				daily[idx]["count"] = daily[idx]["count"].(int) + 1
			}
			if day == todayStr {
				todayCount++
			}

			values := decodeValues(rows[i].Values)
			for ci, f := range choiceFields {
				v, present := values[f.Key]
				if !present || v == nil {
					empties[ci]++
					continue
				}
				switch t := v.(type) {
				case string:
					if t == "" {
						empties[ci]++
					} else if _, ok := dist[ci][t]; ok {
						dist[ci][t]++
					}
				case []interface{}:
					if len(t) == 0 {
						empties[ci]++
						continue
					}
					for _, item := range t {
						if s, ok := item.(string); ok {
							if _, ok := dist[ci][s]; ok {
								dist[ci][s]++
							}
						}
					}
				}
			}
		}

		choices := make([]gin.H, 0, len(choiceFields))
		for i, f := range choiceFields {
			counts := make([]gin.H, 0, len(f.Options))
			for _, o := range f.Options {
				counts = append(counts, gin.H{"option": o, "count": dist[i][o]})
			}
			choices = append(choices, gin.H{
				"key":    f.Key,
				"label":  f.Label,
				"type":   f.Type,
				"counts": counts,
				"empty":  empties[i],
			})
		}

		var att struct {
			Files int64
			Size  int64
		}
		db.Model(&Attachment{}).
			Select("COUNT(*) as files, COALESCE(SUM(size),0) as size").
			Where("collection_id = ?", coll.ID).
			Scan(&att)

		response.Success(c, gin.H{
			"total":       len(rows),
			"today":       todayCount,
			"daily":       daily,
			"choices":     choices,
			"attachments": gin.H{"files": att.Files, "size": att.Size},
		})
	}
}
