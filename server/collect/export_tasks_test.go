package collect

import (
	"net/http"
	"testing"
	"time"
)

func TestExportHistoryUserIsolationAndPagination(t *testing.T) {
	r, db := newTestAPI(t)
	base := time.Date(2026, 1, 1, 10, 0, 0, 0, time.Local)
	tasks := []ExportTask{
		{UserID: 1, Kind: ExportKindManual, Status: ExportStatusSuccess, FileName: "one.xlsx", RecordCount: 1, EmailStatus: ExportEmailDisabled, CreatedAt: base},
		{UserID: 1, Kind: ExportKindScheduled, Status: ExportStatusSuccess, FileName: "two.xlsx", RecordCount: 2, EmailStatus: ExportEmailSent, CreatedAt: base.Add(time.Hour)},
		{UserID: 1, Kind: ExportKindTest, Status: ExportStatusFailed, FileName: "", RecordCount: 0, EmailStatus: ExportEmailFailed, Error: "smtp failed", CreatedAt: base.Add(2 * time.Hour)},
		{UserID: 2, Kind: ExportKindManual, Status: ExportStatusSuccess, FileName: "other.xlsx", RecordCount: 9, EmailStatus: ExportEmailDisabled, CreatedAt: base.Add(3 * time.Hour)},
	}
	for i := range tasks {
		if err := db.Create(&tasks[i]).Error; err != nil {
			t.Fatalf("create task: %v", err)
		}
	}

	w, parsed := doJSON(t, r, http.MethodGet, "/api/collect/export/history?page=1&pageSize=2", 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("history page 1: %d %s", w.Code, w.Body.String())
	}
	data := dataMap(t, parsed)
	if data["total"].(float64) != 3 || data["page"].(float64) != 1 || data["pageSize"].(float64) != 2 {
		t.Fatalf("history summary = %v", data)
	}
	items := data["items"].([]interface{})
	if len(items) != 2 {
		t.Fatalf("history page 1 items = %d, want 2", len(items))
	}
	first := items[0].(map[string]interface{})
	second := items[1].(map[string]interface{})
	if first["id"].(float64) != float64(tasks[2].ID) || second["id"].(float64) != float64(tasks[1].ID) {
		t.Fatalf("history order = %v, %v", first["id"], second["id"])
	}
	if first["kind"] != ExportKindTest || first["status"] != ExportStatusFailed || first["email_status"] != ExportEmailFailed || first["error"] != "smtp failed" {
		t.Fatalf("history item fields = %v", first)
	}
	if _, exists := first["user_id"]; exists {
		t.Fatalf("history item leaked user_id: %v", first)
	}

	w, parsed = doJSON(t, r, http.MethodGet, "/api/collect/export/history?page=2&pageSize=2", 1, nil)
	data = dataMap(t, parsed)
	items = data["items"].([]interface{})
	if len(items) != 1 || items[0].(map[string]interface{})["id"].(float64) != float64(tasks[0].ID) {
		t.Fatalf("history page 2 = %v", items)
	}

	w, parsed = doJSON(t, r, http.MethodGet, "/api/collect/export/history", 2, nil)
	data = dataMap(t, parsed)
	if data["total"].(float64) != 1 {
		t.Fatalf("user 2 history total = %v", data["total"])
	}
	items = data["items"].([]interface{})
	if len(items) != 1 || items[0].(map[string]interface{})["id"].(float64) != float64(tasks[3].ID) {
		t.Fatalf("user 2 history leaked other tasks: %v", items)
	}
}

func TestTestMailRequiresConfiguredMail(t *testing.T) {
	r, db := newTestAPI(t)
	w, _ := doJSON(t, r, http.MethodPost, "/api/collect/export/test-mail", 1, nil)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("test-mail without config = %d, want 400; body=%s", w.Code, w.Body.String())
	}
	var count int64
	db.Model(&ExportTask{}).Where("user_id = ? AND kind = ?", 1, ExportKindTest).Count(&count)
	if count != 0 {
		t.Fatalf("unconfigured test-mail created %d tasks", count)
	}
}
