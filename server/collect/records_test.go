package collect

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"smallgo/server/realtime"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func createRecordCollectionForTest(t *testing.T, r *gin.Engine, user int, title string) map[string]interface{} {
	t.Helper()
	return createCollectionForTest(t, r, user, func(p *collectionPayload) {
		p.Title = title
		p.Fields = []Field{
			{Key: "f_name", Label: "姓名", Type: FieldText, Required: true},
			{Key: "f_code", Label: "编号", Type: FieldText, Required: true},
		}
		p.DedupField = "f_code"
		p.DedupStrategy = DedupAllow
	})
}

func submitRecordForTest(t *testing.T, r *gin.Engine, token, name, code string) (uint, string) {
	t.Helper()
	w, parsed := submitValues(t, r, token, 0, map[string]interface{}{
		"f_name": name,
		"f_code": code,
	})
	if w.Code != http.StatusOK || parsed["code"].(float64) != 0 {
		t.Fatalf("submit record: %d %s", w.Code, w.Body.String())
	}
	data := parsed["data"].(map[string]interface{})
	return uint(data["response_id"].(float64)), data["edit_code"].(string)
}

func recordItemByID(t *testing.T, items []interface{}, id uint) map[string]interface{} {
	t.Helper()
	for _, raw := range items {
		item := raw.(map[string]interface{})
		if uint(item["id"].(float64)) == id {
			return item
		}
	}
	t.Fatalf("record %d not found in %v", id, items)
	return nil
}

func assertRecordStatusCounts(t *testing.T, parsed map[string]interface{}, pending, valid, invalid int) {
	t.Helper()
	counts, ok := dataMap(t, parsed)["status_counts"].(map[string]interface{})
	if !ok {
		t.Fatalf("status_counts missing: %v", parsed)
	}
	want := map[string]int{
		RecordStatusPending: pending,
		RecordStatusValid:   valid,
		RecordStatusInvalid: invalid,
	}
	for status, count := range want {
		if got := int(counts[status].(float64)); got != count {
			t.Errorf("status_counts[%s] = %d, want %d", status, got, count)
		}
	}
}

