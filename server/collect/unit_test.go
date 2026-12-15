package collect

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// dimensionFieldsForTest 造两个维度字段（产品、车间）+ 一个普通字段。
func dimensionFieldsForTest() []Field {
	return []Field{
		{Key: "f_prod", Label: "产品名称", Type: FieldText, Required: true, Dimension: true},
		{Key: "f_shop", Label: "车间", Type: FieldText, Dimension: true},
		{Key: "f_qty", Label: "今日产量", Type: FieldNumber, Required: true},
	}
}

// createDimensionCollection 建一个带维度字段的表单，返回表单数据。
func createDimensionCollection(t *testing.T, r *gin.Engine, user int, mutate func(gin.H)) map[string]interface{} {
	t.Helper()
	body := gin.H{
		"title":          "每日产量登记",
		"fields":         dimensionFieldsForTest(),
		"allow_edit":     true,
		"require_review": false,
	}
	if mutate != nil {
		mutate(body)
	}
	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/collections", user, body)
	if w.Code != http.StatusOK {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	return dataMap(t, parsed)
}

// TestUnitCodeGenerated 短码要生成、唯一、长度固定，且不含易混字符。
func TestUnitCodeGenerated(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		code, err := generateUnitCode()
		if err != nil {
			t.Fatalf("generate: %v", err)
		}
		if len(code) != unitCodeLen {
			t.Fatalf("code %q 长度 %d，期望 %d", code, len(code), unitCodeLen)
		}
		for _, bad := range []string{"0", "O", "1", "I", "l"} {
			if strings.Contains(code, bad) {
				t.Fatalf("短码 %q 含易混字符 %q", code, bad)
			}
		}
		if seen[code] {
			t.Fatalf("短码重复：%s", code)
		}
		seen[code] = true
	}
}

// TestCreateUnitAndScanView 建维度组合后，短码能反查出表单与预填值。
func TestCreateUnitAndScanView(t *testing.T) {
	r, _ := newTestAPI(t)
	coll := createDimensionCollection(t, r, 1, nil)
	id := uint(coll["id"].(float64))

	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/collections/"+itoa(id)+"/units", 1, gin.H{
		"values": gin.H{"f_prod": "产品A", "f_shop": "一车间"},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create unit: %d %s", w.Code, w.Body.String())
	}
	unit := dataMap(t, parsed)
	code, _ := unit["code"].(string)
	if len(code) != unitCodeLen {
		t.Fatalf("短码异常：%q", code)
	}
	if label, _ := unit["label"].(string); label != "产品A / 一车间" {
		t.Fatalf("组合标签 = %q", label)
	}

	// 短码公开视图：要带回预填值与锁定字段
	w2, parsed2 := doJSON(t, r, http.MethodGet, "/api/collect/scan/"+code, 0, nil)
	if w2.Code != http.StatusOK {
		t.Fatalf("scan view: %d %s", w2.Code, w2.Body.String())
	}
	view := dataMap(t, parsed2)
	if view["unit_label"] != "产品A / 一车间" {
		t.Fatalf("unit_label = %v", view["unit_label"])
	}
	prefill, _ := view["prefill"].(map[string]interface{})
	if prefill["f_prod"] != "产品A" || prefill["f_shop"] != "一车间" {
		t.Fatalf("预填值不对：%v", prefill)
	}
	locked, _ := view["locked_fields"].([]interface{})
	if len(locked) != 2 {
		t.Fatalf("锁定字段数 = %d，期望 2：%v", len(locked), locked)
	}
}

