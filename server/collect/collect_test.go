package collect

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"smallgo/server/config"
	"smallgo/server/database"
)

// newTestAPI 建一个只挂 collect 路由的测试服务：请求带 X-Test-User 头即可
// 模拟不同登录用户（框架的鉴权中间件在生产装配时已覆盖，这里只测业务逻辑）。
// 公开接口挂 /api/collect/public/ 下，模拟真实分组。
func newTestAPI(t *testing.T) (*gin.Engine, *gorm.DB) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "collect-test.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&Collection{}, &Response{}, &Attachment{}, &Unit{}, &Dataset{}, &DatasetItem{}, &ExportTask{}, &database.AuditLog{}, &database.SystemConfig{}, &database.User{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	config.C.UploadDir = t.TempDir()

	r := gin.New()
	api := r.Group("/api")
	api.Use(func(c *gin.Context) {
		uid := atoiDefault(c.GetHeader("X-Test-User"), 1)
		c.Set("userID", uint(uid))
		if uid == 1 {
			c.Set("role", "admin")
		} else {
			c.Set("role", "user")
		}
		c.Next()
	})
	setupRoutes(api, db)
	public := r.Group("/api") // 公开组：无 userID 中间件
	setupPublicRoutes(public, db)
	return r, db
}

func atoiDefault(s string, def int) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return def
		}
		n = n*10 + int(r-'0')
	}
	if s == "" {
		return def
	}
	return n
}

func doJSON(t *testing.T, r *gin.Engine, method, path string, user int, body interface{}) (*httptest.ResponseRecorder, map[string]interface{}) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(data)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	if user > 0 {
		req.Header.Set("X-Test-User", fmt.Sprintf("%d", user))
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var parsed map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &parsed)
	return w, parsed
}

// doRaw 发请求并返回原始字节，用于导出这类非 JSON 响应的校验。
func doRaw(t *testing.T, r *gin.Engine, path string, user int) (*httptest.ResponseRecorder, []byte) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if user > 0 {
		req.Header.Set("X-Test-User", fmt.Sprintf("%d", user))
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w, w.Body.Bytes()
}

func dataMap(t *testing.T, parsed map[string]interface{}) map[string]interface{} {
	t.Helper()
	data, ok := parsed["data"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected data object, got: %v", parsed)
	}
	return data
}

func dataItems(t *testing.T, parsed map[string]interface{}) []interface{} {
	t.Helper()
	data := dataMap(t, parsed)
	items, ok := data["items"].([]interface{})
	if !ok {
		t.Fatalf("expected items array, got: %v", data)
	}
	return items
}

// sampleFields 覆盖全部 7 种类型 + 判重字段的样例定义。
func sampleFields() []Field {
	return []Field{
		{Key: "f_name", Label: "姓名", Type: FieldText, Required: true},
		{Key: "f_idcard", Label: "身份证号", Type: FieldText, Required: true},
		{Key: "f_memo", Label: "备注", Type: FieldTextarea},
		{Key: "f_count", Label: "随行人数", Type: FieldNumber},
		{Key: "f_day", Label: "购入日期", Type: FieldDate},
		{Key: "f_dept", Label: "部门", Type: FieldSelect, Options: []string{"研发部", "生产部"}},
		{Key: "f_tags", Label: "标签", Type: FieldMultiselect, Options: []string{"新", "旧"}},
		{Key: "f_files", Label: "附件", Type: FieldFile, MaxFiles: 2},
	}
}

