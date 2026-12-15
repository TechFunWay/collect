package collect

import (
	"strings"

	"github.com/gin-gonic/gin"

	"smallgo/server/response"
)

// 记录排序。
//
// 列表、导出、打印三处必须用同一套排序，否则「看到的顺序」和「导出的顺序」
// 不一致，用户会以为导错了。所以这里统一解析，调用方只拿 ORDER BY 片段。

// 允许排序的字段。字段名走白名单，绝不把用户输入直接拼进 SQL。
//
// 排序字段用固定 SQL 片段映射，不拼列名，从根上杜绝注入。
var recordSortFields = map[string]string{
	"submitted":  "submitted_at",
	"updated":    "updated_at",
	"status":     "status",
	"collection": "collection_id",
}

// recordSort 解析后的排序。
type recordSort struct {
	Field string // 白名单内的字段键
	Desc  bool   // 是否降序
}

// parseRecordSort 从查询参数解析排序，非法值回退到默认（提交时间降序）。
//
// 参数：sort=submitted|updated|status|collection，order=asc|desc。
// 非法输入不报错，直接用默认——排序参数写错不该让整个列表打不开。
func parseRecordSort(c *gin.Context) recordSort {
	field := strings.ToLower(strings.TrimSpace(c.Query("sort")))
	if _, ok := recordSortFields[field]; !ok {
		field = "submitted"
	}
	order := strings.ToLower(strings.TrimSpace(c.Query("order")))
	desc := order != "asc" // 默认降序（最新的在前）
	if order == "" {
		desc = true
	}
	return recordSort{Field: field, Desc: desc}
}

// OrderBy 返回可直接用于 GORM Order 的片段。
//
// 统一附加 id 作为次级排序，保证同值记录的顺序稳定（否则翻页会重复/漏行）。
func (s recordSort) OrderBy() string {
	col, ok := recordSortFields[s.Field]
	if !ok {
		col = "submitted_at"
	}
	dir := "ASC"
	if s.Desc {
		dir = "DESC"
	}
	// id 跟随主排序方向，避免同值记录在翻页时抖动
	return col + " " + dir + ", id " + dir
}

// OrderByWithPrefix 返回带表名前缀的排序片段，用于跨表 join 的查询
// （如 records 导出要 join collections，列名必须加前缀才不歧义）。
func (s recordSort) OrderByWithPrefix(prefix string) string {
	col, ok := recordSortFields[s.Field]
	if !ok {
		col = "submitted_at"
	}
	dir := "ASC"
	if s.Desc {
		dir = "DESC"
	}
	return prefix + col + " " + dir + ", " + prefix + "id " + dir
}

// validateRecordSort 校验前端传来的排序是否合法，供需要严格校验的接口用。
func validateRecordSort(c *gin.Context) (recordSort, bool) {
	field := strings.ToLower(strings.TrimSpace(c.Query("sort")))
	if field != "" {
		if _, ok := recordSortFields[field]; !ok {
			response.ErrorBadRequest(c, "排序字段不支持")
			return recordSort{}, false
		}
	}
	order := strings.ToLower(strings.TrimSpace(c.Query("order")))
	if order != "" && order != "asc" && order != "desc" {
		response.ErrorBadRequest(c, "排序方向只能是 asc 或 desc")
		return recordSort{}, false
	}
	return parseRecordSort(c), true
}
