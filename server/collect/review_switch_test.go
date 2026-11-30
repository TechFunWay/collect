package collect

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
)

// createRecordCollectionNoReviewForTest 建一个关掉审核的搜集（字段与判重同默认版本）。
func createRecordCollectionNoReviewForTest(t *testing.T, r *gin.Engine, user int, title string) map[string]interface{} {
	t.Helper()
	return createCollectionForTest(t, r, user, func(p *collectionPayload) {
		p.Title = title
		p.Fields = []Field{
			{Key: "f_name", Label: "姓名", Type: FieldText, Required: true},
			{Key: "f_code", Label: "编号", Type: FieldText, Required: true},
		}
		p.DedupField = "f_code"
		p.DedupStrategy = DedupAllow
		noReview := false
		p.RequireReview = &noReview
	})
}

// TestRequireReviewOffAutoValid 覆盖「关闭审核」开关：
// 1. 默认新建的搜集需要审核，提交后是 pending；
// 2. 关掉 require_review 后，新提交直接是 valid；
// 3. 有效记录是冻结态——凭码只能查看，不能再修改（免审核也一样）；
// 4. 开启审核的搜集，待审期间仍可凭码修改自己的提交；
// 5. 审核通过后同样只能查看。
func TestRequireReviewOffAutoValid(t *testing.T) {
	r, db := newTestAPI(t)

	// 1) 默认开启审核
	collDefault := createRecordCollectionForTest(t, r, 1, "默认审核")
	if got, _ := collDefault["require_review"].(bool); !got {
		t.Fatalf("default require_review = %v, want true", collDefault["require_review"])
	}
	idDefault, _ := submitRecordForTest(t, r, collDefault["token"].(string), "甲", "D-1")
	var respDefault Response
	db.First(&respDefault, idDefault)
	if respDefault.Status != RecordStatusPending {
		t.Fatalf("default collection status = %q, want pending", respDefault.Status)
	}

	// 2) 关掉审核后新提交直接有效
	collNoReview := createRecordCollectionNoReviewForTest(t, r, 1, "免审核")
	idNoReview, codeNoReview := submitRecordForTest(t, r, collNoReview["token"].(string), "乙", "N-1")
	var respNoReview Response
	db.First(&respNoReview, idNoReview)
	if respNoReview.Status != RecordStatusValid {
		t.Fatalf("no-review collection status = %q, want valid", respNoReview.Status)
	}
	if respNoReview.ReviewNote != "" {
		t.Fatalf("no-review collection review_note = %q, want empty", respNoReview.ReviewNote)
	}

	// 3a) 有效记录凭码可以查看
	w, _ := doJSON(t, r, http.MethodGet, "/api/collect/public/"+collNoReview["token"].(string)+"/mine?code="+codeNoReview, 0, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("view valid record = %d %s, want 200", w.Code, w.Body.String())
	}
	// 3b) 免审核的搜集可以一直改（直到组织者关掉「允许修改」），改完仍是有效
	w, _ = doJSON(t, r, http.MethodPut, "/api/collect/public/"+collNoReview["token"].(string)+"/mine?code="+codeNoReview, 0, gin.H{
		"values": gin.H{"f_name": "乙改", "f_code": "N-1"},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("edit valid record on no-review collection = %d %s, want 200", w.Code, w.Body.String())
	}
	var afterEdit Response
	db.First(&afterEdit, idNoReview)
	if afterEdit.Status != RecordStatusValid {
		t.Fatalf("status after edit = %q, want valid", afterEdit.Status)
	}

	// 3c) 关掉「允许修改」后就不能再改
	if err := db.Model(&Collection{}).Where("id = ?", collNoReview["id"]).Update("allow_edit", false).Error; err != nil {
		t.Fatalf("disable allow_edit: %v", err)
	}
	w, _ = doJSON(t, r, http.MethodPut, "/api/collect/public/"+collNoReview["token"].(string)+"/mine?code="+codeNoReview, 0, gin.H{
		"values": gin.H{"f_name": "乙再改", "f_code": "N-1"},
	})
	if w.Code != http.StatusForbidden {
		t.Fatalf("edit after allow_edit off = %d, want 403", w.Code)
	}

	// 4) 待审记录仍可凭码修改（回归保护）
	w, _ = doJSON(t, r, http.MethodPut, "/api/collect/public/"+collDefault["token"].(string)+"/mine?code="+respDefault.EditCode, 0, gin.H{
		"values": gin.H{"f_name": "甲改", "f_code": "D-1"},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("edit pending record = %d %s, want 200", w.Code, w.Body.String())
	}

	// 5) 审核通过后只能查看
	w, _ = doJSON(t, r, http.MethodPatch, "/api/collect/records/status", 1, gin.H{
		"ids": []uint{idDefault}, "status": RecordStatusValid,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("approve default = %d %s", w.Code, w.Body.String())
	}
	w, _ = doJSON(t, r, http.MethodGet, "/api/collect/public/"+collDefault["token"].(string)+"/mine?code="+respDefault.EditCode, 0, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("view approved record = %d, want 200", w.Code)
	}
	w, _ = doJSON(t, r, http.MethodPut, "/api/collect/public/"+collDefault["token"].(string)+"/mine?code="+respDefault.EditCode, 0, gin.H{
		"values": gin.H{"f_name": "甲再改", "f_code": "D-1"},
	})
	if w.Code != http.StatusForbidden {
		t.Fatalf("edit approved record = %d, want 403", w.Code)
	}
}
