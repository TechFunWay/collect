package collect

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"gorm.io/gorm"
)

func createDashboardCollection(t *testing.T, db *gorm.DB, userID uint, title string) Collection {
	t.Helper()
	coll := Collection{
		UserID: userID,
		Token:  newShareToken(),
		Title:  title,
		Fields: "[]",
		Status: StatusOpen,
	}
	if err := db.Create(&coll).Error; err != nil {
		t.Fatalf("create collection: %v", err)
	}
	return coll
}

func createDashboardResponse(t *testing.T, db *gorm.DB, collectionID uint, status string, submittedAt time.Time) Response {
	t.Helper()
	resp := Response{
		CollectionID: collectionID,
		Values:       "{}",
		EditCode:     newEditCode(),
		Status:       status,
		SubmittedAt:  submittedAt,
	}
	if err := db.Create(&resp).Error; err != nil {
		t.Fatalf("create response: %v", err)
	}
	return resp
}

func TestDashboardUserIsolationAndStatusCounts(t *testing.T) {
	r, db := newTestAPI(t)
	collA := createDashboardCollection(t, db, 1, "搜集 A")
	collB := createDashboardCollection(t, db, 1, "搜集 B")
	collC := createDashboardCollection(t, db, 2, "搜集 C")
	now := time.Now()

	createDashboardResponse(t, db, collA.ID, RecordStatusPending, now)
	createDashboardResponse(t, db, collA.ID, RecordStatusValid, now)
	createDashboardResponse(t, db, collB.ID, RecordStatusInvalid, now)
	createDashboardResponse(t, db, collC.ID, RecordStatusPending, now)

	w, parsed := doJSON(t, r, http.MethodGet, "/api/collect/dashboard", 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("dashboard user 1: %d %s", w.Code, w.Body.String())
	}
	data := dataMap(t, parsed)
	if data["total_collections"].(float64) != 2 || data["total_records"].(float64) != 3 {
		t.Fatalf("dashboard totals = %v", data)
	}
	counts := data["status_counts"].(map[string]interface{})
	if counts[RecordStatusPending].(float64) != 1 || counts[RecordStatusValid].(float64) != 1 || counts[RecordStatusInvalid].(float64) != 1 {
		t.Fatalf("dashboard status counts = %v", counts)
	}
	collections := data["collections"].([]interface{})
	if len(collections) != 2 || collections[0].(map[string]interface{})["id"].(float64) != float64(collA.ID) || collections[0].(map[string]interface{})["response_count"].(float64) != 2 {
		t.Fatalf("dashboard collections = %v", collections)
	}
	if len(data["trend"].([]interface{})) != dashboardTrendDays {
		t.Fatalf("dashboard trend length = %d", len(data["trend"].([]interface{})))
	}

	w, parsed = doJSON(t, r, http.MethodGet, "/api/collect/dashboard", 2, nil)
	data = dataMap(t, parsed)
	if data["total_collections"].(float64) != 1 || data["total_records"].(float64) != 1 {
		t.Fatalf("dashboard user 2 totals = %v", data)
	}
	if item := data["collections"].([]interface{})[0].(map[string]interface{}); item["id"].(float64) != float64(collC.ID) {
		t.Fatalf("dashboard user 2 leaked another collection: %v", item)
	}

	if err := db.Delete(&Collection{}, collB.ID).Error; err != nil {
		t.Fatalf("soft delete collection: %v", err)
	}
	w, parsed = doJSON(t, r, http.MethodGet, "/api/collect/dashboard", 1, nil)
	data = dataMap(t, parsed)
	if data["total_collections"].(float64) != 1 || data["total_records"].(float64) != 2 {
		t.Fatalf("dashboard after soft delete totals = %v", data)
	}
	counts = data["status_counts"].(map[string]interface{})
	if counts[RecordStatusInvalid].(float64) != 0 {
		t.Fatalf("soft-deleted collection records counted: %v", counts)
	}
}

