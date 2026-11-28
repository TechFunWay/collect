package collect

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// ---- 手机号 / 身份证号格式校验 ----

func TestIsValidPhone(t *testing.T) {
	valid := []string{"13800138000", "19912345678", "17300000000"}
	for _, s := range valid {
		if !isValidPhone(s) {
			t.Errorf("isValidPhone(%q) = false, want true", s)
		}
	}
	invalid := []string{"", "1380013800", "138001380001", "12800138000", "1380013800a", "23800138000"}
	for _, s := range invalid {
		if isValidPhone(s) {
			t.Errorf("isValidPhone(%q) = true, want false", s)
		}
	}
}

func TestIsValidIDCard(t *testing.T) {
	// 校验位由算法推导：11010519491231002X（X 位）与 110105194912310038（数字位）。
	valid := []string{"11010519491231002X", "11010519491231002x", "110105194912310038"}
	for _, s := range valid {
		if !isValidIDCard(s) {
			t.Errorf("isValidIDCard(%q) = false, want true", s)
		}
	}
	invalid := []string{
		"",                   // 空
		"11010519491231002",  // 17 位
		"110105194912310021", // 校验位错误（应为 X）
		"110105194913410021", // 13 月不存在（整体位数/形状同样不合法）
		"a10105194912310021", // 含非数字
		"11010520491231002X", // 出生年份在未来
		"1101051949123100X2", // 倒数第二位是 X
	}
	for _, s := range invalid {
		if isValidIDCard(s) {
			t.Errorf("isValidIDCard(%q) = true, want false", s)
		}
	}
}

// ---- 新字段类型走提交链路 ----

func newPhoneIDCardAPI(t *testing.T, dedup bool) (*gin.Engine, string) {
	t.Helper()
	r, _ := newTestAPI(t)
	fields := []Field{
		{Key: "f_name", Label: "姓名", Type: FieldText, Required: true},
		{Key: "f_phone", Label: "手机号", Type: FieldPhone, Required: true},
		{Key: "f_idcard", Label: "身份证号", Type: FieldIDCard},
	}
	payload := gin.H{"title": "成员信息", "fields": fields}
	if dedup {
		payload["dedup_field"] = "f_idcard"
		payload["dedup_strategy"] = DedupOverwrite
	}
	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/collections", 1, payload)
	if w.Code != http.StatusOK {
		t.Fatalf("create collection: %d %s", w.Code, w.Body.String())
	}
	return r, dataMap(t, parsed)["token"].(string)
}

func TestSubmitPhoneIDCardValidation(t *testing.T) {
	r, token := newPhoneIDCardAPI(t, false)

	cases := []struct {
		name    string
		phone   string
		idcard  string
		wantOK  bool
		wantMsg string
	}{
		{"正常", "13800138000", "11010519491231002x", true, ""},
		{"手机号太短", "1380013800", "11010519491231002X", false, "「手机号」需要是 11 位手机号"},
		{"身份证校验位错", "13800138000", "110105194912310021", false, "「身份证号」需要是有效的 18 位身份证号"},
		{"身份证小写x入库转大写", "13900139000", "11010519491231002x", true, ""},
	}
	for i, tc := range cases {
		w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/public/"+token, 0, gin.H{
			"values": gin.H{"f_name": fmt.Sprintf("队员%d", i), "f_phone": tc.phone, "f_idcard": tc.idcard},
		})
		if tc.wantOK && w.Code != http.StatusOK {
			t.Fatalf("%s: code=%d body=%s", tc.name, w.Code, w.Body.String())
		}
		if !tc.wantOK {
			if w.Code == http.StatusOK {
				t.Fatalf("%s: 应当被拒绝", tc.name)
			}
			if msg, _ := parsed["message"].(string); msg != tc.wantMsg {
				t.Errorf("%s: message = %q, want %q", tc.name, msg, tc.wantMsg)
			}
		}
	}

	// 小写 x 应已规范化为大写入库。
	w, parsed := doJSON(t, r, http.MethodGet, "/api/collect/collections/1/responses", 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list responses: %d", w.Code)
	}
	items := dataItems(t, parsed)
	last := items[len(items)-1].(map[string]interface{})
	values := last["values"].(map[string]interface{})
	if values["f_idcard"] != "11010519491231002X" {
		t.Errorf("idcard stored = %v, want 11010519491231002X", values["f_idcard"])
	}
}

// ---- 催交核对 ----

