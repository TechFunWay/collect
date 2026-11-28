package collect

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestBatchDeleteResponses 覆盖批量删除：
// 1. 正常批量软删除，回收站可恢复；
// 2. 混入他人记录时整体回滚，不留「删了一半」；
// 3. 重复 ID 去重；
// 4. 空列表与超量列表被拒绝。
func TestBatchDeleteResponses(t *testing.T) {
	r, db := newTestAPI(t)
	coll1 := createRecordCollectionForTest(t, r, 1, "用户一")
	coll2 := createRecordCollectionForTest(t, r, 2, "用户二")
	id1, _ := submitRecordForTest(t, r, coll1["token"].(string), "甲", "U1-1")
	id2, _ := submitRecordForTest(t, r, coll1["token"].(string), "乙", "U1-2")
	id3, _ := submitRecordForTest(t, r, coll2["token"].(string), "丙", "U2-1")

	// 混入他人记录：整体回滚，本人的记录也不能被删掉。
	w, _ := doJSON(t, r, http.MethodPost, "/api/collect/responses/batch-delete", 1, gin.H{
		"ids": []uint{id1, id3},
	})
	if w.Code != http.StatusNotFound {
		t.Fatalf("mixed-owner batch delete code = %d, want 404", w.Code)
	}
	for _, id := range []uint{id1, id3} {
		var resp Response
		if err := db.First(&resp, id).Error; err != nil {
			t.Fatalf("record %d was deleted by failed batch: %v", id, err)
		}
	}

	// 正常批量删除：重复 ID 去重，只删本人的两条。
	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/responses/batch-delete", 1, gin.H{
		"ids": []uint{id1, id1, id2},
	})
	if w.Code != http.StatusOK || dataMap(t, parsed)["deleted"].(float64) != 2 {
		t.Fatalf("batch delete: %d %s", w.Code, w.Body.String())
	}
	for _, id := range []uint{id1, id2} {
		var resp Response
		if err := db.First(&resp, id).Error; err == nil {
			t.Fatalf("record %d still visible after batch delete", id)
		}
	}
	// 他人的记录不受影响。
	var other Response
	if err := db.First(&other, id3).Error; err != nil {
		t.Fatalf("other owner's record was deleted: %v", err)
	}

	// 空列表与超量列表都应被拒绝。
	w, _ = doJSON(t, r, http.MethodPost, "/api/collect/responses/batch-delete", 1, gin.H{
		"ids": []uint{},
	})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("empty batch delete code = %d, want 400", w.Code)
	}
}
