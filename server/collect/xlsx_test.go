package collect

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"mime"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestBuildRecordsXLSXStructureAndInlineStrings(t *testing.T) {
	_, db := newTestAPI(t)
	fields, _ := json.Marshal([]Field{{Key: "f_name", Label: "姓名", Type: FieldText}})
	coll := Collection{UserID: 1, Token: newShareToken(), Title: "中文搜集", Fields: string(fields), Status: StatusOpen}
	if err := db.Create(&coll).Error; err != nil {
		t.Fatalf("create collection: %v", err)
	}
	resp := Response{
		CollectionID: coll.ID,
		Values:       `{"f_name":"=SUM(A1:A2)"}`,
		EditCode:     "ABC12345",
		SubmitterIP:  "127.0.0.1",
		Status:       RecordStatusInvalid,
		ReviewNote:   "请补充材料",
		SubmittedAt:  time.Now(),
	}
	if err := db.Create(&resp).Error; err != nil {
		t.Fatalf("create response: %v", err)
	}
	rows, err := findRecordRows(db, 1, recordFilters{}, "responses.submitted_at ASC, responses.id ASC", 0, 0)
	if err != nil {
		t.Fatalf("load rows: %v", err)
	}
	data, err := buildRecordsXLSX(db, 1, recordFilters{}, rows, time.Now())
	if err != nil {
		t.Fatalf("build xlsx: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open xlsx zip: %v", err)
	}
	files := map[string][]byte{}
	for _, file := range zr.File {
		reader, err := file.Open()
		if err != nil {
			t.Fatalf("read zip entry %s: %v", file.Name, err)
		}
		content, err := io.ReadAll(reader)
		reader.Close()
		if err != nil {
			t.Fatalf("read zip entry %s: %v", file.Name, err)
		}
		files[file.Name] = content
	}
	for _, name := range []string{"[Content_Types].xml", "xl/workbook.xml", "xl/worksheets/sheet1.xml", "xl/worksheets/sheet2.xml"} {
		if _, ok := files[name]; !ok {
			t.Fatalf("xlsx missing %s", name)
		}
	}
	workbook := string(files["xl/workbook.xml"])
	if !strings.Contains(workbook, `name="汇总"`) || !strings.Contains(workbook, `name="中文搜集"`) {
		t.Fatalf("workbook sheets mismatch: %s", workbook)
	}
	summary := string(files["xl/worksheets/sheet1.xml"])
	for _, want := range []string{"搜集名称", "记录数", "待审", "有效", "无效", "中文搜集"} {
		if !strings.Contains(summary, want) {
			t.Fatalf("summary missing %q: %s", want, summary)
		}
	}
	detail := string(files["xl/worksheets/sheet2.xml"])
	for _, want := range []string{"序号", "记录ID", "状态", "提交时间", "审核说明", "修改码", "来源IP", "姓名", "请补充材料", "=SUM(A1:A2)", `t="inlineStr"`} {
		if !strings.Contains(detail, want) {
			t.Fatalf("detail sheet missing %q: %s", want, detail)
		}
	}
	if strings.Contains(detail, "<f>") {
		t.Fatalf("formula injection produced formula element: %s", detail)
	}
	var worksheet struct {
		XMLName xml.Name `xml:"worksheet"`
	}
	if err := xml.Unmarshal(files["xl/worksheets/sheet2.xml"], &worksheet); err != nil {
		t.Fatalf("invalid worksheet xml: %v", err)
	}
}

func TestRecordExportXLSXContentDispositionAndMonth(t *testing.T) {
	r, db := newTestAPI(t)
	fields, _ := json.Marshal([]Field{{Key: "f_name", Label: "姓名", Type: FieldText}})
	coll := Collection{UserID: 1, Token: newShareToken(), Title: "月份搜集", Fields: string(fields), Status: StatusOpen}
	db.Create(&coll)
	now := time.Now()
	db.Create(&Response{CollectionID: coll.ID, Values: `{"f_name":"本月"}`, EditCode: newEditCode(), Status: RecordStatusPending, SubmittedAt: now})
	db.Create(&Response{CollectionID: coll.ID, Values: `{"f_name":"上月"}`, EditCode: newEditCode(), Status: RecordStatusPending, SubmittedAt: now.AddDate(0, -1, 0)})

	w, _ := doJSON(t, r, http.MethodGet, "/api/collect/records/export?format=xlsx&month="+now.Format("2006-01"), 1, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("xlsx export: %d %s", w.Code, w.Body.String())
	}
	mediaType, params, err := mime.ParseMediaType(w.Header().Get("Content-Disposition"))
	if err != nil || mediaType != "attachment" || !strings.Contains(params["filename"], "搜集记录") || !strings.HasSuffix(params["filename"], ".xlsx") {
		t.Fatalf("content disposition = %q %v %v", w.Header().Get("Content-Disposition"), params, err)
	}
	zr, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatalf("open exported xlsx: %v", err)
	}
	var detail []byte
	for _, file := range zr.File {
		if file.Name == "xl/worksheets/sheet2.xml" {
			reader, _ := file.Open()
			detail, _ = io.ReadAll(reader)
			reader.Close()
		}
	}
	if !strings.Contains(string(detail), "本月") || strings.Contains(string(detail), "上月") {
		t.Fatalf("month filter mismatch: %s", detail)
	}
}
