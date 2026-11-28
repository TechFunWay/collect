package collect

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"smallgo/server/config"
	"smallgo/server/database"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func createRecycleTestCollection(t *testing.T, r *gin.Engine, user int, title string) map[string]interface{} {
	t.Helper()
	return createCollectionForTest(t, r, user, func(p *collectionPayload) { p.Title = title })
}

func submitRecycleFileRecord(t *testing.T, r *gin.Engine, coll map[string]interface{}, name, code, content string) (uint, string, string) {
	t.Helper()
	token := coll["token"].(string)
	key := uploadForTest(t, r, token, name+".png", content)
	w, parsed := submitValues(t, r, token, 0, map[string]interface{}{
		"f_name": name, "f_idcard": code,
		"f_files": []interface{}{map[string]interface{}{"key": key, "name": name + ".png", "size": float64(len(content))}},
	})
	if w.Code != http.StatusOK || parsed["code"].(float64) != 0 {
		t.Fatalf("submit file record: %d %s", w.Code, w.Body.String())
	}
	data := parsed["data"].(map[string]interface{})
	id := uint(data["response_id"].(float64))
	editCode := data["edit_code"].(string)
	filePath := filepath.Join(config.C.UploadDir, "collect", fmt.Sprint(uint(coll["id"].(float64))), fmt.Sprint(id), key)
	return id, editCode, filePath
}

