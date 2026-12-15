package collect

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestDatasetCreateAndList 建数据集、列出来、条目数与去重都对。
func TestDatasetCreateAndList(t *testing.T) {
	r, _ := newTestAPI(t)
	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/datasets", 1, gin.H{
		"name": "产品清单",
		"note": "用于产量填报",
		"text": "产品A\n产品B\n产品A\n\n# 注释\n产品C",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create dataset: %d %s", w.Code, w.Body.String())
	}
	d := dataMap(t, parsed)
	if n := int(d["item_count"].(float64)); n != 3 {
		t.Fatalf("item_count = %d，期望 3（去重、跳空行与注释）", n)
	}

	w2, p2 := doJSON(t, r, http.MethodGet, "/api/collect/datasets", 1, nil)
	if w2.Code != http.StatusOK {
		t.Fatalf("list: %d", w2.Code)
	}
	items := dataItems(t, p2)
	if len(items) != 1 {
		t.Fatalf("列表应有 1 个数据集，实际 %d", len(items))
	}
}

// TestDatasetGetReturnsItems 取单个数据集要带回完整条目。
func TestDatasetGetReturnsItems(t *testing.T) {
	r, _ := newTestAPI(t)
	_, parsed := doJSON(t, r, http.MethodPost, "/api/collect/datasets", 1, gin.H{
		"name": "车间", "items": []string{"一车间", "二车间"},
	})
	id := uint(dataMap(t, parsed)["id"].(float64))
	w, p2 := doJSON(t, r, http.MethodGet, "/api/collect/datasets/"+itoa(id), 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("get: %d %s", w.Code, w.Body.String())
	}
	items, _ := dataMap(t, p2)["items"].([]interface{})
	if len(items) != 2 {
		t.Fatalf("条目数 = %d，期望 2", len(items))
	}
}

// TestDatasetImportAppends 追加导入跳过重复。
func TestDatasetImportAppends(t *testing.T) {
	r, _ := newTestAPI(t)
	_, parsed := doJSON(t, r, http.MethodPost, "/api/collect/datasets", 1, gin.H{
		"name": "产品", "items": []string{"A", "B"},
	})
	id := uint(dataMap(t, parsed)["id"].(float64))
	w, p2 := doJSON(t, r, http.MethodPost, "/api/collect/datasets/"+itoa(id)+"/import", 1, gin.H{
		"text": "B\nC\nD",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("import: %d %s", w.Code, w.Body.String())
	}
	d := dataMap(t, p2)
	if n := int(d["added"].(float64)); n != 2 {
		t.Fatalf("added = %d，期望 2（B 已存在）", n)
	}
	if n := int(d["total"].(float64)); n != 4 {
		t.Fatalf("total = %d，期望 4", n)
	}
}

// TestDatasetFieldSnapshot 字段关联数据集后，保存表单时把条目快照进选项，
// 且不受字段自带 50 个选项的上限限制。
func TestDatasetFieldSnapshot(t *testing.T) {
	r, _ := newTestAPI(t)

	// 造一个 60 条的数据集（超过字段自带选项上限 50）
	items := make([]string, 0, 60)
	for i := 1; i <= 60; i++ {
		items = append(items, "产品"+itoa(uint(i)))
	}
	_, dp := doJSON(t, r, http.MethodPost, "/api/collect/datasets", 1, gin.H{
		"name": "大清单", "items": items,
	})
	dsID := uint(dataMap(t, dp)["id"].(float64))

	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/collections", 1, gin.H{
		"title": "关联数据集",
		"fields": []Field{
			{Key: "f_prod", Label: "产品名称", Type: FieldSelect, Dimension: true, DatasetID: dsID},
			{Key: "f_qty", Label: "数量", Type: FieldText},
		},
		"allow_edit": true, "require_review": false,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create collection: %d %s", w.Code, w.Body.String())
	}
	collID := uint(dataMap(t, parsed)["id"].(float64))

	// 取回表单：选项应已快照成 60 条
	_, gp := doJSON(t, r, http.MethodGet, "/api/collect/collections/"+itoa(collID), 1, nil)
	fields, _ := dataMap(t, gp)["fields"].([]interface{})
	if len(fields) == 0 {
		t.Fatal("表单字段为空")
	}
	f0, _ := fields[0].(map[string]interface{})
	opts, _ := f0["options"].([]interface{})
	if len(opts) != 60 {
		t.Fatalf("选项数 = %d，期望 60（数据集快照）", len(opts))
	}
	if f0["dataset_id"] == nil || uint(f0["dataset_id"].(float64)) != dsID {
		t.Fatalf("dataset_id 未保存：%v", f0["dataset_id"])
	}
}