func createCollectionForTest(t *testing.T, r *gin.Engine, user int, mutate func(*collectionPayload)) map[string]interface{} {
	t.Helper()
	payload := collectionPayload{
		Title:         "资产信息搜集",
		Description:   "请如实填写",
		Fields:        sampleFields(),
		AllowEdit:     boolPtr(true),
		DedupField:    "f_idcard",
		DedupStrategy: DedupAllow,
	}
	if mutate != nil {
		mutate(&payload)
	}
	body := gin.H{
		"title": payload.Title, "description": payload.Description,
		"fields": payload.Fields, "allow_edit": payload.AllowEdit,
		"dedup_field": payload.DedupField, "dedup_strategy": payload.DedupStrategy,
	}
	if payload.RequireReview != nil {
		body["require_review"] = *payload.RequireReview
	}
	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/collections", user, body)
	if w.Code != http.StatusOK {
		t.Fatalf("create collection: %d %s", w.Code, w.Body.String())
	}
	return dataMap(t, parsed)
}

func boolPtr(b bool) *bool { return &b }

func strPtr(s string) *string { return &s }

// uploadForTest 模拟公开附件上传，返回 file_key。
func uploadForTest(t *testing.T, r *gin.Engine, token, filename, content string) string {
	t.Helper()
	key, _, code := uploadForTestFull(t, r, token, filename, content, "")
	if code != http.StatusOK {
		t.Fatalf("upload: %d %s", code, key)
	}
	return key
}

func uploadForTestFull(t *testing.T, r *gin.Engine, token, filename, content, code string) (string, map[string]interface{}, int) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", filename)
	fw.Write([]byte(content))
	mw.Close()

	path := "/api/collect/public/" + token + "/upload"
	if code != "" {
		path += "?code=" + code
	}
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var parsed map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &parsed)
	key := ""
	if data, ok := parsed["data"].(map[string]interface{}); ok {
		key, _ = data["key"].(string)
	}
	return key, parsed, w.Code
}

func submitValues(t *testing.T, r *gin.Engine, token string, user int, values map[string]interface{}) (*httptest.ResponseRecorder, map[string]interface{}) {
	t.Helper()
	return doJSON(t, r, http.MethodPost, "/api/collect/public/"+token, user, gin.H{"values": values})
}

// ---------------------------------------------------------------- 字段定义

func TestNormalizeFields(t *testing.T) {
	if _, err := NormalizeFields(nil); err == nil {
		t.Fatal("empty fields should fail")
	}
	fields, err := NormalizeFields(sampleFields())
	if err != nil {
		t.Fatalf("sample fields: %v", err)
	}
	if len(fields) != 8 {
		t.Fatalf("want 8 fields, got %d", len(fields))
	}
	for _, f := range fields {
		if f.Key == "" {
			t.Fatal("key should be generated")
		}
	}
	if fields[7].MaxFiles != 2 {
		t.Fatalf("max_files=2 wanted, got %d", fields[7].MaxFiles)
	}

	// 未知类型拒绝
	bad := []Field{{Label: "x", Type: "weird"}}
	if _, err := NormalizeFields(bad); err == nil {
		t.Fatal("unknown type should fail")
	}
	// select 无选项拒绝
	bad = []Field{{Label: "x", Type: FieldSelect}}
	if _, err := NormalizeFields(bad); err == nil {
		t.Fatal("select without options should fail")
	}
	// 选项去重
	ok, _ := NormalizeFields([]Field{{Label: "x", Type: FieldSelect, Options: []string{"a", "a", " b "}}})
	if len(ok[0].Options) != 2 {
		t.Fatalf("options dedupe: %v", ok[0].Options)
	}
	// max_files 夹取
	ok, _ = NormalizeFields([]Field{{Label: "x", Type: FieldFile, MaxFiles: 99}})
	if ok[0].MaxFiles != 3 {
		t.Fatalf("max_files clamp: %d", ok[0].MaxFiles)
	}
	// key 去重
	ok, _ = NormalizeFields([]Field{
		{Key: "same", Label: "a", Type: FieldText},
		{Key: "same", Label: "b", Type: FieldText},
	})
	if ok[0].Key == ok[1].Key {
		t.Fatal("duplicate keys should be regenerated")
	}
}

// ---------------------------------------------------------------- 值校验