// TestUnitLockOnScanOff 关掉锁定后该字段不进锁定列表。
func TestUnitLockOnScanOff(t *testing.T) {
	r, _ := newTestAPI(t)
	fields := []Field{
		{Key: "f_prod", Label: "产品名称", Type: FieldText, Dimension: true},
		{Key: "f_shop", Label: "车间", Type: FieldText, Dimension: true, LockOnScan: boolPtr(false)},
	}
	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/collections", 1, gin.H{
		"title": "锁定测试", "fields": fields, "allow_edit": true, "require_review": false,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	id := uint(dataMap(t, parsed)["id"].(float64))
	_, p2 := doJSON(t, r, http.MethodPost, "/api/collect/collections/"+itoa(id)+"/units", 1, gin.H{
		"values": gin.H{"f_prod": "产品B", "f_shop": "二车间"},
	})
	code, _ := dataMap(t, p2)["code"].(string)
	_, p3 := doJSON(t, r, http.MethodGet, "/api/collect/scan/"+code, 0, nil)
	locked, _ := dataMap(t, p3)["locked_fields"].([]interface{})
	if len(locked) != 1 {
		t.Fatalf("锁定字段 = %v，期望只有 f_prod", locked)
	}
	if locked[0] != "f_prod" {
		t.Fatalf("锁定的应是 f_prod，实际 %v", locked[0])
	}
}

// TestUnitImport 批量导入：首行表头跳过、重复跳过、空行忽略。
func TestUnitImport(t *testing.T) {
	r, _ := newTestAPI(t)
	coll := createDimensionCollection(t, r, 1, nil)
	id := uint(coll["id"].(float64))
	text := "产品名称\t车间\n产品A\t一车间\n产品B\t一车间\n产品A\t一车间\n\n# 注释行\n产品C\t二车间"
	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/collections/"+itoa(id)+"/units/import", 1, gin.H{"text": text})
	if w.Code != http.StatusOK {
		t.Fatalf("import: %d %s", w.Code, w.Body.String())
	}
	res := dataMap(t, parsed)
	created := int(res["created"].(float64))
	skipped := int(res["skipped"].(float64))
	if created != 3 {
		t.Fatalf("created = %d，期望 3（表头/空行/注释不算，重复跳过）", created)
	}
	if skipped != 1 {
		t.Fatalf("skipped = %d，期望 1（产品A/一车间 重复）", skipped)
	}
	// 再导一次应该全部跳过
	_, p2 := doJSON(t, r, http.MethodPost, "/api/collect/collections/"+itoa(id)+"/units/import", 1, gin.H{"text": text})
	res2 := dataMap(t, p2)
	if int(res2["created"].(float64)) != 0 || int(res2["skipped"].(float64)) != 4 {
		t.Fatalf("重复导入应全跳过，实际 created=%v skipped=%v", res2["created"], res2["skipped"])
	}
}

// TestUnitSubmitAndDedupByUnit 扫码提交按维度组合独立判重：
// 产品A 交过之后，产品B 仍可交；产品A 再交被拒。
func TestUnitSubmitAndDedupByUnit(t *testing.T) {
	r, _ := newTestAPI(t)
	coll := createDimensionCollection(t, r, 1, func(b gin.H) {
		b["dedup_field"] = "f_qty"
		b["dedup_strategy"] = DedupReject
		b["dedup_scope"] = DedupScopeUnit
	})
	id := uint(coll["id"].(float64))

	codeA := createUnitCode(t, r, id, "产品A", "一车间")
	codeB := createUnitCode(t, r, id, "产品B", "一车间")

	submit := func(code string, qty float64) *httptestRecorder {
		w, _ := doJSON(t, r, http.MethodPost, "/api/collect/scan/"+code, 0, gin.H{
			"values": gin.H{"f_prod": "产品A", "f_shop": "一车间", "f_qty": qty},
		})
		return &httptestRecorder{code: w.Code}
	}

	if got := submit(codeA, 100); got.code != http.StatusOK {
		t.Fatalf("产品A 首次提交应成功，实际 %d", got.code)
	}
	// 不同维度组合、相同判重值：应放行
	if got := submit(codeB, 100); got.code != http.StatusOK {
		t.Fatalf("产品B 相同产量应放行（按组合判重），实际 %d", got.code)
	}
	// 同组合同判重值：应拒绝
	if got := submit(codeA, 100); got.code != http.StatusConflict {
		t.Fatalf("产品A 重复应 409，实际 %d", got.code)
	}
}

type httptestRecorder struct{ code int }