func TestDashboardCollectionsSortedAndLimited(t *testing.T) {
	r, db := newTestAPI(t)
	now := time.Now()
	counts := []int{0, 2, 1, 3, 0, 2, 1, 3, 0, 1}
	ids := make([]uint, 0, len(counts))
	for i, count := range counts {
		coll := createDashboardCollection(t, db, 1, fmt.Sprintf("搜集 %d", i+1))
		ids = append(ids, coll.ID)
		for j := 0; j < count; j++ {
			createDashboardResponse(t, db, coll.ID, RecordStatusPending, now)
		}
	}

	w, parsed := doJSON(t, r, http.MethodGet, "/api/collect/dashboard", 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("dashboard: %d %s", w.Code, w.Body.String())
	}
	data := dataMap(t, parsed)
	if data["total_collections"].(float64) != 10 || data["total_records"].(float64) != 13 {
		t.Fatalf("dashboard totals = %v", data)
	}
	collections := data["collections"].([]interface{})
	if len(collections) != 8 {
		t.Fatalf("dashboard collections length = %d, want 8", len(collections))
	}
	wantIDs := []uint{ids[7], ids[3], ids[5], ids[1], ids[9], ids[6], ids[2], ids[8]}
	wantCounts := []int64{3, 3, 2, 2, 1, 1, 1, 0}
	for i, raw := range collections {
		item := raw.(map[string]interface{})
		if uint(item["id"].(float64)) != wantIDs[i] || item["response_count"].(float64) != float64(wantCounts[i]) {
			t.Fatalf("collection rank %d = %v, want id=%d count=%d", i, item, wantIDs[i], wantCounts[i])
		}
	}
}

func TestDashboardTrendFourteenDays(t *testing.T) {
	r, db := newTestAPI(t)
	now := time.Date(2026, 1, 20, 12, 0, 0, 0, time.Local)
	today := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location())
	start := today.AddDate(0, 0, -(dashboardTrendDays - 1))
	yesterday := today.AddDate(0, 0, -1)
	outside := start.AddDate(0, 0, -1)

	coll := createDashboardCollection(t, db, 1, "趋势搜集")
	other := createDashboardCollection(t, db, 2, "他人搜集")
	createDashboardResponse(t, db, coll.ID, RecordStatusPending, today)
	createDashboardResponse(t, db, coll.ID, RecordStatusPending, today.Add(time.Hour))
	createDashboardResponse(t, db, coll.ID, RecordStatusValid, yesterday)
	createDashboardResponse(t, db, coll.ID, RecordStatusInvalid, start)
	createDashboardResponse(t, db, coll.ID, RecordStatusPending, outside)
	deleted := createDashboardResponse(t, db, coll.ID, RecordStatusPending, today)
	if err := db.Delete(&deleted).Error; err != nil {
		t.Fatalf("soft delete response: %v", err)
	}
	createDashboardResponse(t, db, other.ID, RecordStatusPending, today)

	data, err := buildDashboard(db, 1, now)
	if err != nil {
		t.Fatalf("build dashboard: %v", err)
	}
	if data.TotalRecords != 5 {
		t.Fatalf("total records = %d, want 5", data.TotalRecords)
	}
	if data.StatusCounts[RecordStatusPending] != 3 || data.StatusCounts[RecordStatusValid] != 1 || data.StatusCounts[RecordStatusInvalid] != 1 {
		t.Fatalf("status counts = %v", data.StatusCounts)
	}
	if len(data.Trend) != dashboardTrendDays {
		t.Fatalf("trend length = %d, want %d", len(data.Trend), dashboardTrendDays)
	}
	if data.Trend[0].Date != start.Format("2006-01-02") || data.Trend[0].Count != 1 {
		t.Fatalf("trend first point = %+v", data.Trend[0])
	}
	if data.Trend[dashboardTrendDays-2].Date != yesterday.Format("2006-01-02") || data.Trend[dashboardTrendDays-2].Count != 1 {
		t.Fatalf("trend yesterday = %+v", data.Trend[dashboardTrendDays-2])
	}
	if data.Trend[dashboardTrendDays-1].Date != today.Format("2006-01-02") || data.Trend[dashboardTrendDays-1].Count != 2 {
		t.Fatalf("trend today = %+v", data.Trend[dashboardTrendDays-1])
	}
	for i := 1; i < dashboardTrendDays-2; i++ {
		if data.Trend[i].Count != 0 {
			t.Fatalf("trend point %d should be zero: %+v", i, data.Trend[i])
		}
	}

	w, parsed := doJSON(t, r, http.MethodGet, "/api/collect/dashboard", 1, nil)
	if w.Code != http.StatusOK || len(dataMap(t, parsed)["trend"].([]interface{})) != dashboardTrendDays {
		t.Fatalf("dashboard endpoint trend: %d %s", w.Code, w.Body.String())
	}
}
