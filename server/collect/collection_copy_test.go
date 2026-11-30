package collect

import (
	"net/http"
	"testing"
)

// TestCopyCollection 复制搜集：结构设置照抄，但不带提交明细。
func TestCopyCollection(t *testing.T) {
	r, db := newTestAPI(t)

	src := createRecordCollectionNoReviewForTest(t, r, 1, "原始表单")
	srcID := uint(src["id"].(float64))

	// 源表单上挂一条提交（复制后不该被带过去）
	if _, _ = submitRecordForTest(t, r, src["token"].(string), "张三", "C-1"); false {
		t.Fatal("unreachable")
	}

	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/collections/"+itoa(srcID)+"/copy", 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("copy = %d %s", w.Code, w.Body.String())
	}
	copyColl := dataMap(t, parsed)

	if copyColl["id"].(float64) == float64(srcID) {
		t.Fatal("copy reused the source id")
	}
	if got := copyColl["title"].(string); got != "原始表单（副本）" {
		t.Fatalf("copy title = %q", got)
	}
	if got := copyColl["token"].(string); got == src["token"].(string) {
		t.Fatal("copy reused the source token")
	}
	if copyColl["response_count"].(float64) != 0 {
		t.Fatalf("copy response_count = %v, want 0", copyColl["response_count"])
	}
	if copyColl["require_review"].(bool) {
		t.Fatal("copy lost require_review=false")
	}
	if copyColl["status"].(string) != StatusOpen {
		t.Fatalf("copy status = %v, want open", copyColl["status"])
	}

	// 字段与判重设置照抄
	fields, _ := copyColl["fields"].([]interface{})
	if len(fields) != 2 {
		t.Fatalf("copy fields = %d, want 2", len(fields))
	}
	if copyColl["dedup_field"].(string) != "f_code" {
		t.Fatalf("copy dedup_field = %v", copyColl["dedup_field"])
	}

	// 提交明细没有被复制
	copyID := uint(copyColl["id"].(float64))
	var n int64
	db.Model(&Response{}).Where("collection_id = ?", copyID).Count(&n)
	if n != 0 {
		t.Fatalf("copy has %d responses, want 0", n)
	}
	var srcN int64
	db.Model(&Response{}).Where("collection_id = ?", srcID).Count(&srcN)
	if srcN != 1 {
		t.Fatalf("source responses = %d, want 1 (untouched)", srcN)
	}
}

func itoa(v uint) string {
	if v == 0 {
		return "0"
	}
	var b []byte
	for v > 0 {
		b = append([]byte{byte('0' + v%10)}, b...)
		v /= 10
	}
	return string(b)
}