func createUnitCode(t *testing.T, r *gin.Engine, collID uint, prod, shop string) string {
	t.Helper()
	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/collections/"+itoa(collID)+"/units", 1, gin.H{
		"values": gin.H{"f_prod": prod, "f_shop": shop},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create unit: %d %s", w.Code, w.Body.String())
	}
	return dataMap(t, parsed)["code"].(string)
}

// TestUnitLockedValueForced 锁定字段以维度组合为准，前端传别的值会被覆盖。
func TestUnitLockedValueForced(t *testing.T) {
	r, db := newTestAPI(t)
	coll := createDimensionCollection(t, r, 1, nil)
	id := uint(coll["id"].(float64))
	code := createUnitCode(t, r, id, "产品A", "一车间")

	// 前端故意把产品名传成产品B
	w, _ := doJSON(t, r, http.MethodPost, "/api/collect/scan/"+code, 0, gin.H{
		"values": gin.H{"f_prod": "产品B", "f_shop": "二车间", "f_qty": 5},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("submit: %d %s", w.Code, w.Body.String())
	}
	var resp Response
	if err := db.Order("id DESC").First(&resp).Error; err != nil {
		t.Fatalf("load response: %v", err)
	}
	vals := decodeValues(resp.Values)
	if vals["f_prod"] != "产品A" {
		t.Fatalf("锁定字段应被强制为产品A，实际 %v", vals["f_prod"])
	}
	if resp.UnitID == 0 {
		t.Fatal("扫码提交应记录 unit_id")
	}
}

// TestUnitDisabled 停用后扫码被拒。
func TestUnitDisabled(t *testing.T) {
	r, _ := newTestAPI(t)
	coll := createDimensionCollection(t, r, 1, nil)
	id := uint(coll["id"].(float64))
	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/collections/"+itoa(id)+"/units", 1, gin.H{
		"values": gin.H{"f_prod": "产品A", "f_shop": "一车间"},
	})
	unit := dataMap(t, parsed)
	code, _ := unit["code"].(string)
	uid := uint(unit["id"].(float64))
	if w.Code != http.StatusOK {
		t.Fatalf("create: %d", w.Code)
	}
	w2, _ := doJSON(t, r, http.MethodPut, "/api/collect/collections/"+itoa(id)+"/units/"+itoa(uid), 1, gin.H{"status": UnitStatusDisabled})
	if w2.Code != http.StatusOK {
		t.Fatalf("disable: %d %s", w2.Code, w2.Body.String())
	}
	w3, _ := doJSON(t, r, http.MethodGet, "/api/collect/scan/"+code, 0, nil)
	if w3.Code != http.StatusForbidden {
		t.Fatalf("停用后应 403，实际 %d", w3.Code)
	}
}

// TestUnitDuplicateRejected 同一维度组合不能重复建档。
func TestUnitDuplicateRejected(t *testing.T) {
	r, _ := newTestAPI(t)
	coll := createDimensionCollection(t, r, 1, nil)
	id := uint(coll["id"].(float64))
	createUnitCode(t, r, id, "产品A", "一车间")
	w, _ := doJSON(t, r, http.MethodPost, "/api/collect/collections/"+itoa(id)+"/units", 1, gin.H{
		"values": gin.H{"f_prod": "产品A", "f_shop": "一车间"},
	})
	if w.Code != http.StatusConflict {
		t.Fatalf("重复组合应 409，实际 %d %s", w.Code, w.Body.String())
	}
}