func TestRecordReviewNoteAndPublicEditLock(t *testing.T) {
	r, db := newTestAPI(t)
	coll := createRecordCollectionForTest(t, r, 1, "审核说明")
	token := coll["token"].(string)
	id, editCode := submitRecordForTest(t, r, token, "张三", "R-1")

	var resp Response
	if err := db.First(&resp, id).Error; err != nil {
		t.Fatalf("read response: %v", err)
	}
	if resp.Status != RecordStatusPending || resp.ReviewNote != "" {
		t.Fatalf("new response = %+v, want pending with empty note", resp)
	}

	w, _ := doJSON(t, r, http.MethodPatch, "/api/collect/records/status", 1, gin.H{
		"ids": []uint{id}, "status": RecordStatusInvalid,
	})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid without note code = %d, want 400", w.Code)
	}
	w, _ = doJSON(t, r, http.MethodPatch, "/api/collect/records/status", 1, gin.H{
		"ids": []uint{id}, "status": RecordStatusInvalid, "note": strings.Repeat("字", 1001),
	})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("overlong note code = %d, want 400", w.Code)
	}

	note := "请补充清晰的资产照片"
	w, parsed := doJSON(t, r, http.MethodPatch, "/api/collect/records/status", 1, gin.H{
		"ids": []uint{id}, "status": RecordStatusInvalid, "note": note,
	})
	if w.Code != http.StatusOK || dataMap(t, parsed)["updated"].(float64) != 1 {
		t.Fatalf("invalid with note: %d %s", w.Code, w.Body.String())
	}
	db.First(&resp, id)
	if resp.Status != RecordStatusInvalid || resp.ReviewNote != note {
		t.Fatalf("saved review = %+v, want invalid with note", resp)
	}

	w, parsed = doJSON(t, r, http.MethodGet, "/api/collect/public/"+token+"/mine?code="+editCode, 0, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("invalid mine: %d %s", w.Code, w.Body.String())
	}
	mine := dataMap(t, parsed)
	if mine["status"] != RecordStatusInvalid || mine["review_note"] != note {
		t.Fatalf("invalid mine payload = %v", mine)
	}

	w, _ = doJSON(t, r, http.MethodPatch, "/api/collect/records/status", 1, gin.H{
		"ids": []uint{id}, "status": RecordStatusValid, "note": "应被清空",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("valid status: %d %s", w.Code, w.Body.String())
	}
	db.First(&resp, id)
	if resp.Status != RecordStatusValid || resp.ReviewNote != "" {
		t.Fatalf("valid review = %+v, want empty note", resp)
	}

	// 有效记录仍可凭码查看（只读回显），只是不能再保存修改。
	w, parsed = doJSON(t, r, http.MethodGet, "/api/collect/public/"+token+"/mine?code="+editCode, 0, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("valid mine view = %d %v, want 200", w.Code, parsed)
	}
	if dataMap(t, parsed)["status"] != RecordStatusValid {
		t.Fatalf("valid mine status = %v", dataMap(t, parsed)["status"])
	}
	w, _ = doJSON(t, r, http.MethodPut, "/api/collect/public/"+token+"/mine?code="+editCode, 0, gin.H{
		"values": gin.H{"f_name": "张三改", "f_code": "R-1"},
	})
	if w.Code != http.StatusForbidden {
		t.Fatalf("valid update code = %d, want 403", w.Code)
	}

	w, _ = doJSON(t, r, http.MethodPatch, "/api/collect/records/status", 1, gin.H{
		"ids": []uint{id}, "status": RecordStatusInvalid, "note": "修改后重新提交",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("invalid again: %d %s", w.Code, w.Body.String())
	}
	w, parsed = doJSON(t, r, http.MethodPut, "/api/collect/public/"+token+"/mine?code="+editCode, 0, gin.H{
		"values": gin.H{"f_name": "张三改", "f_code": "R-1"},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("invalid update: %d %s", w.Code, w.Body.String())
	}
	db.First(&resp, id)
	if resp.ID != id || resp.Status != RecordStatusPending || resp.ReviewNote != "" {
		t.Fatalf("updated review = %+v, want same id pending with empty note", resp)
	}

	w, _ = doJSON(t, r, http.MethodPatch, "/api/collect/records/status", 1, gin.H{
		"ids": []uint{id}, "status": RecordStatusInvalid, "note": "再次驳回",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("invalid before pending: %d %s", w.Code, w.Body.String())
	}
	w, _ = doJSON(t, r, http.MethodPatch, "/api/collect/records/status", 1, gin.H{
		"ids": []uint{id}, "status": RecordStatusPending, "note": "应被清空",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("pending status: %d %s", w.Code, w.Body.String())
	}
	db.First(&resp, id)
	if resp.Status != RecordStatusPending || resp.ReviewNote != "" {
		t.Fatalf("pending review = %+v, want empty note", resp)
	}
}

func TestBatchInvalidSharesReviewNote(t *testing.T) {
	r, db := newTestAPI(t)
	coll := createRecordCollectionForTest(t, r, 1, "批量驳回")
	id1, _ := submitRecordForTest(t, r, coll["token"].(string), "甲", "B-1")
	id2, _ := submitRecordForTest(t, r, coll["token"].(string), "乙", "B-2")
	note := "请补充材料后重新提交"

	w, parsed := doJSON(t, r, http.MethodPatch, "/api/collect/records/status", 1, gin.H{
		"ids": []uint{id1, id2}, "status": RecordStatusInvalid, "note": note,
	})
	if w.Code != http.StatusOK || dataMap(t, parsed)["updated"].(float64) != 2 {
		t.Fatalf("batch invalid: %d %s", w.Code, w.Body.String())
	}
	for _, id := range []uint{id1, id2} {
		var resp Response
		db.First(&resp, id)
		if resp.Status != RecordStatusInvalid || resp.ReviewNote != note {
			t.Fatalf("record %d = %+v, want shared invalid note", id, resp)
		}
	}
}

func TestListRecordsFiltersAndUserIsolation(t *testing.T) {
	r, db := newTestAPI(t)
	collA := createRecordCollectionForTest(t, r, 1, "搜集 A")
	collB := createRecordCollectionForTest(t, r, 1, "搜集 B")
	collC := createRecordCollectionForTest(t, r, 2, "搜集 C")
	idA := uint(collA["id"].(float64))
	idB := uint(collB["id"].(float64))
	idC := uint(collC["id"].(float64))

	a1, _ := submitRecordForTest(t, r, collA["token"].(string), "Alpha", "A-1")
	a2, _ := submitRecordForTest(t, r, collA["token"].(string), "Beta", "A-2")
	b1, _ := submitRecordForTest(t, r, collB["token"].(string), "Gamma", "B-1")
	_, _ = submitRecordForTest(t, r, collC["token"].(string), "OtherUser", "C-1")

	db.Model(&Response{}).Where("id = ?", a2).Update("status", RecordStatusValid)
	db.Model(&Response{}).Where("id = ?", b1).Updates(map[string]interface{}{
		"status": RecordStatusInvalid, "review_note": "跨搜集审核说明",
	})

	w, parsed := doJSON(t, r, http.MethodGet, "/api/collect/records", 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list records: %d %s", w.Code, w.Body.String())
	}
	if got := int(dataMap(t, parsed)["total"].(float64)); got != 3 {
		t.Fatalf("user 1 total = %d, want 3", got)
	}
	assertRecordStatusCounts(t, parsed, 1, 1, 1)
	items := dataItems(t, parsed)
	itemA2 := recordItemByID(t, items, a2)
	if itemA2["collection_id"].(float64) != float64(idA) || itemA2["collection_title"] != "搜集 A" || itemA2["status"] != RecordStatusValid {
		t.Fatalf("record item metadata mismatch: %v", itemA2)
	}
	if fields, ok := itemA2["fields"].([]interface{}); !ok || len(fields) != 2 {
		t.Fatalf("record fields = %v, want two fields", itemA2["fields"])
	}
	if itemB1 := recordItemByID(t, items, b1); itemB1["review_note"] != "跨搜集审核说明" {
		t.Fatalf("record review note = %v", itemB1["review_note"])
	}

	w, parsed = doJSON(t, r, http.MethodGet, "/api/collect/records", 2, nil)
	if got := int(dataMap(t, parsed)["total"].(float64)); got != 1 {
		t.Fatalf("user 2 total = %d, want 1", got)
	}
	if item := dataItems(t, parsed)[0].(map[string]interface{}); item["collection_id"].(float64) != float64(idC) {
		t.Fatalf("user 2 leaked another collection: %v", item)
	}

	w, parsed = doJSON(t, r, http.MethodGet, fmt.Sprintf("/api/collect/records?collection_id=%d", idA), 1, nil)
	if got := int(dataMap(t, parsed)["total"].(float64)); got != 2 {
		t.Fatalf("collection filter total = %d, want 2", got)
	}
	assertRecordStatusCounts(t, parsed, 1, 1, 0)

	w, parsed = doJSON(t, r, http.MethodGet, fmt.Sprintf("/api/collect/records?collection_id=%d", idB), 1, nil)
	if got := int(dataMap(t, parsed)["total"].(float64)); got != 1 {
		t.Fatalf("collection B filter total = %d, want 1", got)
	}
	assertRecordStatusCounts(t, parsed, 0, 0, 1)

	w, parsed = doJSON(t, r, http.MethodGet, "/api/collect/records?status=valid", 1, nil)
	if got := int(dataMap(t, parsed)["total"].(float64)); got != 1 {
		t.Fatalf("status filter total = %d, want 1", got)
	}
	assertRecordStatusCounts(t, parsed, 1, 1, 1)
	if item := dataItems(t, parsed)[0].(map[string]interface{}); uint(item["id"].(float64)) != a2 {
		t.Fatalf("status filter returned wrong record: %v", item)
	}

	w, parsed = doJSON(t, r, http.MethodGet, "/api/collect/records?q=Alpha", 1, nil)
	if got := int(dataMap(t, parsed)["total"].(float64)); got != 1 {
		t.Fatalf("q=Alpha total = %d, want 1", got)
	}
	assertRecordStatusCounts(t, parsed, 1, 0, 0)
	if item := dataItems(t, parsed)[0].(map[string]interface{}); uint(item["id"].(float64)) != a1 {
		t.Fatalf("q filter returned wrong record: %v", item)
	}

	w, parsed = doJSON(t, r, http.MethodGet, "/api/collect/records?q=A-2", 1, nil)
	if got := int(dataMap(t, parsed)["total"].(float64)); got != 1 {
		t.Fatalf("q=A-2 total = %d, want 1", got)
	}

	w, parsed = doJSON(t, r, http.MethodGet, fmt.Sprintf("/api/collect/records?collection_id=%d", idC), 1, nil)
	if got := int(dataMap(t, parsed)["total"].(float64)); got != 0 {
		t.Fatalf("cross-user collection filter total = %d, want 0", got)
	}

	w, parsed = doJSON(t, r, http.MethodGet, fmt.Sprintf("/api/collect/collections/%d/responses?status=valid", idA), 1, nil)
	if got := int(dataMap(t, parsed)["total"].(float64)); got != 1 {
		t.Fatalf("collection responses status total = %d, want 1", got)
	}
	if item := dataItems(t, parsed)[0].(map[string]interface{}); item["status"] != RecordStatusValid {
		t.Fatalf("collection response status = %v", item["status"])
	}

	w, _ = doJSON(t, r, http.MethodGet, "/api/collect/records?status=bogus", 1, nil)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid status code = %d, want 400", w.Code)
	}
}

func TestBatchRecordStatusOwnershipRollback(t *testing.T) {
	r, db := newTestAPI(t)
	coll1 := createRecordCollectionForTest(t, r, 1, "用户一")
	coll2 := createRecordCollectionForTest(t, r, 2, "用户二")
	id1, _ := submitRecordForTest(t, r, coll1["token"].(string), "甲", "U1-1")
	id2, _ := submitRecordForTest(t, r, coll1["token"].(string), "乙", "U1-2")
	id3, _ := submitRecordForTest(t, r, coll2["token"].(string), "丙", "U2-1")

	w, _ := doJSON(t, r, http.MethodPatch, "/api/collect/records/status", 1, gin.H{
		"ids": []uint{id1, id3}, "status": RecordStatusValid,
	})
	if w.Code != http.StatusNotFound {
		t.Fatalf("mixed-owner batch code = %d, want 404", w.Code)
	}
	for _, id := range []uint{id1, id3} {
		var resp Response
		db.First(&resp, id)
		if resp.Status != RecordStatusPending {
			t.Fatalf("record %d changed after failed batch: %q", id, resp.Status)
		}
	}

	events, unsubscribe := realtime.Default.Subscribe(1)
	defer unsubscribe()
	w, parsed := doJSON(t, r, http.MethodPatch, "/api/collect/records/status", 1, gin.H{
		"ids": []uint{id1, id1, id2}, "status": RecordStatusValid,
	})
	if w.Code != http.StatusOK || dataMap(t, parsed)["updated"].(float64) != 2 {
		t.Fatalf("deduped batch: %d %s", w.Code, w.Body.String())
	}
	for _, id := range []uint{id1, id2} {
		var resp Response
		db.First(&resp, id)
		if resp.Status != RecordStatusValid {
			t.Fatalf("record %d status = %q, want valid", id, resp.Status)
		}
	}

	select {
	case event := <-events:
		if event.Type != "collect" {
			t.Fatalf("event type = %q, want collect", event.Type)
		}
		data := event.Data.(gin.H)
		if data["action"] != "record_status" || data["collection_id"].(uint) != uint(coll1["id"].(float64)) || data["status"] != RecordStatusValid {
			t.Fatalf("record_status event mismatch: %v", data)
		}
	case <-time.After(time.Second):
		t.Fatal("record_status realtime event not published")
	}
}

func TestExportRecordsFollowsStatusFilter(t *testing.T) {
	r, db := newTestAPI(t)
	coll := createRecordCollectionForTest(t, r, 1, "导出搜集")
	other := createRecordCollectionForTest(t, r, 2, "他人搜集")
	pendingID, _ := submitRecordForTest(t, r, coll["token"].(string), "待审记录", "E-1")
	validID, _ := submitRecordForTest(t, r, coll["token"].(string), "有效记录", "E-2")
	invalidID, _ := submitRecordForTest(t, r, coll["token"].(string), "无效记录", "E-3")
	submitRecordForTest(t, r, other["token"].(string), "他人记录", "E-4")
	db.Model(&Response{}).Where("id = ?", validID).Update("status", RecordStatusValid)
	reviewNote := "附件不清晰，请重新上传"
	db.Model(&Response{}).Where("id = ?", invalidID).Updates(map[string]interface{}{
		"status": RecordStatusInvalid, "review_note": reviewNote,
	})

	w, _ := doJSON(t, r, http.MethodGet, "/api/collect/records/export?format=json&status=valid", 1, nil)
	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("json export: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	var payload struct {
		Filters map[string]interface{}   `json:"filters"`
		Items   []map[string]interface{} `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode export: %v", err)
	}
	if payload.Filters["status"] != RecordStatusValid || len(payload.Items) != 1 {
		t.Fatalf("json export filters/items mismatch: %+v", payload)
	}
	item := payload.Items[0]
	if uint(item["id"].(float64)) != validID || item["status"] != RecordStatusValid || item["collection_title"] != "导出搜集" {
		t.Fatalf("json export item mismatch: %v", item)
	}
	if fields, ok := item["fields"].([]interface{}); !ok || len(fields) != 2 {
		t.Fatalf("json export fields = %v, want two fields", item["fields"])
	}
	if values, ok := item["values"].(map[string]interface{}); !ok || values["f_name"] != "有效记录" {
		t.Fatalf("json export values = %v", item["values"])
	}
	if _, ok := item["attachments"].([]interface{}); !ok {
		t.Fatalf("json export attachments = %v", item["attachments"])
	}

	w, _ = doJSON(t, r, http.MethodGet, "/api/collect/records/export?format=json&status=invalid", 1, nil)
	var invalidPayload struct {
		Items []map[string]interface{} `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &invalidPayload); err != nil {
		t.Fatalf("decode invalid export: %v", err)
	}
	if len(invalidPayload.Items) != 1 || invalidPayload.Items[0]["review_note"] != reviewNote {
		t.Fatalf("invalid export review note mismatch: %+v", invalidPayload.Items)
	}

	w, _ = doJSON(t, r, http.MethodGet, "/api/collect/records/export?format=csv&status=invalid", 1, nil)
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(body, "无效") || !strings.Contains(body, "无效记录") {
		t.Fatalf("csv status filter mismatch: %d %s", w.Code, body)
	}
	if !strings.Contains(body, "审核说明") || !strings.Contains(body, reviewNote) {
		t.Fatalf("csv review note missing: %s", body)
	}
	if strings.Contains(body, "有效记录") || strings.Contains(body, "待审记录") || strings.Contains(body, "他人记录") {
		t.Fatalf("csv leaked records outside filter: %s", body)
	}

	w, _ = doJSON(t, r, http.MethodGet, fmt.Sprintf("/api/collect/collections/%d/export?format=json&status=valid", uint(coll["id"].(float64))), 1, nil)
	var legacy struct {
		Responses []map[string]interface{} `json:"responses"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &legacy); err != nil {
		t.Fatalf("decode legacy export: %v", err)
	}
	if len(legacy.Responses) != 1 || legacy.Responses[0]["status"] != RecordStatusValid {
		t.Fatalf("legacy export status filter mismatch: %+v", legacy.Responses)
	}

	w, _ = doJSON(t, r, http.MethodGet, fmt.Sprintf("/api/collect/collections/%d/export?format=json&q=%s", uint(coll["id"].(float64)), url.QueryEscape("有效")), 1, nil)
	var searched struct {
		Responses []map[string]interface{} `json:"responses"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &searched); err != nil {
		t.Fatalf("decode searched export: %v", err)
	}
	if len(searched.Responses) != 1 || searched.Responses[0]["id"].(float64) != float64(validID) {
		t.Fatalf("single-collection JSON q filter mismatch: %+v", searched.Responses)
	}
	w, _ = doJSON(t, r, http.MethodGet, fmt.Sprintf("/api/collect/collections/%d/export?format=csv&q=%s", uint(coll["id"].(float64)), url.QueryEscape("有效")), 1, nil)
	body = w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(body, "有效记录") || strings.Contains(body, "待审记录") || strings.Contains(body, "无效记录") {
		t.Fatalf("single-collection CSV q filter mismatch: %d %s", w.Code, body)
	}

	_ = pendingID
}

func TestExportRecordsMultiCollectionCSVHeaders(t *testing.T) {
	r, _ := newTestAPI(t)
	collA := createRecordCollectionForTest(t, r, 1, "甲搜集")
	collB := createRecordCollectionForTest(t, r, 1, "乙搜集")
	submitRecordForTest(t, r, collA["token"].(string), "甲记录", "M-1")
	submitRecordForTest(t, r, collB["token"].(string), "乙记录", "M-2")

	w, _ := doJSON(t, r, http.MethodGet, "/api/collect/records/export?format=csv", 1, nil)
	body := w.Body.String()
	if w.Code != http.StatusOK {
		t.Fatalf("csv export: %d %s", w.Code, body)
	}
	if !strings.Contains(body, "甲搜集 · 姓名") || !strings.Contains(body, "乙搜集 · 姓名") {
		t.Fatalf("multi-collection headers missing: %s", body)
	}
}

func TestMigrateResponseStatus(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "record-status-test.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&Response{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	empty := Response{CollectionID: 1, Values: "{}"}
	valid := Response{CollectionID: 1, Values: "{}", Status: RecordStatusValid}
	if err := db.Create(&empty).Error; err != nil {
		t.Fatalf("seed empty: %v", err)
	}
	if err := db.Create(&valid).Error; err != nil {
		t.Fatalf("seed valid: %v", err)
	}
	if err := db.Model(&Response{}).Where("id = ?", empty.ID).Update("status", "").Error; err != nil {
		t.Fatalf("clear status: %v", err)
	}
	if err := migrateResponseStatus(db); err != nil {
		t.Fatalf("migrate status: %v", err)
	}
	var got Response
	db.First(&got, empty.ID)
	if got.Status != RecordStatusPending {
		t.Fatalf("backfilled status = %q, want pending", got.Status)
	}
	got = Response{}
	db.First(&got, valid.ID)
	if got.Status != RecordStatusValid {
		t.Fatalf("existing valid status changed to %q", got.Status)
	}
}
