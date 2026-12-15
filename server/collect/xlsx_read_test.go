package collect

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestReadXlsxRows 用程序生成的 xlsx 验证读取：共享字符串、数字、空单元格。
//
// 这个测试很关键：xlsx 是 ZIP+XML，字段名大小写、命名空间、
// 共享字符串索引任何一处搞错都会读成空，必须用真实文件验证。
func TestReadXlsxRows(t *testing.T) {
	// 用写入端生成一份 xlsx，再读回来——两边共用同一套 XML 结构，
	// 同时也能发现写入与读取的不一致。
	sheets := []xlsxSheet{{
		Name: "Sheet1",
		Rows: [][]interface{}{
			{"产品名称", "备注"},
			{"产品A", "第一个"},
			{"产品B", ""},
			{"产品C", "第三个"},
		},
	}}
	data, err := buildXLSX(sheets)
	if err != nil {
		t.Fatalf("build xlsx: %v", err)
	}
	rows, err := ReadXlsxRows(data)
	if err != nil {
		t.Fatalf("read xlsx: %v", err)
	}
	if len(rows) != 4 {
		t.Fatalf("应读出 4 行，实际 %d：%v", len(rows), rows)
	}
	if rows[0][0] != "产品名称" || rows[0][1] != "备注" {
		t.Fatalf("表头不对：%v", rows[0])
	}
	if rows[1][0] != "产品A" || rows[1][1] != "第一个" {
		t.Fatalf("第 2 行不对：%v", rows[1])
	}
	if rows[3][0] != "产品C" {
		t.Fatalf("第 4 行不对：%v", rows[3])
	}
}

// TestReadXlsxNumbers 数字单元格不能被转成浮点导致变形。
func TestReadXlsxNumbers(t *testing.T) {
	sheets := []xlsxSheet{{
		Name: "S",
		Rows: [][]interface{}{{"编号", "数量"}, {1001, 100}, {1002, 25.5}},
	}}
	data, err := buildXLSX(sheets)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	rows, err := ReadXlsxRows(data)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if rows[1][0] != "1001" {
		t.Fatalf("整数应原样读出，实际 %q", rows[1][0])
	}
	if rows[1][1] != "100" {
		t.Fatalf("100 不应变成 100.000000，实际 %q", rows[1][1])
	}
	if rows[2][1] != "25.5" {
		t.Fatalf("小数读取错误：%q", rows[2][1])
	}
}

// TestReadXlsxRejectsGarbage 非 xlsx 内容要报错而不是崩溃。
func TestReadXlsxRejectsGarbage(t *testing.T) {
	if _, err := ReadXlsxRows([]byte("this is not a zip file")); err == nil {
		t.Fatal("非 zip 内容应报错")
	}
}

// TestParseImportFile 按扩展名与内容分派。
func TestParseImportFile(t *testing.T) {
	t.Run("CSV 逗号", func(t *testing.T) {
		rows, err := parseImportFile("a.csv", []byte("名称,备注\n产品A,x\n产品B,y"))
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if len(rows) != 3 || rows[1][0] != "产品A" {
			t.Fatalf("CSV 解析不对：%v", rows)
		}
	})
	t.Run("制表符", func(t *testing.T) {
		rows, err := parseImportFile("a.txt", []byte("产品A\t一车间\n产品B\t二车间"))
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if len(rows) != 2 || rows[0][1] != "一车间" {
			t.Fatalf("制表符解析不对：%v", rows)
		}
	})
	t.Run("旧版 xls 明确拒绝", func(t *testing.T) {
		_, err := parseImportFile("a.xls", []byte("x"))
		if err == nil || !strings.Contains(err.Error(), "xls") {
			t.Fatalf("应提示另存为 xlsx，实际：%v", err)
		}
	})
	t.Run("无扩展名按 zip 头嗅探", func(t *testing.T) {
		data, _ := buildXLSX([]xlsxSheet{{Name: "S", Rows: [][]interface{}{{"甲"}}}})
		rows, err := parseImportFile("noext", data)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if len(rows) != 1 || rows[0][0] != "甲" {
			t.Fatalf("嗅探失败：%v", rows)
		}
	})
}