func TestRecycleBinCollectionSoftDeleteAndRestore(t *testing.T) {
	r, db := newTestAPI(t)
	coll := createRecycleTestCollection(t, r, 1, "回收站搜集")
	respID, _, filePath := submitRecycleFileRecord(t, r, coll, "张三", "RB-1", "file-bytes")
	collID := uint(coll["id"].(float64))

	w, _ := doJSON(t, r, http.MethodDelete, fmt.Sprintf("/api/collect/collections/%d", collID), 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("soft delete collection: %d %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(filePath); err != nil {
		t.Fatalf("soft delete must keep attachment file: %v", err)
	}
	var stored Collection
	if err := db.Unscoped().First(&stored, collID).Error; err != nil || !stored.DeletedAt.Valid {
		t.Fatalf("collection should be soft-deleted: %+v %v", stored, err)
	}
	var resp Response
	if err := db.First(&resp, respID).Error; err != nil {
		t.Fatalf("response should remain active under soft-deleted collection: %v", err)
	}

	w, _ = doJSON(t, r, http.MethodGet, fmt.Sprintf("/api/collect/collections/%d", collID), 1, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("deleted collection normal read = %d, want 404", w.Code)
	}
	w, _ = doJSON(t, r, http.MethodGet, "/api/collect/public/"+coll["token"].(string), 0, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("deleted collection public read = %d, want 404", w.Code)
	}
	w, parsed := doJSON(t, r, http.MethodGet, "/api/collect/records", 1, nil)
	if got := int(dataMap(t, parsed)["total"].(float64)); got != 0 {
		t.Fatalf("records under deleted collection total = %d, want 0", got)
	}

	w, parsed = doJSON(t, r, http.MethodGet, "/api/collect/recycle-bin?type=collection", 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list recycle bin: %d %s", w.Code, w.Body.String())
	}
	data := dataMap(t, parsed)
	if data["total"].(float64) != 1 || data["retention_days"].(float64) != 30 {
		t.Fatalf("recycle bin summary = %v", data)
	}
	item := data["items"].([]interface{})[0].(map[string]interface{})
	if item["type"] != "collection" || item["title"] != "回收站搜集" || item["response_count"].(float64) != 1 {
		t.Fatalf("recycle bin collection item = %v", item)
	}

	w, _ = doJSON(t, r, http.MethodPost, "/api/collect/recycle-bin/restore", 1, gin.H{"type": "collection", "id": collID})
	if w.Code != http.StatusOK {
		t.Fatalf("restore collection: %d %s", w.Code, w.Body.String())
	}
	w, _ = doJSON(t, r, http.MethodGet, fmt.Sprintf("/api/collect/collections/%d", collID), 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("restored collection read = %d, want 200", w.Code)
	}
	w, _ = doJSON(t, r, http.MethodGet, "/api/collect/public/"+coll["token"].(string), 0, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("restored public read = %d, want 200", w.Code)
	}
	w, parsed = doJSON(t, r, http.MethodGet, "/api/collect/recycle-bin?type=collection", 1, nil)
	if dataMap(t, parsed)["total"].(float64) != 0 {
		t.Fatalf("restored collection still in recycle bin: %v", parsed)
	}
}

func TestRecycleBinRecordSoftDeleteAndRestore(t *testing.T) {
	r, db := newTestAPI(t)
	coll := createRecycleTestCollection(t, r, 1, "记录回收站")
	respID, editCode, filePath := submitRecycleFileRecord(t, r, coll, "李四", "RB-2", "record-file")
	collID := uint(coll["id"].(float64))

	w, _ := doJSON(t, r, http.MethodDelete, fmt.Sprintf("/api/collect/responses/%d", respID), 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("soft delete response: %d %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(filePath); err != nil {
		t.Fatalf("soft delete must keep attachment file: %v", err)
	}
	var resp Response
	if err := db.Unscoped().First(&resp, respID).Error; err != nil || !resp.DeletedAt.Valid {
		t.Fatalf("response should be soft-deleted: %+v %v", resp, err)
	}
	w, parsed := doJSON(t, r, http.MethodGet, fmt.Sprintf("/api/collect/collections/%d/responses", collID), 1, nil)
	if got := int(dataMap(t, parsed)["total"].(float64)); got != 0 {
		t.Fatalf("normal response total = %d, want 0", got)
	}
	w, _ = doJSON(t, r, http.MethodGet, "/api/collect/public/"+coll["token"].(string)+"/mine?code="+editCode, 0, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("deleted response public mine = %d, want 404", w.Code)
	}
	var att Attachment
	db.Where("response_id = ?", respID).First(&att)
	w, _ = doJSON(t, r, http.MethodGet, fmt.Sprintf("/api/collect/attachments/%d/download", att.ID), 1, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("deleted response attachment download = %d, want 404", w.Code)
	}
	w, _ = doJSON(t, r, http.MethodGet, fmt.Sprintf("/api/collect/collections/%d/attachments.zip", collID), 1, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("deleted response attachment zip = %d, want 404", w.Code)
	}

	w, parsed = doJSON(t, r, http.MethodGet, "/api/collect/recycle-bin?type=record", 1, nil)
	item := dataItems(t, parsed)[0].(map[string]interface{})
	if item["type"] != "record" || item["title"] != "记录回收站" || item["subtitle"] != "RB-2" || item["collection_id"].(float64) != float64(collID) {
		t.Fatalf("recycle bin record item = %v", item)
	}

	w, _ = doJSON(t, r, http.MethodPost, "/api/collect/recycle-bin/restore", 1, gin.H{"type": "record", "id": respID})
	if w.Code != http.StatusOK {
		t.Fatalf("restore record: %d %s", w.Code, w.Body.String())
	}
	w, _ = doJSON(t, r, http.MethodGet, "/api/collect/public/"+coll["token"].(string)+"/mine?code="+editCode, 0, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("restored public mine = %d, want 200", w.Code)
	}
	if _, err := os.Stat(filePath); err != nil {
		t.Fatalf("restored record attachment missing: %v", err)
	}
}

func TestRecycleBinPurgeCascadesDatabaseAndFiles(t *testing.T) {
	r, db := newTestAPI(t)

	t.Run("collection", func(t *testing.T) {
		coll := createRecycleTestCollection(t, r, 1, "彻底删除搜集")
		_, _, filePath := submitRecycleFileRecord(t, r, coll, "王五", "PURGE-C", "collection-file")
		collID := uint(coll["id"].(float64))
		doJSON(t, r, http.MethodDelete, fmt.Sprintf("/api/collect/collections/%d", collID), 1, nil)
		w, _ := doJSON(t, r, http.MethodDelete, fmt.Sprintf("/api/collect/recycle-bin/collection/%d", collID), 1, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("purge collection: %d %s", w.Code, w.Body.String())
		}
		var collectionCount, responseCount, attachmentCount int64
		db.Unscoped().Model(&Collection{}).Where("id = ?", collID).Count(&collectionCount)
		db.Unscoped().Model(&Response{}).Where("collection_id = ?", collID).Count(&responseCount)
		db.Unscoped().Model(&Attachment{}).Where("collection_id = ?", collID).Count(&attachmentCount)
		if collectionCount != 0 || responseCount != 0 || attachmentCount != 0 {
			t.Fatalf("purged collection left rows: collection=%d response=%d attachment=%d", collectionCount, responseCount, attachmentCount)
		}
		if _, err := os.Stat(filePath); !os.IsNotExist(err) {
			t.Fatalf("purged collection file still exists: %v", err)
		}
	})

	t.Run("record", func(t *testing.T) {
		coll := createRecycleTestCollection(t, r, 1, "彻底删除记录")
		respID, _, filePath := submitRecycleFileRecord(t, r, coll, "赵六", "PURGE-R", "record-file")
		doJSON(t, r, http.MethodDelete, fmt.Sprintf("/api/collect/responses/%d", respID), 1, nil)
		w, _ := doJSON(t, r, http.MethodDelete, fmt.Sprintf("/api/collect/recycle-bin/record/%d", respID), 1, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("purge record: %d %s", w.Code, w.Body.String())
		}
		var responseCount, attachmentCount int64
		db.Unscoped().Model(&Response{}).Where("id = ?", respID).Count(&responseCount)
		db.Unscoped().Model(&Attachment{}).Where("response_id = ?", respID).Count(&attachmentCount)
		if responseCount != 0 || attachmentCount != 0 {
			t.Fatalf("purged record rows remain: response=%d attachment=%d", responseCount, attachmentCount)
		}
		if _, err := os.Stat(filePath); !os.IsNotExist(err) {
			t.Fatalf("purged record file still exists: %v", err)
		}
	})
}

func TestRecycleBinOwnershipAndRestoreGuard(t *testing.T) {
	r, db := newTestAPI(t)
	coll1 := createRecycleTestCollection(t, r, 1, "用户一回收站")
	resp1, _, _ := submitRecycleFileRecord(t, r, coll1, "甲", "OWN-1", "one")
	createRecycleTestCollection(t, r, 2, "用户二搜集")
	collID := uint(coll1["id"].(float64))

	doJSON(t, r, http.MethodDelete, fmt.Sprintf("/api/collect/collections/%d", collID), 1, nil)
	var resp Response
	db.First(&resp, resp1)
	if err := db.Delete(&resp).Error; err != nil {
		t.Fatalf("soft delete response under deleted collection: %v", err)
	}

	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/recycle-bin/restore", 1, gin.H{"type": "record", "id": resp1})
	if w.Code != http.StatusBadRequest || parsed["message"] != "请先恢复所属搜集" {
		t.Fatalf("restore guard = %d %v", w.Code, parsed)
	}
	w, _ = doJSON(t, r, http.MethodPost, "/api/collect/recycle-bin/restore", 2, gin.H{"type": "collection", "id": collID})
	if w.Code != http.StatusNotFound {
		t.Fatalf("cross-user restore = %d, want 404", w.Code)
	}
	w, _ = doJSON(t, r, http.MethodDelete, fmt.Sprintf("/api/collect/recycle-bin/collection/%d", collID), 2, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("cross-user purge collection = %d, want 404", w.Code)
	}
	w, _ = doJSON(t, r, http.MethodDelete, fmt.Sprintf("/api/collect/recycle-bin/record/%d", resp1), 2, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("cross-user purge record = %d, want 404", w.Code)
	}

	w, _ = doJSON(t, r, http.MethodPost, "/api/collect/recycle-bin/restore", 1, gin.H{"type": "collection", "id": collID})
	if w.Code != http.StatusOK {
		t.Fatalf("restore collection before record: %d %s", w.Code, w.Body.String())
	}
	w, _ = doJSON(t, r, http.MethodPost, "/api/collect/recycle-bin/restore", 1, gin.H{"type": "record", "id": resp1})
	if w.Code != http.StatusOK {
		t.Fatalf("restore record after collection: %d %s", w.Code, w.Body.String())
	}
}

func TestPurgeExpiredRecycleBinOnlyRemovesExpiredItems(t *testing.T) {
	r, db := newTestAPI(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	oldTime := now.AddDate(0, 0, -31)
	recentTime := now.AddDate(0, 0, -1)

	oldColl := createRecycleTestCollection(t, r, 1, "过期搜集")
	oldCollResp, _, oldCollFile := submitRecycleFileRecord(t, r, oldColl, "过期搜集记录", "OLD-C", "old-collection-file")
	oldCollID := uint(oldColl["id"].(float64))
	db.Delete(&Collection{}, oldCollID)
	db.Unscoped().Model(&Collection{}).Where("id = ?", oldCollID).Update("deleted_at", oldTime)

	recentColl := createRecycleTestCollection(t, r, 1, "保留搜集")
	submitRecycleFileRecord(t, r, recentColl, "保留搜集记录", "NEW-C", "new-collection-file")
	recentCollID := uint(recentColl["id"].(float64))
	db.Delete(&Collection{}, recentCollID)
	db.Unscoped().Model(&Collection{}).Where("id = ?", recentCollID).Update("deleted_at", recentTime)

	activeColl := createRecycleTestCollection(t, r, 1, "活跃搜集")
	oldResp, _, oldRespFile := submitRecycleFileRecord(t, r, activeColl, "过期记录", "OLD-R", "old-record-file")
	recentResp, _, _ := submitRecycleFileRecord(t, r, activeColl, "保留记录", "NEW-R", "new-record-file")
	db.Delete(&Response{}, oldResp)
	db.Delete(&Response{}, recentResp)
	db.Unscoped().Model(&Response{}).Where("id = ?", oldResp).Update("deleted_at", oldTime)
	db.Unscoped().Model(&Response{}).Where("id = ?", recentResp).Update("deleted_at", recentTime)

	collections, records, err := purgeExpiredRecycleBin(db, 30, now)
	if err != nil {
		t.Fatalf("purge expired: %v", err)
	}
	if collections != 1 || records != 1 {
		t.Fatalf("purged counts = %d collections, %d records; want 1, 1", collections, records)
	}

	var count int64
	db.Unscoped().Model(&Collection{}).Where("id = ?", oldCollID).Count(&count)
	if count != 0 {
		t.Fatal("expired collection should be hard-deleted")
	}
	db.Unscoped().Model(&Response{}).Where("id = ?", oldCollResp).Count(&count)
	if count != 0 {
		t.Fatal("expired collection response should be cascade-deleted")
	}
	if _, err := os.Stat(oldCollFile); !os.IsNotExist(err) {
		t.Fatalf("expired collection file remains: %v", err)
	}
	db.Unscoped().Model(&Collection{}).Where("id = ?", recentCollID).Count(&count)
	if count != 1 {
		t.Fatal("recent collection should remain")
	}
	db.Unscoped().Model(&Response{}).Where("id = ?", oldResp).Count(&count)
	if count != 0 {
		t.Fatal("expired standalone record should be hard-deleted")
	}
	if _, err := os.Stat(oldRespFile); !os.IsNotExist(err) {
		t.Fatalf("expired record file remains: %v", err)
	}
	db.Unscoped().Model(&Response{}).Where("id = ?", recentResp).Count(&count)
	if count != 1 {
		t.Fatal("recent standalone record should remain")
	}
}

func TestUserCleanupRemovesSoftDeletedCollections(t *testing.T) {
	r, db := newTestAPI(t)
	coll := createRecycleTestCollection(t, r, 1, "用户删除清理")
	respID, _, filePath := submitRecycleFileRecord(t, r, coll, "清理", "USER-CLEAN", "cleanup-file")
	collID := uint(coll["id"].(float64))
	db.Delete(&Collection{}, collID)

	if err := database.CleanupUserAppData(db, 1); err != nil {
		t.Fatalf("cleanup user data: %v", err)
	}
	var count int64
	db.Unscoped().Model(&Collection{}).Where("id = ?", collID).Count(&count)
	if count != 0 {
		t.Fatal("soft-deleted collection should be removed during user cleanup")
	}
	db.Unscoped().Model(&Response{}).Where("id = ?", respID).Count(&count)
	if count != 0 {
		t.Fatal("response should be removed during user cleanup")
	}
	if _, err := os.Stat(filePath); !os.IsNotExist(err) {
		t.Fatalf("user cleanup left attachment file: %v", err)
	}
}

func TestPurgeExpiredRecycleBinSkipsRestoredItems(t *testing.T) {
	t.Run("collection", func(t *testing.T) {
		r, db := newTestAPI(t)
		coll := createRecycleTestCollection(t, r, 1, "恢复竞态搜集")
		respID, _, filePath := submitRecycleFileRecord(t, r, coll, "竞态", "RACE-C", "race-file")
		collID := uint(coll["id"].(float64))
		oldTime := time.Now().AddDate(0, 0, -31)
		if err := db.Delete(&Collection{}, collID).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Unscoped().Model(&Collection{}).Where("id = ?", collID).Update("deleted_at", oldTime).Error; err != nil {
			t.Fatal(err)
		}

		const callback = "test:restore_collection_before_purge"
		db.Callback().Delete().Before("gorm:delete").Register(callback, func(tx *gorm.DB) {
			if tx.Statement.Table == "collections" {
				if err := tx.Exec("UPDATE collections SET deleted_at = NULL WHERE id = ?", collID).Error; err != nil {
					tx.AddError(err)
				}
			}
		})
		defer db.Callback().Delete().Remove(callback)

		collections, records, err := purgeExpiredRecycleBin(db, 30, time.Now())
		if err != nil {
			t.Fatalf("purge: %v", err)
		}
		if collections != 0 || records != 0 {
			t.Fatalf("restored items were purged: collections=%d records=%d", collections, records)
		}
		var count int64
		db.Unscoped().Model(&Collection{}).Where("id = ?", collID).Count(&count)
		if count != 1 {
			t.Fatal("restored collection row missing")
		}
		db.Unscoped().Model(&Response{}).Where("id = ?", respID).Count(&count)
		if count != 1 {
			t.Fatal("response under restored collection missing")
		}
		if _, err := os.Stat(filePath); err != nil {
			t.Fatalf("restored collection file missing: %v", err)
		}
	})

	t.Run("record", func(t *testing.T) {
		r, db := newTestAPI(t)
		coll := createRecycleTestCollection(t, r, 1, "恢复竞态记录")
		respID, _, filePath := submitRecycleFileRecord(t, r, coll, "竞态", "RACE-R", "race-record")
		oldTime := time.Now().AddDate(0, 0, -31)
		if err := db.Delete(&Response{}, respID).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Unscoped().Model(&Response{}).Where("id = ?", respID).Update("deleted_at", oldTime).Error; err != nil {
			t.Fatal(err)
		}

		const callback = "test:restore_response_before_purge"
		db.Callback().Delete().Before("gorm:delete").Register(callback, func(tx *gorm.DB) {
			if tx.Statement.Table == "responses" {
				if err := tx.Exec("UPDATE responses SET deleted_at = NULL WHERE id = ?", respID).Error; err != nil {
					tx.AddError(err)
				}
			}
		})
		defer db.Callback().Delete().Remove(callback)

		collections, records, err := purgeExpiredRecycleBin(db, 30, time.Now())
		if err != nil {
			t.Fatalf("purge: %v", err)
		}
		if collections != 0 || records != 0 {
			t.Fatalf("restored record was purged: collections=%d records=%d", collections, records)
		}
		var count int64
		db.Unscoped().Model(&Response{}).Where("id = ?", respID).Count(&count)
		if count != 1 {
			t.Fatal("restored response row missing")
		}
		if _, err := os.Stat(filePath); err != nil {
			t.Fatalf("restored response file missing: %v", err)
		}
	})
}

func TestPurgeFileFailureRollsBackDatabase(t *testing.T) {
	r, db := newTestAPI(t)
	coll := createRecycleTestCollection(t, r, 1, "文件故障")
	respID, _, filePath := submitRecycleFileRecord(t, r, coll, "故障", "FAIL-PURGE", "keep-me")
	collID := uint(coll["id"].(float64))
	if err := db.Delete(&Collection{}, collID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Unscoped().Model(&Collection{}).Where("id = ?", collID).Update("deleted_at", time.Now().AddDate(0, 0, -31)).Error; err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(uploadsBase(), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uploadsBase(), ".quarantine"), []byte("blocked"), 0644); err != nil {
		t.Fatal(err)
	}

	if _, _, err := purgeExpiredRecycleBin(db, 30, time.Now()); err == nil {
		t.Fatal("file quarantine failure should propagate")
	}
	var count int64
	db.Unscoped().Model(&Collection{}).Where("id = ?", collID).Count(&count)
	if count != 1 {
		t.Fatal("collection row should survive file failure")
	}
	db.Unscoped().Model(&Response{}).Where("id = ?", respID).Count(&count)
	if count != 1 {
		t.Fatal("response row should survive file failure")
	}
	if _, err := os.Stat(filePath); err != nil {
		t.Fatalf("attachment file should survive file failure: %v", err)
	}
}

func TestUserCleanupRemovesExportDirectory(t *testing.T) {
	_, db := newTestAPI(t)
	config.C.DataDir = t.TempDir()
	exportDir := exportsRoot(1)
	if err := os.MkdirAll(exportDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(exportDir, "backup.xlsx"), []byte("xlsx"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := database.CleanupUserAppData(db, 1); err != nil {
		t.Fatalf("cleanup user data: %v", err)
	}
	if _, err := os.Stat(exportDir); !os.IsNotExist(err) {
		t.Fatalf("user export directory should be removed: %v", err)
	}
}

func TestPublicSubmitFailureHardDeletesResponse(t *testing.T) {
	r, db := newTestAPI(t)
	coll := createCollectionForTest(t, r, 1, nil)
	collID := uint(coll["id"].(float64))
	_, parsed := submitValues(t, r, coll["token"].(string), 0, map[string]interface{}{
		"f_name": "失败", "f_idcard": "FAIL-1",
		"f_files": []interface{}{map[string]interface{}{"key": "missing.png", "name": "missing.png", "size": 1.0}},
	})
	if parsed["code"].(float64) == 0 {
		t.Fatal("submit with missing attachment should fail")
	}
	var count int64
	db.Unscoped().Model(&Response{}).Where("collection_id = ?", collID).Count(&count)
	if count != 0 {
		t.Fatalf("failed submit left %d response rows, want hard delete", count)
	}
}
