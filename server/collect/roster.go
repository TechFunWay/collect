package collect

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"smallgo/server/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 催交核对：组织者贴入应交名单（姓名 / 手机号 / 编号等，每行一个），与
// 已提交记录的文本值比对，返回已交与未交清单。宁可多提醒也不漏报——
// 只做精确匹配（去空白、不区分大小写），不做包含匹配，避免「张三」误配
// 「张三丰」而漏催真正没交的人。

const (
	MaxRosterItems   = 2000
	MaxRosterItemLen = 120
)

// handleRosterCheck POST /collect/collections/:id/roster-check
// 请求 {"items": [...]}，应答 {"total","submitted","matched","missing"}。
func handleRosterCheck(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		coll, ok := collectionForOrganizer(db, c, "id")
		if !ok {
			return
		}
		var req struct {
			Items []string `json:"items"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求格式不正确")
			return
		}
		items, err := normalizeRosterItems(req.Items)
		if err != nil {
			response.ErrorBadRequest(c, err.Error())
			return
		}
		if len(items) == 0 {
			response.ErrorBadRequest(c, "名单不能为空")
			return
		}

		fields, perr := ParseFields(coll.Fields)
		if perr != nil {
			response.ErrorInternal(c, "字段定义损坏")
			return
		}

		var rows []Response
		if err := db.Where("collection_id = ?", coll.ID).Find(&rows).Error; err != nil {
			response.ErrorInternal(c, "查询失败")
			return
		}

		type matchedItem struct {
			Item       string `json:"item"`
			ResponseID uint   `json:"response_id"`
		}
		matched := make([]matchedItem, 0, len(items))
		missing := make([]string, 0)
		for _, item := range items {
			key := rosterKey(item)
			hit := uint(0)
			for i := range rows {
				if responseHasText(fields, coll, &rows[i], key) {
					hit = rows[i].ID
					break
				}
			}
			if hit > 0 {
				matched = append(matched, matchedItem{Item: item, ResponseID: hit})
			} else {
				missing = append(missing, item)
			}
		}
		response.Success(c, gin.H{
			"total":     len(items),
			"submitted": len(matched),
			"matched":   matched,
			"missing":   missing,
		})
	}
}

// normalizeRosterItems 清洗名单：逐项去空白、去重（保序），并限制数量与长度。
func normalizeRosterItems(in []string) ([]string, error) {
	if len(in) > MaxRosterItems {
		return nil, errRoster("名单最多 %d 项", MaxRosterItems)
	}
	seen := map[string]bool{}
	items := make([]string, 0, len(in))
	for _, raw := range in {
		item := strings.TrimSpace(raw)
		if item == "" {
			continue
		}
		if len([]rune(item)) > MaxRosterItemLen {
			return nil, errRoster("名单单条最长 %d 字：「%s…」", MaxRosterItemLen, truncateRunes(item, 10))
		}
		key := rosterKey(item)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		items = append(items, item)
	}
	return items, nil
}

// responseHasText 该提交的任意可比对文本是否等于 key（两边都已按 rosterKey 规范化）。
func responseHasText(fields []Field, coll *Collection, resp *Response, key string) bool {
	for _, t := range responseSearchTexts(fields, coll, resp) {
		if t == key {
			return true
		}
	}
	return false
}

// responseSearchTexts 提交记录的可比对文本集合：判重值 + 全部文本类值
// （text/phone/idcard/number/date/select 的字符串形态、多选的每个选项）。
func responseSearchTexts(fields []Field, coll *Collection, resp *Response) []string {
	values := decodeValues(resp.Values)
	texts := make([]string, 0, len(fields)+1)
	add := func(s string) {
		if s = rosterKey(s); s != "" {
			texts = append(texts, s)
		}
	}
	add(resp.DedupValue)
	for _, f := range fields {
		switch t := values[f.Key].(type) {
		case string:
			add(t)
		case float64:
			add(strconv.FormatFloat(t, 'f', -1, 64))
		case []interface{}:
			for _, item := range t {
				if s, ok := item.(string); ok {
					add(s)
				}
			}
		}
	}
	return texts
}

// rosterKey 比对键规范化：去全部空白（含全角空格，unicode.IsSpace 已覆盖）、
// ASCII 统一大写，使「110 101…」与「110101…」、「...x」与「...X」可互相匹配。
func rosterKey(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) {
			continue
		}
		b.WriteRune(unicode.ToUpper(r))
	}
	return b.String()
}

func errRoster(format string, args ...interface{}) error {
	return fmt.Errorf(format, args...)
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