// TestDatasetSnapshotIsNotReference 数据集后来改了，已建表单的选项不变（快照而非引用）。
func TestDatasetSnapshotIsNotReference(t *testing.T) {
	r, _ := newTestAPI(t)
	_, dp := doJSON(t, r, http.MethodPost, "/api/collect/datasets", 1, gin.H{
		"name": "小清单", "items": []string{"甲", "乙"},
	})
	dsID := uint(dataMap(t, dp)["id"].(float64))
	_, cp := doJSON(t, r, http.MethodPost, "/api/collect/collections", 1, gin.H{
		"title": "快照测试",
		"fields": []Field{
			{Key: "f_a", Label: "选项", Type: FieldSelect, DatasetID: dsID},
		},
		"allow_edit": true, "require_review": false,
	})
	collID := uint(dataMap(t, cp)["id"].(float64))

	// 数据集改成 3 条
	doJSON(t, r, http.MethodPut, "/api/collect/datasets/"+itoa(dsID), 1, gin.H{
		"items": []string{"甲", "乙", "丙"},
	})

	// 表单选项应仍是 2 条
	_, gp := doJSON(t, r, http.MethodGet, "/api/collect/collections/"+itoa(collID), 1, nil)
	fields, _ := dataMap(t, gp)["fields"].([]interface{})
	f0, _ := fields[0].(map[string]interface{})
	opts, _ := f0["options"].([]interface{})
	if len(opts) != 2 {
		t.Fatalf("选项数 = %d，期望 2（快照不应跟随数据集变化）", len(opts))
	}
}

// TestDatasetCrossUserIsolation 别人的数据集看不到、用不了。
func TestDatasetCrossUserIsolation(t *testing.T) {
	r, _ := newTestAPI(t)
	_, dp := doJSON(t, r, http.MethodPost, "/api/collect/datasets", 1, gin.H{
		"name": "用户1的清单", "items": []string{"x"},
	})
	dsID := uint(dataMap(t, dp)["id"].(float64))
	w, _ := doJSON(t, r, http.MethodGet, "/api/collect/datasets/"+itoa(dsID), 2, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("越权访问应 404，实际 %d", w.Code)
	}
}

