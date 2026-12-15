package collect

import (
	"fmt"
	"strings"

	"smallgo/server/response"
	"smallgo/server/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// handleExport 汇总导出：?format=csv（默认）或 json。
func handleExport(db *gorm.DB) gin.HandlerFunc {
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

		fields, err := ParseFields(coll.Fields)
		if err != nil {
			response.ErrorInternal(c, "字段定义损坏")
			return
		}

		query := db.Where("collection_id = ?", coll.ID)
		if status != "" {
			query = query.Where("status = ?", status)
		}
		if q := strings.TrimSpace(c.Query("q")); q != "" {
			like := "%" + escapeLike(q) + "%"
			query = query.Where("(`dedup_value` LIKE ? ESCAPE '\\' OR `values` LIKE ? ESCAPE '\\')", like, like)
		}
		// 按当前排序导出：用户在列表里怎么排，导出来就什么顺序。
		// 注意导出默认与列表一致（提交时间降序），不另外定默认值，
		// 否则「看到的」和「导出的」会不一致。
		sortSpec := parseRecordSort(c)
		var rows []Response
		if err := query.Order(sortSpec.OrderBy()).Find(&rows).Error; err != nil {
			response.ErrorInternal(c, "查询失败")
			return
		}

		format := c.DefaultQuery("format", "csv")
		switch format {
		case "json":
			exportJSON(c, db, coll, fields, rows)
		case "csv":
			exportCSV(c, coll, fields, rows)
		default:
			response.ErrorBadRequest(c, "不支持的导出格式")
		}
	}
}

// exportCSV 一列一字段的表格导出。UTF-8 BOM 由 utils.WriteCSV 处理；
// 单元格做公式注入防护（= + - @ 开头前置单引号）。
func exportCSV(c *gin.Context, coll *Collection, fields []Field, rows []Response) {
	header := make([]string, 0, len(fields)+6)
	header = append(header, "序号", "状态", "审核说明", "提交时间", "最近修改时间")
	if coll.DedupField != "" {
		if f := FindField(fields, coll.DedupField); f != nil {
			header = append(header, "判重字段（"+f.Label+"）")
		}
	}
	for _, f := range fields {
		header = append(header, f.Label)
	}

	data := make([][]string, 0, len(rows)+1)
	data = append(data, header)
	for i, r := range rows {
		values := decodeValues(r.Values)
		row := []string{
			fmt.Sprintf("%d", i+1),
			csvCell(recordStatusLabel(r.Status)),
			csvCell(r.ReviewNote),
			r.SubmittedAt.Local().Format("2006-01-02 15:04:05"),
			r.UpdatedAt.Local().Format("2006-01-02 15:04:05"),
		}
		if coll.DedupField != "" {
			if f := FindField(fields, coll.DedupField); f != nil {
				row = append(row, formatCellValue(*f, values[coll.DedupField]))
			}
		}
		for _, f := range fields {
			row = append(row, csvCell(formatCellValue(f, values[f.Key])))
		}
		data = append(data, row)
	}
	utils.WriteCSV(c, utils.ExportFilename(exportBaseName(coll.Title), "csv"), data)
}

// csvCell 公式注入防护：电子表格会把 = + - @ 开头的单元格当公式执行。
func csvCell(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@':
		return "'" + s
	}
	return s
}

// exportJSON 结构化导出：字段定义 + 全部提交（含附件元信息），供二次处理。
func exportJSON(c *gin.Context, db *gorm.DB, coll *Collection, fields []Field, rows []Response) {
	type attInfo struct {
		FieldKey string `json:"field_key"`
		Name     string `json:"name"`
		Size     int64  `json:"size"`
	}
	type item struct {
		ID          uint      `json:"id"`
		Status      string    `json:"status"`
		ReviewNote  string    `json:"review_note"`
		Values      string    `json:"values"`
		Attachments []attInfo `json:"attachments"`
		DedupValue  string    `json:"dedup_value"`
		SubmittedAt string    `json:"submitted_at"`
		UpdatedAt   string    `json:"updated_at"`
	}

	items := make([]item, 0, len(rows))
	for _, r := range rows {
		var atts []Attachment
		if err := db.Where("response_id = ?", r.ID).Find(&atts).Error; err != nil {
			atts = nil
		}
		list := make([]attInfo, 0, len(atts))
		for _, a := range atts {
			list = append(list, attInfo{FieldKey: a.FieldKey, Name: a.OriginalName, Size: a.Size})
		}
		items = append(items, item{
			ID:          r.ID,
			Status:      normalizeRecordStatus(r.Status),
			ReviewNote:  r.ReviewNote,
			Values:      r.Values,
			Attachments: list,
			DedupValue:  r.DedupValue,
			SubmittedAt: r.SubmittedAt.Local().Format("2006-01-02 15:04:05"),
			UpdatedAt:   r.UpdatedAt.Local().Format("2006-01-02 15:04:05"),
		})
	}

	payload := gin.H{
		"collection": gin.H{
			"title":       coll.Title,
			"description": coll.Description,
			"fields":      fields,
			"dedup_field": coll.DedupField,
		},
		"responses": items,
	}
	filename := utils.ExportFilename(exportBaseName(coll.Title), "json")
	if err := utils.WriteJSONFile(c, filename, payload); err != nil {
		response.ErrorInternal(c, "导出失败")
	}
}