func TestNormalizeValues(t *testing.T) {
	fields, _ := NormalizeFields(sampleFields())

	values, err := normalizeValues(fields, map[string]interface{}{
		"f_name":   " 张三 ",
		"f_idcard": "110101199001011234",
		"f_count":  2.0,
		"f_day":    "2026-09-20",
		"f_dept":   "研发部",
		"f_tags":   []interface{}{"新", "旧", "新"},
		"f_files":  []interface{}{map[string]interface{}{"key": "x.png", "name": "a.png", "size": 1.0}},
	})
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if values["f_name"] != "张三" {
		t.Fatalf("trim: %v", values["f_name"])
	}
	if _, ok := values["f_count"].(json.Number); !ok {
		t.Fatalf("number should be json.Number: %T", values["f_count"])
	}
	tags := values["f_tags"].([]string)
	if len(tags) != 2 {
		t.Fatalf("multiselect dedupe: %v", tags)
	}

	// 必填缺失
	if _, err := normalizeValues(fields, map[string]interface{}{}); err == nil {
		t.Fatal("required missing should fail")
	}
	// 必填空白
	if _, err := normalizeValues(fields, map[string]interface{}{"f_name": "  "}); err == nil {
		t.Fatal("required blank should fail")
	}
	// 数字非法
	if _, err := normalizeValues(fields, map[string]interface{}{
		"f_name": "a", "f_idcard": "b", "f_count": "abc"}); err == nil {
		t.Fatal("bad number should fail")
	}
	// 数字字符串可以
	values, err = normalizeValues(fields, map[string]interface{}{
		"f_name": "a", "f_idcard": "b", "f_count": "42"})
	if err != nil || values["f_count"] != json.Number("42") {
		t.Fatalf("numeric string: %v %v", values["f_count"], err)
	}
	// 日期格式
	if _, err := normalizeValues(fields, map[string]interface{}{
		"f_name": "a", "f_idcard": "b", "f_day": "2026/09/20"}); err == nil {
		t.Fatal("bad date should fail")
	}
	// 选项越界
	if _, err := normalizeValues(fields, map[string]interface{}{
		"f_name": "a", "f_idcard": "b", "f_dept": "市场部"}); err == nil {
		t.Fatal("invalid option should fail")
	}
	// 未知 key 被剔除
	values, _ = normalizeValues(fields, map[string]interface{}{
		"f_name": "a", "f_idcard": "b", "hacker": "<script>"})
	if _, exists := values["hacker"]; exists {
		t.Fatal("unknown key should be dropped")
	}
}

// ---------------------------------------------------------------- 判重策略

func TestDedupAllow(t *testing.T) {
	r, db := newTestAPI(t)
	coll := createCollectionForTest(t, r, 1, func(p *collectionPayload) { p.DedupStrategy = DedupAllow })

	base := map[string]interface{}{"f_name": "张三", "f_idcard": "ID-1"}
	if _, parsed := submitValues(t, r, coll["token"].(string), 0, base); true {
		if parsed["code"].(float64) != 0 {
			t.Fatalf("first submit: %v", parsed)
		}
	}
	if _, parsed := submitValues(t, r, coll["token"].(string), 0, base); parsed["code"].(float64) != 0 {
		t.Fatalf("allow strategy should accept duplicates: %v", parsed)
	}
	var n int64
	db.Model(&Response{}).Where("collection_id = ?", coll["id"].(float64)).Count(&n)
	if n != 2 {
		t.Fatalf("want 2 rows, got %d", n)
	}
}

func TestDedupReject(t *testing.T) {
	r, _ := newTestAPI(t)
	coll := createCollectionForTest(t, r, 1, func(p *collectionPayload) { p.DedupStrategy = DedupReject })

	base := map[string]interface{}{"f_name": "张三", "f_idcard": " ID-1 "}
	if _, parsed := submitValues(t, r, coll["token"].(string), 0, base); parsed["code"].(float64) != 0 {
		t.Fatalf("first submit: %v", parsed)
	}
	// 值前后空格不同仍视为同值
	w, parsed := submitValues(t, r, coll["token"].(string), 0, map[string]interface{}{"f_name": "张三", "f_idcard": "ID-1"})
	if w.Code != http.StatusConflict {
		t.Fatalf("duplicate should 409, got %d %s", w.Code, w.Body.String())
	}
	if msg, _ := parsed["message"].(string); !strings.Contains(msg, "身份证号") {
		t.Fatalf("message should mention field label: %v", parsed)
	}
}