func TestRosterCheck(t *testing.T) {
	r, token := newPhoneIDCardAPI(t, true)

	submits := []map[string]string{
		{"f_name": "张三", "f_phone": "13800138000", "f_idcard": "11010519491231002X"},
		{"f_name": "李四", "f_phone": "13900139000", "f_idcard": "110105194912310038"},
		{"f_name": "王五", "f_phone": "13700137000", "f_idcard": "110105194912310046"},
	}
	for _, v := range submits {
		w, _ := doJSON(t, r, http.MethodPost, "/api/collect/public/"+token, 0, gin.H{"values": v})
		if w.Code != http.StatusOK {
			t.Fatalf("submit %v: %d %s", v, w.Code, w.Body.String())
		}
	}

	// 名单里混入：已交姓名、小写 x 身份证（应匹配大写记录）、带空格手机号、未交的人。
	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/collections/1/roster-check", 1, gin.H{
		"items": []string{"张三", "11010519491231002x", " 137 0013 7000 ", "赵六", "张三"},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("roster check: %d %s", w.Code, w.Body.String())
	}
	data := dataMap(t, parsed)
	if got := data["total"].(float64); int(got) != 4 {
		t.Errorf("total = %v, want 4（重复项应去重）", got)
	}
	if got := data["submitted"].(float64); int(got) != 3 {
		t.Errorf("submitted = %v, want 3", got)
	}
	missing := data["missing"].([]interface{})
	if len(missing) != 1 || missing[0] != "赵六" {
		t.Errorf("missing = %v, want [赵六]", missing)
	}
}

func TestRosterCheckEmptyAndOverlong(t *testing.T) {
	r, _ := newPhoneIDCardAPI(t, false)

	w, _ := doJSON(t, r, http.MethodPost, "/api/collect/collections/1/roster-check", 1, gin.H{"items": []string{" ", ""}})
	if w.Code != http.StatusBadRequest {
		t.Errorf("empty roster: code = %d, want 400", w.Code)
	}
	long := ""
	for i := 0; i < MaxRosterItemLen+1; i++ {
		long += "名"
	}
	w, _ = doJSON(t, r, http.MethodPost, "/api/collect/collections/1/roster-check", 1, gin.H{"items": []string{long}})
	if w.Code != http.StatusBadRequest {
		t.Errorf("overlong item: code = %d, want 400", w.Code)
	}
}

// ---- 回收统计 ----

