package collect

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"smallgo/server/response"
	"smallgo/server/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type recordExportCollection struct {
	ID     uint
	Title  string
	Fields []Field
}

type recordExportColumn struct {
	CollectionID uint
	Field        Field
}

type recordExportAttachment struct {
	ID       uint   `json:"id"`
	FieldKey string `json:"field_key"`
	Name     string `json:"name"`
	Size     int64  `json:"size"`
}

type recordExportItem struct {
	ID              uint                     `json:"id"`
	CollectionID    uint                     `json:"collection_id"`
	CollectionTitle string                   `json:"collection_title"`
	Status          string                   `json:"status"`
	ReviewNote      string                   `json:"review_note"`
	Fields          []Field                  `json:"fields"`
	Values          map[string]interface{}   `json:"values"`
	Attachments     []recordExportAttachment `json:"attachments"`
	SubmittedAt     string                   `json:"submitted_at"`
	UpdatedAt       string                   `json:"updated_at"`
}

// handleExportRecords 按列表筛选条件导出跨搜集记录；不应用分页。
func handleExportRecords(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		filters, ok := parseRecordFilters(c)
		if !ok {
			return
		}
		format := strings.TrimSpace(c.DefaultQuery("format", "csv"))
		if format == "" {
			format = "csv"
		}
		if format != "csv" && format != "json" && format != "xlsx" {
			response.ErrorBadRequest(c, "不支持的导出格式")
			return
		}

		// 按当前排序导出，与列表看到的顺序一致。
		// 这里必须走统一解析：早先写死升序，导致降序列表导出来是升序。
		sortSpec := parseRecordSort(c)
		orderBy := sortSpec.OrderByWithPrefix("responses.")
		rows, err := findRecordRows(db, currentUserID(c), filters, orderBy, 0, 0)
		if err != nil {
			response.ErrorInternal(c, "查询失败")
			return
		}
		if format == "xlsx" {
			if month := strings.TrimSpace(c.Query("month")); month != "" {
				start, end, ok := parseMonthRange(month, time.Now())
				if !ok {
					response.ErrorBadRequest(c, "月份格式应为 YYYY-MM")
					return
				}
				rows = filterRecordRowsByMonth(rows, start, end)
			}
			data, err := buildRecordsXLSX(db, currentUserID(c), filters, rows, time.Now())
			if err != nil {
				response.ErrorInternal(c, "生成 Excel 失败")
				return
			}
			filename := utils.ExportFilename(exportBaseName("搜集记录"), "xlsx")
			c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
			c.Header("Content-Disposition", mimeFormatDisposition(filename))
			c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data)
			return
		}
		collections, err := recordExportCollections(rows)
		if err != nil {
			response.ErrorInternal(c, "字段定义损坏")
			return
		}

		switch format {
		case "json":
			exportRecordsJSON(c, db, filters, rows, collections)
		default:
			exportRecordsCSV(c, filters, rows, collections)
		}
	}
}

func recordExportCollections(rows []recordRow) (map[uint]recordExportCollection, error) {
	collections := make(map[uint]recordExportCollection)
	for i := range rows {
		row := &rows[i]
		if _, exists := collections[row.CollectionID]; exists {
			continue
		}
		fields, err := ParseFields(row.CollectionFields)
		if err != nil {
			return nil, err
		}
		if fields == nil {
			fields = []Field{}
		}
		collections[row.CollectionID] = recordExportCollection{
			ID:     row.CollectionID,
			Title:  row.CollectionTitle,
			Fields: fields,
		}
	}
	return collections, nil
}

func sortedRecordExportCollections(collections map[uint]recordExportCollection) []recordExportCollection {
	ids := make([]uint, 0, len(collections))
	for id := range collections {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	out := make([]recordExportCollection, 0, len(ids))
	for _, id := range ids {
		out = append(out, collections[id])
	}
	return out
}

func exportRecordsCSV(c *gin.Context, filters recordFilters, rows []recordRow, collections map[uint]recordExportCollection) {
	ordered := sortedRecordExportCollections(collections)
	multiCollection := filters.CollectionID == 0 && len(ordered) > 1

	columns := make([]recordExportColumn, 0)
	for _, coll := range ordered {
		for _, field := range coll.Fields {
			columns = append(columns, recordExportColumn{CollectionID: coll.ID, Field: field})
		}
	}

	header := make([]string, 0, 6+len(columns))
	header = append(header, "序号", "搜集名称", "状态", "审核说明", "提交时间", "最近修改时间")
	for _, column := range columns {
		label := column.Field.Label
		if multiCollection {
			label = collections[column.CollectionID].Title + " · " + label
		}
		header = append(header, csvCell(label))
	}

	data := make([][]string, 0, len(rows)+1)
	data = append(data, header)
	for i := range rows {
		row := &rows[i]
		values := decodeValues(row.Values)
		csvRow := []string{
			fmt.Sprintf("%d", i+1),
			csvCell(row.CollectionTitle),
			csvCell(recordStatusLabel(row.Status)),
			csvCell(row.ReviewNote),
			row.SubmittedAt.Local().Format("2006-01-02 15:04:05"),
			row.UpdatedAt.Local().Format("2006-01-02 15:04:05"),
		}
		for _, column := range columns {
			if column.CollectionID != row.CollectionID {
				csvRow = append(csvRow, "")
				continue
			}
			csvRow = append(csvRow, csvCell(formatCellValue(column.Field, values[column.Field.Key])))
		}
		data = append(data, csvRow)
	}

	utils.WriteCSV(c, utils.ExportFilename(exportBaseName("搜集记录"), "csv"), data)
}

func exportRecordsJSON(c *gin.Context, db *gorm.DB, filters recordFilters, rows []recordRow, collections map[uint]recordExportCollection) {
	items := make([]recordExportItem, 0, len(rows))
	for i := range rows {
		row := &rows[i]
		coll := collections[row.CollectionID]
		items = append(items, recordExportItem{
			ID:              row.ID,
			CollectionID:    row.CollectionID,
			CollectionTitle: row.CollectionTitle,
			Status:          normalizeRecordStatus(row.Status),
			ReviewNote:      row.ReviewNote,
			Fields:          coll.Fields,
			Values:          decodeValues(row.Values),
			Attachments:     recordExportAttachments(db, row.ID),
			SubmittedAt:     row.SubmittedAt.Local().Format("2006-01-02 15:04:05"),
			UpdatedAt:       row.UpdatedAt.Local().Format("2006-01-02 15:04:05"),
		})
	}

	payload := gin.H{
		"filters": gin.H{
			"collection_id": filters.CollectionID,
			"status":        filters.Status,
			"q":             filters.Q,
		},
		"items": items,
	}
	filename := utils.ExportFilename(exportBaseName("搜集记录"), "json")
	if err := utils.WriteJSONFile(c, filename, payload); err != nil {
		response.ErrorInternal(c, "导出失败")
	}
}

func recordExportAttachments(db *gorm.DB, responseID uint) []recordExportAttachment {
	var attachments []Attachment
	db.Where("response_id = ?", responseID).Order("id ASC").Find(&attachments)
	out := make([]recordExportAttachment, 0, len(attachments))
	for _, attachment := range attachments {
		out = append(out, recordExportAttachment{
			ID:       attachment.ID,
			FieldKey: attachment.FieldKey,
			Name:     attachment.OriginalName,
			Size:     attachment.Size,
		})
	}
	return out
}
