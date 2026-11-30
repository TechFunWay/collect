package collect

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestNormalizeDefaultValue 默认值校验：合法值规范化、非法值报错、附件不支持。
func TestNormalizeDefaultValue(t *testing.T) {
	base := []Field{
		{Key: "f_text", Label: "姓名", Type: FieldText, DefaultValue: "  张三  "},
		{Key: "f_num", Label: "人数", Type: FieldNumber, DefaultValue: "3"},
		{Key: "f_day", Label: "日期", Type: FieldDate, DefaultValue: "2026-12-01"},
		{Key: "f_sel", Label: "部门", Type: FieldSelect, Options: []string{"研发部", "生产部"}, DefaultValue: "生产部"},
		{Key: "f_multi", Label: "标签", Type: FieldMultiselect, Options: []string{"新", "旧", "待定"}, DefaultValue: "新， 待定,新"},
		{Key: "f_file", Label: "附件", Type: FieldFile, MaxFiles: 1},
	}
	out, err := NormalizeFields(base)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	byKey := map[string]Field{}
	for _, f := range out {
		byKey[f.Key] = f
	}
	if got := byKey["f_text"].DefaultValue; got != "张三" {
		t.Fatalf("text default = %q, want 张三", got)
	}
	if got := byKey["f_num"].DefaultValue; got != "3" {
		t.Fatalf("number default = %q", got)
	}
	if got := byKey["f_day"].DefaultValue; got != "2026-12-01" {
		t.Fatalf("date default = %q", got)
	}
	if got := byKey["f_sel"].DefaultValue; got != "生产部" {
		t.Fatalf("select default = %q", got)
	}
	// 多选：中英文逗号都认、去重、按选项顺序保留首次出现
	if got := byKey["f_multi"].DefaultValue; got != "新,待定" {
		t.Fatalf("multiselect default = %q, want 新,待定", got)
	}
	if got := byKey["f_file"].DefaultValue; got != "" {
		t.Fatalf("file default = %q, want empty", got)
	}
}

// TestNormalizeDefaultValueRejects 非法默认值要报错并带上字段定位。
func TestNormalizeDefaultValueRejects(t *testing.T) {
	cases := []struct {
		name string
		f    Field
		want string
	}{
		{"附件不支持", Field{Key: "f1", Label: "附件", Type: FieldFile, DefaultValue: "x"}, "附件字段不支持默认值"},
		{"单选不在选项里", Field{Key: "f2", Label: "部门", Type: FieldSelect, Options: []string{"甲"}, DefaultValue: "乙"}, "不在选项里"},
		{"多选含非法选项", Field{Key: "f3", Label: "标签", Type: FieldMultiselect, Options: []string{"甲"}, DefaultValue: "甲,乙"}, "不在选项里"},
		{"日期格式错", Field{Key: "f4", Label: "日期", Type: FieldDate, DefaultValue: "2026/12/01"}, "YYYY-MM-DD"},
		{"数字非法", Field{Key: "f5", Label: "人数", Type: FieldNumber, DefaultValue: "abc"}, "需要是数字"},
		{"手机号非法", Field{Key: "f6", Label: "手机号", Type: FieldPhone, DefaultValue: "123"}, "11 位手机号"},
		{"默认值过长", Field{Key: "f7", Label: "备注", Type: FieldText, DefaultValue: strings.Repeat("啊", 201)}, "默认值过长"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NormalizeFields([]Field{tc.f})
			if err == nil {
				t.Fatalf("want error containing %q, got nil", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want containing %q", err.Error(), tc.want)
			}
		})
	}
}

// TestDefaultValueSurvivesCollectionRoundTrip 默认值随字段定义存进搜集并能读回。
func TestDefaultValueSurvivesCollectionRoundTrip(t *testing.T) {
	r, _ := newTestAPI(t)
	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/collections", 1, gin.H{
		"title": "带默认值",
		"fields": []Field{
			{Key: "f_name", Label: "姓名", Type: FieldText, Required: true, DefaultValue: "默认小明"},
			{Key: "f_dept", Label: "部门", Type: FieldSelect, Options: []string{"研发部", "生产部"}, DefaultValue: "研发部"},
		},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create = %d %s", w.Code, w.Body.String())
	}
	created := dataMap(t, parsed)
	id := uint(created["id"].(float64))

	_, got := doJSON(t, r, http.MethodGet, "/api/collect/collections/"+itoa(id), 1, nil)
	fields, _ := dataMap(t, got)["fields"].([]interface{})
	if len(fields) != 2 {
		t.Fatalf("fields = %d", len(fields))
	}
	first := fields[0].(map[string]interface{})
	if first["default_value"] != "默认小明" {
		t.Fatalf("text default lost: %v", first["default_value"])
	}
	second := fields[1].(map[string]interface{})
	if second["default_value"] != "研发部" {
		t.Fatalf("select default lost: %v", second["default_value"])
	}
}