// TestDatasetUsageCountNoFalseMatch 引用计数不能因字符串包含而误判。
//
// 曾经的实现用 `strings.Contains(fields, "\"dataset_id\":2")` 判断，
// dataset_id 为 2 时会误命中 20、21、213 等，导致引用数虚高。
func TestDatasetUsageCountNoFalseMatch(t *testing.T) {
	r, db := newTestAPI(t)

	// 造两个数据集：id 较小的那个与较大的那个
	_, dp1 := doJSON(t, r, http.MethodPost, "/api/collect/datasets", 1, gin.H{
		"name": "小号", "items": []string{"a"},
	})
	dsSmall := uint(dataMap(t, dp1)["id"].(float64))
	_, dp2 := doJSON(t, r, http.MethodPost, "/api/collect/datasets", 1, gin.H{
		"name": "大号", "items": []string{"b"},
	})
	dsLarge := uint(dataMap(t, dp2)["id"].(float64))

	// 只让表单引用「大号」
	w, _ := doJSON(t, r, http.MethodPost, "/api/collect/collections", 1, gin.H{
		"title": "只引用大号",
		"fields": []Field{
			{Key: "f_a", Label: "选项", Type: FieldSelect, DatasetID: dsLarge},
		},
		"allow_edit": true, "require_review": false,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}

	// 小号数据集的引用数必须是 0（不能被大号的 id 前缀误命中）
	if n := datasetUsageCount(db, 1, dsSmall); n != 0 {
		t.Fatalf("数据集 %d 未被引用，引用数应为 0，实际 %d", dsSmall, n)
	}
	// 大号应为 1
	if n := datasetUsageCount(db, 1, dsLarge); n != 1 {
		t.Fatalf("数据集 %d 被引用 1 次，实际 %d", dsLarge, n)
	}
}

// TestCollectionUsesDataset 直接测判定函数：精确比对、脏数据不误报。
func TestCollectionUsesDataset(t *testing.T) {
	cases := []struct {
		name     string
		json     string
		dataset  uint
		expected bool
	}{
		{"精确命中", `[{"key":"f_a","label":"A","type":"select","dataset_id":2}]`, 2, true},
		{"前缀不误命中", `[{"key":"f_a","label":"A","type":"select","dataset_id":20}]`, 2, false},
		{"无关联", `[{"key":"f_a","label":"A","type":"text"}]`, 2, false},
		{"空字段", ``, 2, false},
		{"脏数据", `not-json`, 2, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := collectionUsesDataset(c.json, c.dataset); got != c.expected {
				t.Fatalf("got %v, want %v", got, c.expected)
			}
		})
	}
}

// TestMigrateDatasetItemsIsIdempotent 迁移幂等：跑两次不会产生重复条目。
func TestMigrateDatasetItemsIsIdempotent(t *testing.T) {
	r, db := newTestAPI(t)
	_ = r

	// 直接造一条「旧格式」数据：条目只在 JSON 字段里，表里没有行
	d := Dataset{UserID: 1, Name: "旧数据", Items: `["甲","乙","丙"]`}
	if err := db.Create(&d).Error; err != nil {
		t.Fatalf("seed: %v", err)
	}
	if n := countDatasetItems(db, d.ID); n != 0 {
		t.Fatalf("迁移前表里应为 0 行，实际 %d", n)
	}

	// 第一次迁移：应搬 3 条
	n1, err := migrateDatasetItems(db)
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if n1 != 3 {
		t.Fatalf("首次迁移应搬 3 条，实际 %d", n1)
	}
	if n := countDatasetItems(db, d.ID); n != 3 {
		t.Fatalf("迁移后应有 3 行，实际 %d", n)
	}

	// 第二次迁移：应搬 0 条（已有行，跳过）
	n2, err := migrateDatasetItems(db)
	if err != nil {
		t.Fatalf("migrate 2: %v", err)
	}
	if n2 != 0 {
		t.Fatalf("重复迁移应搬 0 条，实际 %d", n2)
	}
	if n := countDatasetItems(db, d.ID); n != 3 {
		t.Fatalf("重复迁移后仍应 3 行，实际 %d", n)
	}

	// 顺序要保持
	vals := listDatasetItemValues(db, d.ID)
	if len(vals) != 3 || vals[0] != "甲" || vals[1] != "乙" || vals[2] != "丙" {
		t.Fatalf("迁移后顺序不对：%v", vals)
	}
}