func TestDedupOverwriteRejectsValidRecord(t *testing.T) {
	r, db := newTestAPI(t)
	coll := createCollectionForTest(t, r, 1, func(p *collectionPayload) { p.DedupStrategy = DedupOverwrite })
	token := coll["token"].(string)

	_, parsed := submitValues(t, r, token, 0, map[string]interface{}{"f_name": "张三", "f_idcard": "ID-VALID"})
	if parsed["code"].(float64) != 0 {
		t.Fatalf("first submit: %v", parsed)
	}
	id := uint(parsed["data"].(map[string]interface{})["response_id"].(float64))
	if err := db.Model(&Response{}).Where("id = ?", id).Update("status", RecordStatusValid).Error; err != nil {
		t.Fatal(err)
	}

	w, parsed := submitValues(t, r, token, 0, map[string]interface{}{"f_name": "李四", "f_idcard": "ID-VALID"})
	if w.Code != http.StatusForbidden || !strings.Contains(parsed["message"].(string), "审核通过") {
		t.Fatalf("overwrite valid record = %d %v", w.Code, parsed)
	}
	var resp Response
	if err := db.First(&resp, id).Error; err != nil {
		t.Fatal(err)
	}
	if resp.Status != RecordStatusValid || !strings.Contains(resp.Values, "张三") || strings.Contains(resp.Values, "李四") {
		t.Fatalf("valid record was modified: %+v", resp)
	}
}

func TestDedupOverwrite(t *testing.T) {
	r, db := newTestAPI(t)
	coll := createCollectionForTest(t, r, 1, func(p *collectionPayload) { p.DedupStrategy = DedupOverwrite })
	token := coll["token"].(string)
	collID := uint(coll["id"].(float64))

	key1 := uploadForTest(t, r, token, "old.png", "old-content")
	w1, parsed := submitValues(t, r, token, 0, map[string]interface{}{
		"f_name": "张三", "f_idcard": "ID-1",
		"f_files": []interface{}{map[string]interface{}{"key": key1, "name": "old.png", "size": 11.0}},
	})
	if parsed["code"].(float64) != 0 {
		t.Fatalf("first submit: %v", parsed)
	}
	firstID := parsed["data"].(map[string]interface{})["response_id"].(float64)
	firstCode := parsed["data"].(map[string]interface{})["edit_code"].(string)

	key2 := uploadForTest(t, r, token, "new.png", "new-content")
	_, parsed = submitValues(t, r, token, 0, map[string]interface{}{
		"f_name": "张三", "f_idcard": "ID-1",
		"f_files": []interface{}{map[string]interface{}{"key": key2, "name": "new.png", "size": 11.0}},
	})
	if parsed["code"].(float64) != 0 {
		t.Fatalf("overwrite submit: %v", parsed)
	}
	data := parsed["data"].(map[string]interface{})
	if data["response_id"].(float64) != firstID {
		t.Fatal("overwrite should reuse the row")
	}
	if data["edit_code"].(string) != firstCode {
		t.Fatal("overwrite should keep edit_code")
	}

	// 行数不变
	var n int64
	db.Model(&Response{}).Where("collection_id = ?", collID).Count(&n)
	if n != 1 {
		t.Fatalf("want 1 row after overwrite, got %d", n)
	}
	// 附件已替换
	var atts []Attachment
	db.Where("collection_id = ?", collID).Find(&atts)
	if len(atts) != 1 || atts[0].OriginalName != "new.png" {
		t.Fatalf("old attachment should be replaced: %+v", atts)
	}
	// 旧文件已删除
	if _, err := os.Stat(filepath.Join(config.C.UploadDir, "collect", fmt.Sprint(collID), fmt.Sprint(uint(firstID)), key1)); !os.IsNotExist(err) {
		t.Fatal("old file should be removed")
	}
	// 新文件落位
	if _, err := os.Stat(filepath.Join(config.C.UploadDir, "collect", fmt.Sprint(collID), fmt.Sprint(uint(firstID)), key2)); err != nil {
		t.Fatalf("new file should exist: %v", err)
	}
	_ = w1
}