func TestStats(t *testing.T) {
	r, _ := newTestAPI(t)
	fields := []Field{
		{Key: "f_name", Label: "姓名", Type: FieldText, Required: true},
		{Key: "f_dept", Label: "部门", Type: FieldSelect, Options: []string{"研发部", "生产部"}},
		{Key: "f_tags", Label: "标签", Type: FieldMultiselect, Options: []string{"新", "旧"}},
	}
	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/collections", 1, gin.H{"title": "统计测试", "fields": fields})
	if w.Code != http.StatusOK {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	token := dataMap(t, parsed)["token"].(string)

	rows := []map[string]interface{}{
		{"f_name": "甲", "f_dept": "研发部", "f_tags": []string{"新"}},
		{"f_name": "乙", "f_dept": "研发部", "f_tags": []string{"新", "旧"}},
		{"f_name": "丙", "f_dept": "生产部"},
	}
	for _, v := range rows {
		w, _ := doJSON(t, r, http.MethodPost, "/api/collect/public/"+token, 0, gin.H{"values": v})
		if w.Code != http.StatusOK {
			t.Fatalf("submit %v: %d %s", v, w.Code, w.Body.String())
		}
	}

	w, parsed = doJSON(t, r, http.MethodGet, "/api/collect/collections/1/stats", 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("stats: %d %s", w.Code, w.Body.String())
	}
	data := dataMap(t, parsed)
	if got := data["total"].(float64); got != 3 {
		t.Errorf("total = %v, want 3", got)
	}
	if got := data["today"].(float64); got != 3 {
		t.Errorf("today = %v, want 3", got)
	}
	daily := data["daily"].([]interface{})
	if len(daily) != 14 {
		t.Fatalf("daily len = %d, want 14", len(daily))
	}
	last := daily[len(daily)-1].(map[string]interface{})
	if got := last["count"].(float64); got != 3 {
		t.Errorf("today bucket = %v, want 3", got)
	}

	choices := data["choices"].([]interface{})
	if len(choices) != 2 {
		t.Fatalf("choices len = %d, want 2", len(choices))
	}
	dept := choices[0].(map[string]interface{})
	counts := dept["counts"].([]interface{})
	want := map[string]float64{"研发部": 2, "生产部": 1}
	for _, c := range counts {
		m := c.(map[string]interface{})
		if want[m["option"].(string)] != m["count"].(float64) {
			t.Errorf("dept %v count = %v, want %v", m["option"], m["count"], want[m["option"].(string)])
		}
	}
	if got := dept["empty"].(float64); got != 0 {
		t.Errorf("dept empty = %v, want 0", got)
	}
	tags := choices[1].(map[string]interface{})
	if got := tags["empty"].(float64); got != 1 {
		t.Errorf("tags empty = %v, want 1", got)
	}
}

// ---- 提交后提示语 ----

func TestAfterMessage(t *testing.T) {
	r, _ := newTestAPI(t)
	fields := []Field{{Key: "f_name", Label: "姓名", Type: FieldText, Required: true}}

	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/collections", 1, gin.H{
		"title":         "带提示的搜集",
		"fields":        fields,
		"after_message": "收到！请于明天 8:00 前到东门集合。",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	token := dataMap(t, parsed)["token"].(string)

	// 公开视图带出提示语。
	w, parsed = doJSON(t, r, http.MethodGet, "/api/collect/public/"+token, 0, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("public view: %d", w.Code)
	}
	if msg := dataMap(t, parsed)["after_message"]; msg != "收到！请于明天 8:00 前到东门集合。" {
		t.Errorf("public after_message = %v", msg)
	}

	// 已有提交（字段冻结）后仍可改提示语。
	w, _ = doJSON(t, r, http.MethodPost, "/api/collect/public/"+token, 0, gin.H{
		"values": gin.H{"f_name": "甲"},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("submit: %d %s", w.Code, w.Body.String())
	}
	w, _ = doJSON(t, r, http.MethodPut, "/api/collect/collections/1", 1, gin.H{
		"after_message": "改为：集合时间待通知。",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("update after_message locked: %d %s", w.Code, w.Body.String())
	}
	w, parsed = doJSON(t, r, http.MethodGet, "/api/collect/collections/1", 1, nil)
	if msg := dataMap(t, parsed)["after_message"]; msg != "改为：集合时间待通知。" {
		t.Errorf("after_message = %v", msg)
	}

	// 超长提示语拒绝。
	long := strings.Repeat("好", MaxAfterMessageLen+1)
	w, _ = doJSON(t, r, http.MethodPut, "/api/collect/collections/1", 1, gin.H{"after_message": long})
	if w.Code != http.StatusBadRequest {
		t.Errorf("overlong after_message: code = %d, want 400", w.Code)
	}
}

// ---- 回收列表搜索（q 参数）----

func TestListResponsesSearch(t *testing.T) {
	r, token := newPhoneIDCardAPI(t, false)

	names := []string{"张伟", "李娜", "王强"}
	for i, name := range names {
		w, _ := doJSON(t, r, http.MethodPost, "/api/collect/public/"+token, 0, gin.H{
			"values": gin.H{"f_name": name, "f_phone": fmt.Sprintf("1380013800%d", i)},
		})
		if w.Code != http.StatusOK {
			t.Fatalf("submit %s: %d %s", name, w.Code, w.Body.String())
		}
	}

	// 命中一人
	w, parsed := doJSON(t, r, http.MethodGet, "/api/collect/collections/1/responses?q=%E5%BC%A0%E4%BC%9F", 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("search: %d %s", w.Code, w.Body.String())
	}
	if got := dataMap(t, parsed)["total"].(float64); got != 1 {
		t.Errorf("q=张伟 total = %v, want 1", got)
	}

	// 手机号也能搜到（第二位队员 13800138001）
	w, parsed = doJSON(t, r, http.MethodGet, "/api/collect/collections/1/responses?q=13800138001", 1, nil)
	if got := dataMap(t, parsed)["total"].(float64); got != 1 {
		t.Errorf("q=1390013 total = %v, want 1", got)
	}

	// LIKE 通配符按字面处理：% 不当任意串
	w, parsed = doJSON(t, r, http.MethodGet, "/api/collect/collections/1/responses?q=%25", 1, nil)
	if got := dataMap(t, parsed)["total"].(float64); got != 0 {
		t.Errorf("q=%% total = %v, want 0", got)
	}

	// 无命中
	w, parsed = doJSON(t, r, http.MethodGet, "/api/collect/collections/1/responses?q=%E8%B5%B5%E5%85%AD", 1, nil)
	if got := dataMap(t, parsed)["total"].(float64); got != 0 {
		t.Errorf("q=赵六 total = %v, want 0", got)
	}
}