// TestUnitSelectDimensionMustMatchOptions 单选维度字段的取值必须落在选项内。
//
// 否则二维码扫开后下拉框里找不到这个值，页面显示空白，用户既看不到也选不了。
func TestUnitSelectDimensionMustMatchOptions(t *testing.T) {
	r, _ := newTestAPI(t)
	fields := []Field{
		{Key: "f_prod", Label: "产品名称", Type: FieldSelect, Dimension: true,
			Options: []string{"手机", "电脑", "笔记本"}},
		{Key: "f_qty", Label: "数量", Type: FieldText},
	}
	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/collections", 1, gin.H{
		"title": "单选维度", "fields": fields, "allow_edit": true, "require_review": false,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	id := uint(dataMap(t, parsed)["id"].(float64))

	// 不在选项内：应拒绝，并提示可选值
	w2, p2 := doJSON(t, r, http.MethodPost, "/api/collect/collections/"+itoa(id)+"/units", 1, gin.H{
		"values": gin.H{"f_prod": "小米"},
	})
	if w2.Code != http.StatusBadRequest {
		t.Fatalf("不在选项内应 400，实际 %d %s", w2.Code, w2.Body.String())
	}
	msg, _ := p2["message"].(string)
	if !strings.Contains(msg, "选项") {
		t.Fatalf("错误信息应说明选项，实际：%s", msg)
	}

	// 在选项内：应成功
	w3, _ := doJSON(t, r, http.MethodPost, "/api/collect/collections/"+itoa(id)+"/units", 1, gin.H{
		"values": gin.H{"f_prod": "手机"},
	})
	if w3.Code != http.StatusOK {
		t.Fatalf("合法选项应成功，实际 %d %s", w3.Code, w3.Body.String())
	}
}

// TestCartesian 笛卡尔积展开：单组、两组、空组。
func TestCartesian(t *testing.T) {
	t.Run("单组", func(t *testing.T) {
		got := cartesian([][]string{{"a", "b"}})
		if len(got) != 2 || got[0][0] != "a" || got[1][0] != "b" {
			t.Fatalf("单组展开错误：%v", got)
		}
	})
	t.Run("两组", func(t *testing.T) {
		got := cartesian([][]string{{"a", "b"}, {"1", "2"}})
		if len(got) != 4 {
			t.Fatalf("两组应有 4 项，实际 %d：%v", len(got), got)
		}
		want := []string{"a1", "a2", "b1", "b2"}
		for i, w := range want {
			if got[i][0]+got[i][1] != w {
				t.Fatalf("第 %d 项 = %v，期望 %s", i, got[i], w)
			}
		}
	})
	t.Run("空", func(t *testing.T) {
		if got := cartesian(nil); got != nil {
			t.Fatalf("空输入应返回 nil，实际 %v", got)
		}
	})
}