// ---------------------------------------------------------------- 修改码

func TestEditCodeFlow(t *testing.T) {
	r, db := newTestAPI(t)
	coll := createCollectionForTest(t, r, 1, nil)
	token := coll["token"].(string)

	_, parsed := submitValues(t, r, token, 0, map[string]interface{}{"f_name": "张三", "f_idcard": "ID-1"})
	code, _ := parsed["data"].(map[string]interface{})["edit_code"].(string)
	if len(code) != 8 {
		t.Fatalf("edit code should be 8 chars: %q", code)
	}

	// 大小写不敏感取回
	w, _ := doJSON(t, r, http.MethodGet, "/api/collect/public/"+token+"/mine?code="+strings.ToLower(code), 0, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("mine with lower code: %d %s", w.Code, w.Body.String())
	}
	// 错码 404
	w, _ = doJSON(t, r, http.MethodGet, "/api/collect/public/"+token+"/mine?code=XXXXXXXX", 0, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("wrong code should 404: %d", w.Code)
	}

	// 修改提交（跳过判重：改成与已有相同的判重值也允许）
	w, parsed = doJSON(t, r, http.MethodPut, "/api/collect/public/"+token+"/mine?code="+code, 0,
		gin.H{"values": gin.H{"f_name": "李四", "f_idcard": "ID-9"}})
	if w.Code != http.StatusOK {
		t.Fatalf("update mine: %d %s", w.Code, w.Body.String())
	}
	var resp Response
	db.First(&resp)
	if resp.DedupValue != "ID-9" {
		t.Fatalf("dedup value should update: %q", resp.DedupValue)
	}

	// 关闭「允许修改」后 403
	db.Model(&Collection{}).Where("id = ?", coll["id"]).Update("allow_edit", false)
	w, _ = doJSON(t, r, http.MethodPut, "/api/collect/public/"+token+"/mine?code="+code, 0,
		gin.H{"values": gin.H{"f_name": "王五", "f_idcard": "ID-9"}})
	if w.Code != http.StatusForbidden {
		t.Fatalf("disallowed edit should 403: %d", w.Code)
	}
}

// ---------------------------------------------------------------- 状态控制

func TestStatusGuards(t *testing.T) {
	r, db := newTestAPI(t)
	coll := createCollectionForTest(t, r, 1, nil)
	token := coll["token"].(string)

	// 关闭后提交 403
	db.Model(&Collection{}).Where("id = ?", coll["id"]).Update("status", StatusClosed)
	w, _ := submitValues(t, r, token, 0, map[string]interface{}{"f_name": "a", "f_idcard": "b"})
	if w.Code != http.StatusForbidden {
		t.Fatalf("closed should 403: %d", w.Code)
	}
	// 重新开放 + 已过截止 → 403
	db.Model(&Collection{}).Where("id = ?", coll["id"]).Updates(map[string]interface{}{
		"status": StatusOpen, "deadline": time.Now().Add(-time.Hour)})
	w, _ = submitValues(t, r, token, 0, map[string]interface{}{"f_name": "a", "f_idcard": "b"})
	if w.Code != http.StatusForbidden {
		t.Fatalf("expired should 403: %d", w.Code)
	}
	// 无效 token 404
	w, _ = doJSON(t, r, http.MethodGet, "/api/collect/public/not-exist-token", 0, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("bad token should 404: %d", w.Code)
	}
}

// ---------------------------------------------------------------- 字段冻结