// TestDatasetItemCRUD 单条增删改：不影响其他条目。
func TestDatasetItemCRUD(t *testing.T) {
	r, _ := newTestAPI(t)
	_, dp := doJSON(t, r, http.MethodPost, "/api/collect/datasets", 1, gin.H{
		"name": "清单", "items": []string{"A", "B", "C"},
	})
	dsID := uint(dataMap(t, dp)["id"].(float64))
	base := "/api/collect/datasets/" + itoa(dsID) + "/items"

	// 列表
	w, lp := doJSON(t, r, http.MethodGet, base, 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list items: %d %s", w.Code, w.Body.String())
	}
	if n := int(dataMap(t, lp)["total"].(float64)); n != 3 {
		t.Fatalf("total = %d，期望 3", n)
	}

	// 新增
	w, cp := doJSON(t, r, http.MethodPost, base, 1, gin.H{"value": "D"})
	if w.Code != http.StatusOK {
		t.Fatalf("create item: %d %s", w.Code, w.Body.String())
	}
	newID := uint(dataMap(t, cp)["id"].(float64))

	// 重复值应 409
	w, _ = doJSON(t, r, http.MethodPost, base, 1, gin.H{"value": "A"})
	if w.Code != http.StatusConflict {
		t.Fatalf("重复条目应 409，实际 %d", w.Code)
	}

	// 改单条：A → A2
	_, lp2 := doJSON(t, r, http.MethodGet, base, 1, nil)
	items, _ := dataMap(t, lp2)["items"].([]interface{})
	first, _ := items[0].(map[string]interface{})
	firstID := uint(first["id"].(float64))
	w, _ = doJSON(t, r, http.MethodPut, base+"/"+itoa(firstID), 1, gin.H{"value": "A2"})
	if w.Code != http.StatusOK {
		t.Fatalf("update item: %d %s", w.Code, w.Body.String())
	}

	// 删单条：删掉刚新增的 D
	w, dp2 := doJSON(t, r, http.MethodDelete, base+"/"+itoa(newID), 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("delete item: %d %s", w.Code, w.Body.String())
	}
	if n := int(dataMap(t, dp2)["total"].(float64)); n != 3 {
		t.Fatalf("删一条后应剩 3 条（原 3 + 新 1 - 删 1），实际 %d", n)
	}

	// 最终顺序：A2, B, C（改值不影响位置）
	_, lp3 := doJSON(t, r, http.MethodGet, base, 1, nil)
	final, _ := dataMap(t, lp3)["items"].([]interface{})
	got := make([]string, 0, len(final))
	for _, it := range final {
		m, _ := it.(map[string]interface{})
		got = append(got, m["value"].(string))
	}
	if len(got) != 3 || got[0] != "A2" || got[1] != "B" || got[2] != "C" {
		t.Fatalf("最终顺序应为 [A2 B C]，实际 %v", got)
	}
}

// TestDatasetUsageListsCollections 反查：能列出引用该数据集的表单与字段。
func TestDatasetUsageListsCollections(t *testing.T) {
	r, _ := newTestAPI(t)
	_, dp := doJSON(t, r, http.MethodPost, "/api/collect/datasets", 1, gin.H{
		"name": "清单", "items": []string{"x", "y"},
	})
	dsID := uint(dataMap(t, dp)["id"].(float64))

	doJSON(t, r, http.MethodPost, "/api/collect/collections", 1, gin.H{
		"title": "用了数据集",
		"fields": []Field{
			{Key: "f_a", Label: "产品名称", Type: FieldSelect, DatasetID: dsID},
		},
		"allow_edit": true, "require_review": false,
	})
	doJSON(t, r, http.MethodPost, "/api/collect/collections", 1, gin.H{
		"title":      "没用数据集",
		"fields":     []Field{{Key: "f_b", Label: "备注", Type: FieldText}},
		"allow_edit": true, "require_review": false,
	})

	w, up := doJSON(t, r, http.MethodGet, "/api/collect/datasets/"+itoa(dsID)+"/usage", 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("usage: %d %s", w.Code, w.Body.String())
	}
	if n := int(dataMap(t, up)["total"].(float64)); n != 1 {
		t.Fatalf("引用数应为 1，实际 %d", n)
	}
	rows, _ := dataMap(t, up)["items"].([]interface{})
	r0, _ := rows[0].(map[string]interface{})
	if r0["title"] != "用了数据集" {
		t.Fatalf("表单标题不对：%v", r0["title"])
	}
	if r0["field_label"] != "产品名称" {
		t.Fatalf("字段标签不对：%v", r0["field_label"])
	}
}

// TestDatasetNameRequired 名称必填。
func TestDatasetNameRequired(t *testing.T) {
	r, _ := newTestAPI(t)
	w, _ := doJSON(t, r, http.MethodPost, "/api/collect/datasets", 1, gin.H{
		"name": "  ", "items": []string{"a"},
	})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("空名称应 400，实际 %d", w.Code)
	}
}

var _ = strings.Contains
