package collect

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestRecordSortOrderBy 排序片段生成：白名单、方向、次级排序。
func TestRecordSortOrderBy(t *testing.T) {
	cases := []struct {
		name     string
		spec     recordSort
		expected string
	}{
		{"默认提交降序", recordSort{Field: "submitted", Desc: true}, "submitted_at DESC, id DESC"},
		{"提交升序", recordSort{Field: "submitted", Desc: false}, "submitted_at ASC, id ASC"},
		{"按修改时间", recordSort{Field: "updated", Desc: true}, "updated_at DESC, id DESC"},
		{"按状态", recordSort{Field: "status", Desc: false}, "status ASC, id ASC"},
		{"非法字段回退", recordSort{Field: "evil; DROP TABLE", Desc: true}, "submitted_at DESC, id DESC"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.spec.OrderBy(); got != c.expected {
				t.Fatalf("got %q, want %q", got, c.expected)
			}
		})
	}
}

// TestRecordSortRejectsInjection 排序参数不能把用户输入拼进 SQL。
func TestRecordSortRejectsInjection(t *testing.T) {
	// 无论传什么，输出里都不该出现注入内容
	for _, evil := range []string{
		"submitted_at; DROP TABLE responses",
		"1=1 OR 1=1",
		"(SELECT 1)",
	} {
		spec := recordSort{Field: evil, Desc: true}
		got := spec.OrderBy()
		if strings.Contains(got, "DROP") || strings.Contains(got, "SELECT") || strings.Contains(got, "1=1") {
			t.Fatalf("注入内容泄漏到 SQL：%q", got)
		}
	}
}

// TestListRecordsRespectsSort 列表接口按 sort 参数返回不同顺序。
func TestListRecordsRespectsSort(t *testing.T) {
	r, _ := newTestAPI(t)

	// 建一个不需要审核的表单，方便直接提交
	_, cp := doJSON(t, r, http.MethodPost, "/api/collect/collections", 1, gin.H{
		"title":      "排序测试",
		"fields":     []Field{{Key: "f_name", Label: "姓名", Type: FieldText}},
		"allow_edit": true, "require_review": false,
	})
	collID := uint(dataMap(t, cp)["id"].(float64))

	// 拿 token 提交三条
	_, gp := doJSON(t, r, http.MethodGet, "/api/collect/collections/"+itoa(collID), 1, nil)
	token, _ := dataMap(t, gp)["token"].(string)
	if token == "" {
		t.Fatal("未取到分享 token")
	}
	for _, name := range []string{"甲", "乙", "丙"} {
		doJSON(t, r, http.MethodPost, "/api/collect/public/"+token, 0, gin.H{
			"values": gin.H{"f_name": name},
		})
	}

	// 升序
	w, ascP := doJSON(t, r, http.MethodGet, "/api/collect/collections/"+itoa(collID)+"/responses?sort=submitted&order=asc", 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("asc: %d %s", w.Code, w.Body.String())
	}
	ascNames := recordNames(dataMap(t, ascP))
	if len(ascNames) != 3 {
		t.Fatalf("应有 3 条，实际 %d：%v", len(ascNames), ascNames)
	}
	if ascNames[0] != "甲" || ascNames[2] != "丙" {
		t.Fatalf("升序首尾应为 甲…丙，实际 %v", ascNames)
	}

	// 降序
	_, descP := doJSON(t, r, http.MethodGet, "/api/collect/collections/"+itoa(collID)+"/responses?sort=submitted&order=desc", 1, nil)
	descNames := recordNames(dataMap(t, descP))
	if descNames[0] != "丙" || descNames[2] != "甲" {
		t.Fatalf("降序首尾应为 丙…甲，实际 %v", descNames)
	}
}

// TestExportRespectsSort 导出按排序输出，与列表顺序一致。
func TestExportRespectsSort(t *testing.T) {
	r, _ := newTestAPI(t)
	_, cp := doJSON(t, r, http.MethodPost, "/api/collect/collections", 1, gin.H{
		"title":      "导出排序",
		"fields":     []Field{{Key: "f_name", Label: "姓名", Type: FieldText}},
		"allow_edit": true, "require_review": false,
	})
	collID := uint(dataMap(t, cp)["id"].(float64))
	_, gp := doJSON(t, r, http.MethodGet, "/api/collect/collections/"+itoa(collID), 1, nil)
	token, _ := dataMap(t, gp)["token"].(string)
	for _, name := range []string{"甲", "乙", "丙"} {
		doJSON(t, r, http.MethodPost, "/api/collect/public/"+token, 0, gin.H{
			"values": gin.H{"f_name": name},
		})
	}

	w, body := doRaw(t, r, "/api/collect/collections/"+itoa(collID)+"/export?format=json&sort=submitted&order=desc", 1)
	if w.Code != http.StatusOK {
		t.Fatalf("export: %d %s", w.Code, string(body))
	}
	text := string(body)
	// 降序时「丙」应出现在「甲」之前
	iBing := strings.Index(text, "丙")
	iJia := strings.Index(text, "甲")
	if iBing < 0 || iJia < 0 {
		t.Fatalf("导出内容缺少记录：%s", text[:min(len(text), 200)])
	}
	if iBing > iJia {
		t.Fatalf("降序导出时丙应在甲之前，实际 丙@%d 甲@%d", iBing, iJia)
	}
}