func TestUpdateFreeze(t *testing.T) {
	r, _ := newTestAPI(t)
	coll := createCollectionForTest(t, r, 1, nil)
	id := fmt.Sprint(int(coll["id"].(float64)))

	// 无提交时可改字段
	w, _ := doJSON(t, r, http.MethodPut, "/api/collect/collections/"+id, 1,
		gin.H{"fields": []Field{{Label: "唯一字段", Type: FieldText}}})
	if w.Code != http.StatusOK {
		t.Fatalf("edit fields before responses: %d %s", w.Code, w.Body.String())
	}
	// 有提交后改字段 409
	token := coll["token"].(string)
	submitValues(t, r, token, 0, map[string]interface{}{"唯一字段": "v"})
	w, _ = doJSON(t, r, http.MethodPut, "/api/collect/collections/"+id, 1,
		gin.H{"fields": []Field{{Label: "另一个", Type: FieldText}}})
	if w.Code != http.StatusConflict {
		t.Fatalf("frozen fields should 409: %d", w.Code)
	}
	// 有提交后仍可改标题
	w, _ = doJSON(t, r, http.MethodPut, "/api/collect/collections/"+id, 1, gin.H{"title": "新标题"})
	if w.Code != http.StatusOK {
		t.Fatalf("title update after lock: %d %s", w.Code, w.Body.String())
	}
}

// ---------------------------------------------------------------- 附件与导出