// TestImportDatasetFromFile 端到端：上传 xlsx → preview → 按列导入。
func TestImportDatasetFromFile(t *testing.T) {
	r, _ := newTestAPI(t)
	_, dp := doJSON(t, r, http.MethodPost, "/api/collect/datasets", 1, gin.H{
		"name": "Excel 导入",
	})
	dsID := uint(dataMap(t, dp)["id"].(float64))

	// 造一个两列的 xlsx：第 1 列是产品名，第 2 列是备注
	xlsxData, err := buildXLSX([]xlsxSheet{{
		Name: "Sheet1",
		Rows: [][]interface{}{
			{"产品名称", "备注"},
			{"甲产品", "a"},
			{"乙产品", "b"},
			{"丙产品", "c"},
		},
	}})
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	// ① preview
	prevBody, prevCT := multipartBody(t, map[string]string{}, "file", "产品.xlsx", xlsxData)
	w := doMultipart(t, r, "/api/collect/datasets/"+itoa(dsID)+"/import/preview", prevBody, prevCT)
	if w.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", w.Code, w.Body.String())
	}
	var prevParsed map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &prevParsed)
	prev := prevParsed["data"].(map[string]interface{})
	if n := int(prev["total_rows"].(float64)); n != 4 {
		t.Fatalf("total_rows = %d，期望 4", n)
	}
	if n := int(prev["columns"].(float64)); n != 2 {
		t.Fatalf("columns = %d，期望 2", n)
	}
	if prev["has_header"] != true {
		t.Fatalf("应识别出表头，实际 %v", prev["has_header"])
	}

	// ② 按第 0 列导入，跳过表头
	impBody, impCT := multipartBody(t, map[string]string{
		"column": "0", "skip_header": "true", "mode": "append",
	}, "file", "产品.xlsx", xlsxData)
	w2 := doMultipart(t, r, "/api/collect/datasets/"+itoa(dsID)+"/import/file", impBody, impCT)
	if w2.Code != http.StatusOK {
		t.Fatalf("import: %d %s", w2.Code, w2.Body.String())
	}
	var impParsed map[string]interface{}
	_ = json.Unmarshal(w2.Body.Bytes(), &impParsed)
	imp := impParsed["data"].(map[string]interface{})
	if n := int(imp["added"].(float64)); n != 3 {
		t.Fatalf("added = %d，期望 3（跳过表头）", n)
	}

	// ③ 核对真的写进了表，且取的是第 0 列
	_, lp := doJSON(t, r, http.MethodGet, "/api/collect/datasets/"+itoa(dsID)+"/items", 1, nil)
	items, _ := dataMap(t, lp)["items"].([]interface{})
	got := make([]string, 0, len(items))
	for _, it := range items {
		m, _ := it.(map[string]interface{})
		got = append(got, m["value"].(string))
	}
	if len(got) != 3 || got[0] != "甲产品" || got[1] != "乙产品" || got[2] != "丙产品" {
		t.Fatalf("导入内容不对：%v", got)
	}
}

// ---- 测试辅助 ----

func multipartBody(t *testing.T, fields map[string]string, fileField, fileName string, fileData []byte) (*bytes.Buffer, string) {
	t.Helper()
	body := &bytes.Buffer{}
	w := multipart.NewWriter(body)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	fw, err := w.CreateFormFile(fileField, fileName)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := fw.Write(fileData); err != nil {
		t.Fatalf("write file: %v", err)
	}
	_ = w.Close()
	return body, w.FormDataContentType()
}

func doMultipart(t *testing.T, r *gin.Engine, path string, body *bytes.Buffer, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-Test-User", "1")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}