// TestGenerateUnitsFromDataset 从数据集一键生成维度组合。
func TestGenerateUnitsFromDataset(t *testing.T) {
	r, _ := newTestAPI(t)

	// 造一个 5 条的数据集
	_, dp := doJSON(t, r, http.MethodPost, "/api/collect/datasets", 1, gin.H{
		"name": "产品", "items": []string{"P1", "P2", "P3", "P4", "P5"},
	})
	dsID := uint(dataMap(t, dp)["id"].(float64))

	// 建一个单维度表单，字段关联该数据集
	_, cp := doJSON(t, r, http.MethodPost, "/api/collect/collections", 1, gin.H{
		"title": "产量登记",
		"fields": []Field{
			{Key: "f_prod", Label: "产品名称", Type: FieldSelect, Dimension: true, DatasetID: dsID},
			{Key: "f_qty", Label: "数量", Type: FieldText},
		},
		"allow_edit": true, "require_review": false,
	})
	collID := uint(dataMap(t, cp)["id"].(float64))

	// 生成
	w, gp := doJSON(t, r, http.MethodPost, "/api/collect/collections/"+itoa(collID)+"/units/generate", 1, gin.H{
		"fields": []string{"f_prod"}, "dataset_ids": []uint{dsID},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("generate: %d %s", w.Code, w.Body.String())
	}
	res := dataMap(t, gp)
	if n := int(res["created"].(float64)); n != 5 {
		t.Fatalf("created = %d，期望 5", n)
	}
	if n := int(res["total"].(float64)); n != 5 {
		t.Fatalf("total = %d，期望 5", n)
	}

	// 再生成一次：应全部跳过
	_, gp2 := doJSON(t, r, http.MethodPost, "/api/collect/collections/"+itoa(collID)+"/units/generate", 1, gin.H{
		"fields": []string{"f_prod"}, "dataset_ids": []uint{dsID},
	})
	res2 := dataMap(t, gp2)
	if n := int(res2["created"].(float64)); n != 0 {
		t.Fatalf("重复生成 created 应为 0，实际 %d", n)
	}
	if n := int(res2["skipped"].(float64)); n != 5 {
		t.Fatalf("重复生成 skipped 应为 5，实际 %d", n)
	}
}

// TestGenerateUnitsCrossProduct 两个维度各绑数据集，生成笛卡尔积。
func TestGenerateUnitsCrossProduct(t *testing.T) {
	r, _ := newTestAPI(t)
	_, d1 := doJSON(t, r, http.MethodPost, "/api/collect/datasets", 1, gin.H{
		"name": "产品", "items": []string{"P1", "P2"},
	})
	ds1 := uint(dataMap(t, d1)["id"].(float64))
	_, d2 := doJSON(t, r, http.MethodPost, "/api/collect/datasets", 1, gin.H{
		"name": "车间", "items": []string{"甲", "乙", "丙"},
	})
	ds2 := uint(dataMap(t, d2)["id"].(float64))

	_, cp := doJSON(t, r, http.MethodPost, "/api/collect/collections", 1, gin.H{
		"title": "多维度",
		"fields": []Field{
			{Key: "f_prod", Label: "产品", Type: FieldSelect, Dimension: true, DatasetID: ds1},
			{Key: "f_shop", Label: "车间", Type: FieldSelect, Dimension: true, DatasetID: ds2},
		},
		"allow_edit": true, "require_review": false,
	})
	collID := uint(dataMap(t, cp)["id"].(float64))

	w, gp := doJSON(t, r, http.MethodPost, "/api/collect/collections/"+itoa(collID)+"/units/generate", 1, gin.H{
		"fields": []string{"f_prod", "f_shop"}, "dataset_ids": []uint{ds1, ds2},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("generate: %d %s", w.Code, w.Body.String())
	}
	if n := int(dataMap(t, gp)["created"].(float64)); n != 6 {
		t.Fatalf("2×3 应生成 6 个组合，实际 %d", n)
	}
}

// TestGenerateRejectsNonDimensionField 非维度字段不能参与生成。
func TestGenerateRejectsNonDimensionField(t *testing.T) {
	r, _ := newTestAPI(t)
	_, d := doJSON(t, r, http.MethodPost, "/api/collect/datasets", 1, gin.H{
		"name": "清单", "items": []string{"a"},
	})
	dsID := uint(dataMap(t, d)["id"].(float64))
	_, cp := doJSON(t, r, http.MethodPost, "/api/collect/collections", 1, gin.H{
		"title": "测试",
		"fields": []Field{
			{Key: "f_a", Label: "维度", Type: FieldSelect, Dimension: true, Options: []string{"x"}},
			{Key: "f_b", Label: "非维度", Type: FieldText},
		},
		"allow_edit": true, "require_review": false,
	})
	collID := uint(dataMap(t, cp)["id"].(float64))
	w, _ := doJSON(t, r, http.MethodPost, "/api/collect/collections/"+itoa(collID)+"/units/generate", 1, gin.H{
		"fields": []string{"f_b"}, "dataset_ids": []uint{dsID},
	})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("非维度字段应 400，实际 %d %s", w.Code, w.Body.String())
	}
}

// TestUnitRequiresDimensionField 没标维度字段时建组合应报错。
func TestUnitRequiresDimensionField(t *testing.T) {
	r, _ := newTestAPI(t)
	w, parsed := doJSON(t, r, http.MethodPost, "/api/collect/collections", 1, gin.H{
		"title": "无维度", "fields": sampleFields(), "allow_edit": true,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	id := uint(dataMap(t, parsed)["id"].(float64))
	w2, _ := doJSON(t, r, http.MethodPost, "/api/collect/collections/"+itoa(id)+"/units", 1, gin.H{
		"values": gin.H{"f_name": "x"},
	})
	if w2.Code != http.StatusBadRequest {
		t.Fatalf("无维度字段应 400，实际 %d %s", w2.Code, w2.Body.String())
	}
}