func TestUploadAndExport(t *testing.T) {
	r, db := newTestAPI(t)
	coll := createCollectionForTest(t, r, 1, nil)
	token := coll["token"].(string)
	collID := uint(coll["id"].(float64))

	// 非法扩展名拒绝
	_, _, code := uploadForTestFull(t, r, token, "evil.exe", "MZ", "")
	if code != http.StatusBadRequest {
		t.Fatalf("exe should be rejected: %d", code)
	}

	key := uploadForTest(t, r, token, "资产照片.png", "png-bytes")
	if key == "" {
		t.Fatal("upload should return key")
	}

	_, parsed := submitValues(t, r, token, 0, map[string]interface{}{
		"f_name": "张三", "f_idcard": "ID-1",
		"f_files": []interface{}{map[string]interface{}{"key": key, "name": "资产照片.png", "size": 9.0}},
	})
	if parsed["code"].(float64) != 0 {
		t.Fatalf("submit with file: %v", parsed)
	}
	respID := uint(parsed["data"].(map[string]interface{})["response_id"].(float64))

	// 引用不存在的临时文件 → 提交失败且不落记录
	_, parsed = submitValues(t, r, token, 0, map[string]interface{}{
		"f_name": "李四", "f_idcard": "ID-2",
		"f_files": []interface{}{map[string]interface{}{"key": "missing.png", "name": "x", "size": 1.0}},
	})
	if parsed["code"].(float64) == 0 {
		t.Fatal("missing tmp file should fail")
	}
	var n int64
	db.Model(&Response{}).Where("collection_id = ?", collID).Count(&n)
	if n != 1 {
		t.Fatalf("failed submit should not persist, got %d rows", n)
	}

	// 组织者列表可见附件
	w, parsed := doJSON(t, r, http.MethodGet, "/api/collect/collections/"+fmt.Sprint(collID)+"/responses", 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list responses: %d", w.Code)
	}
	items := dataItems(t, parsed)
	if len(items) != 1 {
		t.Fatalf("want 1 response, got %d", len(items))
	}

	// CSV 导出
	w, _ = doJSON(t, r, http.MethodGet, "/api/collect/collections/"+fmt.Sprint(collID)+"/export?format=csv", 1, nil)
	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("csv export: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	body := w.Body.String()
	if !strings.HasPrefix(body, "姓名") && !strings.Contains(body, "姓名") {
		t.Fatalf("csv should contain field label: %q", body[:min(200, len(body))])
	}
	if !strings.Contains(body, "资产照片.png") {
		t.Fatal("csv should contain attachment name")
	}

	// JSON 导出
	w, _ = doJSON(t, r, http.MethodGet, "/api/collect/collections/"+fmt.Sprint(collID)+"/export?format=json", 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("json export: %d", w.Code)
	}

	// 附件 zip
	w, _ = doJSON(t, r, http.MethodGet, "/api/collect/collections/"+fmt.Sprint(collID)+"/attachments.zip", 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("zip export: %d", w.Code)
	}
	zr, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil || len(zr.File) != 1 {
		t.Fatalf("zip should contain 1 file: %v %d", err, len(zr.File))
	}
	f, _ := zr.File[0].Open()
	content, _ := io.ReadAll(f)
	f.Close()
	if string(content) != "png-bytes" {
		t.Fatalf("zip content mismatch: %q", content)
	}

	// 单附件下载（归属校验）
	var att Attachment
	db.Where("response_id = ?", respID).First(&att)
	w, _ = doJSON(t, r, http.MethodGet, "/api/collect/attachments/"+fmt.Sprint(att.ID)+"/download", 1, nil)
	if w.Code != http.StatusOK || w.Body.String() != "png-bytes" {
		t.Fatalf("attachment download: %d", w.Code)
	}
	// 其他用户 404
	w, _ = doJSON(t, r, http.MethodGet, "/api/collect/attachments/"+fmt.Sprint(att.ID)+"/download", 2, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("cross-user download should 404: %d", w.Code)
	}
}

func TestCSVInjectionGuard(t *testing.T) {
	r, _ := newTestAPI(t)
	coll := createCollectionForTest(t, r, 1, func(p *collectionPayload) { p.DedupField = ""; p.DedupStrategy = DedupAllow })
	token := coll["token"].(string)
	collID := fmt.Sprint(int(coll["id"].(float64)))

	submitValues(t, r, token, 0, map[string]interface{}{"f_name": "=cmd|' /C calc'!A0", "f_idcard": "+1+1"})
	w, _ := doJSON(t, r, http.MethodGet, "/api/collect/collections/"+collID+"/export?format=csv", 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("csv export: %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "'=cmd") || !strings.Contains(w.Body.String(), "'+1+1") {
		t.Fatal("csv cells starting with = + should be prefixed")
	}
}

// ---------------------------------------------------------------- 越权与用户清理

func TestOwnership(t *testing.T) {
	r, db := newTestAPI(t)
	coll := createCollectionForTest(t, r, 1, nil)
	id := fmt.Sprint(int(coll["id"].(float64)))

	w, _ := doJSON(t, r, http.MethodGet, "/api/collect/collections/"+id, 2, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("cross-user read should 404: %d", w.Code)
	}
	w, _ = doJSON(t, r, http.MethodDelete, "/api/collect/collections/"+id, 2, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("cross-user delete should 404: %d", w.Code)
	}

	// 删除搜集进入回收站：普通查询不可见，但数据库行仍保留。
	w, _ = doJSON(t, r, http.MethodDelete, "/api/collect/collections/"+id, 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", w.Code, w.Body.String())
	}
	var n int64
	db.Model(&Collection{}).Count(&n)
	if n != 0 {
		t.Fatal("soft-deleted collection should be hidden from normal queries")
	}
	db.Unscoped().Model(&Collection{}).Count(&n)
	if n != 1 {
		t.Fatal("soft-deleted collection row should remain for recycle bin")
	}
}

func TestPublicSubmitterFieldsHidden(t *testing.T) {
	r, _ := newTestAPI(t)
	coll := createCollectionForTest(t, r, 1, nil)
	token := coll["token"].(string)

	w, parsed := doJSON(t, r, http.MethodGet, "/api/collect/public/"+token, 0, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("public view: %d", w.Code)
	}
	raw, _ := json.Marshal(parsed)
	if strings.Contains(string(raw), "dedup") || strings.Contains(string(raw), "user_id") {
		t.Fatal("public view must not leak organizer settings")
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