// TestOrderByWithPrefix 跨表查询的排序片段要带表名前缀。
func TestOrderByWithPrefix(t *testing.T) {
	cases := []struct {
		name     string
		spec     recordSort
		expected string
	}{
		{"降序", recordSort{Field: "submitted", Desc: true}, "responses.submitted_at DESC, responses.id DESC"},
		{"升序", recordSort{Field: "submitted", Desc: false}, "responses.submitted_at ASC, responses.id ASC"},
		{"非法回退", recordSort{Field: "bad", Desc: true}, "responses.submitted_at DESC, responses.id DESC"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.spec.OrderByWithPrefix("responses."); got != c.expected {
				t.Fatalf("got %q, want %q", got, c.expected)
			}
		})
	}
}

// TestRecordsExportRespectsSort 跨搜集的记录导出接口必须跟随排序参数。
//
// 这个 bug 曾经真实存在：records_export 里写死了 submitted_at ASC，
// 导致列表切降序后导出的仍是升序。
func TestRecordsExportRespectsSort(t *testing.T) {
	r, _ := newTestAPI(t)
	_, cp := doJSON(t, r, http.MethodPost, "/api/collect/collections", 1, gin.H{
		"title":      "跨表排序",
		"fields":     []Field{{Key: "f_name", Label: "姓名", Type: FieldText}},
		"allow_edit": true, "require_review": false,
	})
	collID := uint(dataMap(t, cp)["id"].(float64))
	_, gp := doJSON(t, r, http.MethodGet, "/api/collect/collections/"+itoa(collID), 1, nil)
	token, _ := dataMap(t, gp)["token"].(string)
	for _, name := range []string{"甲", "乙", "丙"} {
		doJSON(t, r, http.MethodPost, "/api/collect/public/"+token, 0, gin.H{
			"values": gin.H{"f_name": name},
		})
	}

	// 降序导出：丙应排在甲之前
	w, body := doRaw(t, r, "/api/collect/records/export?format=json&collection_id="+itoa(collID)+"&sort=submitted&order=desc", 1)
	if w.Code != http.StatusOK {
		t.Fatalf("export: %d %s", w.Code, string(body))
	}
	text := string(body)
	iBing := strings.Index(text, "丙")
	iJia := strings.Index(text, "甲")
	if iBing < 0 || iJia < 0 {
		t.Fatalf("导出内容缺少记录：%s", text[:min(len(text), 200)])
	}
	if iBing > iJia {
		t.Fatalf("降序导出时丙应在甲之前（此接口曾写死升序），实际 丙@%d 甲@%d", iBing, iJia)
	}

	// 升序导出：甲应排在丙之前
	_, body2 := doRaw(t, r, "/api/collect/records/export?format=json&collection_id="+itoa(collID)+"&sort=submitted&order=asc", 1)
	text2 := string(body2)
	if strings.Index(text2, "甲") > strings.Index(text2, "丙") {
		t.Fatalf("升序导出时甲应在丙之前，实际 甲@%d 丙@%d", strings.Index(text2, "甲"), strings.Index(text2, "丙"))
	}
}

// TestListRecordsEndpointRespectsSort /records 列表接口必须跟随排序。
//
// 这个 bug 曾经真实存在：handleListRecords 里写死了 submitted_at DESC，
// 前端点升序、请求也带 order=asc，但列表纹丝不动。
func TestListRecordsEndpointRespectsSort(t *testing.T) {
	r, _ := newTestAPI(t)
	_, cp := doJSON(t, r, http.MethodPost, "/api/collect/collections", 1, gin.H{
		"title":      "列表排序",
		"fields":     []Field{{Key: "f_name", Label: "姓名", Type: FieldText}},
		"allow_edit": true, "require_review": false,
	})
	collID := uint(dataMap(t, cp)["id"].(float64))
	_, gp := doJSON(t, r, http.MethodGet, "/api/collect/collections/"+itoa(collID), 1, nil)
	token, _ := dataMap(t, gp)["token"].(string)
	for _, name := range []string{"甲", "乙", "丙"} {
		doJSON(t, r, http.MethodPost, "/api/collect/public/"+token, 0, gin.H{
			"values": gin.H{"f_name": name},
		})
	}

	base := "/api/collect/records?collection_id=" + itoa(collID)

	_, ascP := doJSON(t, r, http.MethodGet, base+"&sort=submitted&order=asc", 1, nil)
	asc := recordNames(dataMap(t, ascP))
	if len(asc) != 3 || asc[0] != "甲" {
		t.Fatalf("升序首条应为甲，实际 %v", asc)
	}

	_, descP := doJSON(t, r, http.MethodGet, base+"&sort=submitted&order=desc", 1, nil)
	desc := recordNames(dataMap(t, descP))
	if len(desc) != 3 || desc[0] != "丙" {
		t.Fatalf("降序首条应为丙，实际 %v", desc)
	}
}

// recordNames 从列表响应里取出字段值里的姓名，用于校验顺序。
func recordNames(d map[string]interface{}) []string {
	items, _ := d["items"].([]interface{})
	out := make([]string, 0, len(items))
	for _, it := range items {
		m, _ := it.(map[string]interface{})
		values, _ := m["values"].(map[string]interface{})
		if v, ok := values["f_name"].(string); ok {
			out = append(out, v)
		}
	}
	return out
}
