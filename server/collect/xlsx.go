package collect

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
)

type xlsxSheet struct {
	Name string
	Rows [][]interface{}
}

type recordXlsxCollection struct {
	ID     uint
	Title  string
	Fields []Field
}

func buildRecordsXLSX(db *gorm.DB, userID uint, filters recordFilters, rows []recordRow, now time.Time) ([]byte, error) {
	var collections []Collection
	query := db.Model(&Collection{}).Where("user_id = ?", userID)
	if filters.CollectionID != 0 {
		query = query.Where("id = ?", filters.CollectionID)
	}
	if err := query.Order("id ASC").Find(&collections).Error; err != nil {
		return nil, err
	}

	byCollection := make(map[uint][]recordRow)
	for i := range rows {
		byCollection[rows[i].CollectionID] = append(byCollection[rows[i].CollectionID], rows[i])
	}

	summary := xlsxSheet{Name: "汇总", Rows: [][]interface{}{
		{"搜集名称", "记录数", "待审", "有效", "无效"},
	}}
	sheets := []xlsxSheet{summary}
	usedNames := map[string]bool{"汇总": true}

	for _, coll := range collections {
		fields, err := ParseFields(coll.Fields)
		if err != nil {
			return nil, err
		}
		collRows := byCollection[coll.ID]
		counts := map[string]int{}
		for i := range collRows {
			counts[normalizeRecordStatus(collRows[i].Status)]++
		}
		sheets[0].Rows = append(sheets[0].Rows, []interface{}{
			coll.Title,
			len(collRows),
			counts[RecordStatusPending],
			counts[RecordStatusValid],
			counts[RecordStatusInvalid],
		})

		header := []interface{}{"序号", "记录ID", "状态", "提交时间", "审核说明", "修改码", "来源IP"}
		for _, field := range fields {
			header = append(header, field.Label)
		}
		detail := xlsxSheet{Name: uniqueSheetName(coll.Title, usedNames), Rows: [][]interface{}{header}}
		for i := range collRows {
			row := collRows[i]
			values := decodeValues(row.Values)
			cells := []interface{}{
				i + 1,
				row.ID,
				recordStatusLabel(row.Status),
				row.SubmittedAt.Local().Format("2006-01-02 15:04:05"),
				row.ReviewNote,
				row.EditCode,
				row.SubmitterIP,
			}
			for _, field := range fields {
				cells = append(cells, formatCellValue(field, values[field.Key]))
			}
			detail.Rows = append(detail.Rows, cells)
		}
		sheets = append(sheets, detail)
	}

	return buildXLSX(sheets)
}

func uniqueSheetName(title string, used map[string]bool) string {
	name := strings.TrimSpace(title)
	if name == "" {
		name = "搜集"
	}
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune("[]:*?/\\", r) {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, " ")
	if name == "" {
		name = "搜集"
	}
	if utf8.RuneCountInString(name) > 31 {
		name = string([]rune(name)[:31])
	}
	base := name
	for i := 2; used[strings.ToLower(name)]; i++ {
		suffix := fmt.Sprintf("_%d", i)
		trim := 31 - utf8.RuneCountInString(suffix)
		if trim < 1 {
			trim = 1
		}
		prefix := string([]rune(base)[:min(trim, utf8.RuneCountInString(base))])
		name = prefix + suffix
	}
	used[strings.ToLower(name)] = true
	return name
}

func buildXLSX(sheets []xlsxSheet) ([]byte, error) {
	if len(sheets) == 0 {
		sheets = []xlsxSheet{{Name: "汇总"}}
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	contentTypes := buildContentTypes(len(sheets))
	rootRels := buildRootRels()
	workbook := buildWorkbook(sheets)
	workbookRels := buildWorkbookRels(len(sheets))
	styles := buildStyles()
	core := buildCoreProps()
	app := buildAppProps(len(sheets))

	write := func(name string, data []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	if err := write("[Content_Types].xml", contentTypes); err != nil {
		return nil, err
	}
	if err := write("_rels/.rels", rootRels); err != nil {
		return nil, err
	}
	if err := write("xl/workbook.xml", workbook); err != nil {
		return nil, err
	}
	if err := write("xl/_rels/workbook.xml.rels", workbookRels); err != nil {
		return nil, err
	}
	if err := write("xl/styles.xml", styles); err != nil {
		return nil, err
	}
	if err := write("docProps/core.xml", core); err != nil {
		return nil, err
	}
	if err := write("docProps/app.xml", app); err != nil {
		return nil, err
	}
	for i := range sheets {
		sheet, err := buildWorksheet(sheets[i])
		if err != nil {
			return nil, err
		}
		if err := write(fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1), sheet); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func buildContentTypes(sheetCount int) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	b.WriteString(`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`)
	b.WriteString(`<Default Extension="xml" ContentType="application/xml"/>`)
	b.WriteString(`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`)
	b.WriteString(`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`)
	b.WriteString(`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>`)
	b.WriteString(`<Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/>`)
	for i := 1; i <= sheetCount; i++ {
		fmt.Fprintf(&b, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, i)
	}
	b.WriteString(`</Types>`)
	return []byte(b.String())
}

func buildRootRels() []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
		`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>` +
		`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties" Target="docProps/app.xml"/>` +
		`</Relationships>`)
}

func buildWorkbook(sheets []xlsxSheet) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>`)
	for i, sheet := range sheets {
		fmt.Fprintf(&b, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, xmlEscape(sheet.Name), i+1, i+1)
	}
	fmt.Fprintf(&b, `</sheets></workbook>`)
	return []byte(b.String())
}

func buildWorkbookRels(sheetCount int) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i := 1; i <= sheetCount; i++ {
		fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, i, i)
	}
	fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`, sheetCount+1)
	b.WriteString(`</Relationships>`)
	return []byte(b.String())
}

func buildStyles() []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
		`<fonts count="1"><font><sz val="11"/><name val="Calibri"/></font></fonts>` +
		`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
		`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
		`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
		`<cellXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/></cellXfs>` +
		`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>` +
		`</styleSheet>`)
}

func buildCoreProps() []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><dc:creator>搜集通</dc:creator><cp:lastModifiedBy>搜集通</cp:lastModifiedBy></cp:coreProperties>`)
}

func buildAppProps(sheetCount int) []byte {
	return []byte(fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
		`<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties" xmlns:vt="http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes"><Application>搜集通</Application><TitlesOfParts><vt:vector size="%d" baseType="lpstr">`, sheetCount) +
		strings.Repeat(`<vt:lpstr>Worksheet</vt:lpstr>`, sheetCount) +
		`</vt:vector></TitlesOfParts></Properties>`)
}

func buildWorksheet(sheet xlsxSheet) ([]byte, error) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	for r, row := range sheet.Rows {
		fmt.Fprintf(&b, `<row r="%d">`, r+1)
		for c, value := range row {
			ref := columnName(c+1) + strconv.Itoa(r+1)
			cell, err := buildCell(ref, value)
			if err != nil {
				return nil, err
			}
			b.WriteString(cell)
		}
		b.WriteString(`</row>`)
	}
	b.WriteString(`</sheetData></worksheet>`)
	return []byte(b.String()), nil
}

func buildCell(ref string, value interface{}) (string, error) {
	switch v := value.(type) {
	case int:
		return fmt.Sprintf(`<c r="%s"><v>%d</v></c>`, ref, v), nil
	case int8:
		return fmt.Sprintf(`<c r="%s"><v>%d</v></c>`, ref, v), nil
	case int16:
		return fmt.Sprintf(`<c r="%s"><v>%d</v></c>`, ref, v), nil
	case int32:
		return fmt.Sprintf(`<c r="%s"><v>%d</v></c>`, ref, v), nil
	case int64:
		return fmt.Sprintf(`<c r="%s"><v>%d</v></c>`, ref, v), nil
	case uint:
		return fmt.Sprintf(`<c r="%s"><v>%d</v></c>`, ref, v), nil
	case uint8:
		return fmt.Sprintf(`<c r="%s"><v>%d</v></c>`, ref, v), nil
	case uint16:
		return fmt.Sprintf(`<c r="%s"><v>%d</v></c>`, ref, v), nil
	case uint32:
		return fmt.Sprintf(`<c r="%s"><v>%d</v></c>`, ref, v), nil
	case uint64:
		return fmt.Sprintf(`<c r="%s"><v>%d</v></c>`, ref, v), nil
	case float64:
		return fmt.Sprintf(`<c r="%s"><v>%s</v></c>`, ref, strconv.FormatFloat(v, 'f', -1, 64)), nil
	case float32:
		return fmt.Sprintf(`<c r="%s"><v>%s</v></c>`, ref, strconv.FormatFloat(float64(v), 'f', -1, 32)), nil
	case nil:
		return `<c r="` + ref + `" t="inlineStr"><is><t></t></is></c>`, nil
	case string:
		return `<c r="` + ref + `" t="inlineStr"><is><t xml:space="preserve">` + xmlEscape(v) + `</t></is></c>`, nil
	default:
		return `<c r="` + ref + `" t="inlineStr"><is><t xml:space="preserve">` + xmlEscape(fmt.Sprint(v)) + `</t></is></c>`, nil
	}
}

func columnName(n int) string {
	if n <= 0 {
		return "A"
	}
	var b [16]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('A' + (n-1)%26)
		n = (n - 1) / 26
	}
	return string(b[i:])
}

func xmlEscape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(cleanXMLString(s)))
	return b.String()
}

func cleanXMLString(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return r
		}
		if r < 0x20 || r > 0xD7FF && r < 0xE000 || r > 0xFFFD {
			return -1
		}
		return r
	}, s)
}

func filterRecordRowsByMonth(rows []recordRow, start, end time.Time) []recordRow {
	filtered := make([]recordRow, 0, len(rows))
	for i := range rows {
		if !rows[i].SubmittedAt.Before(start) && rows[i].SubmittedAt.Before(end) {
			filtered = append(filtered, rows[i])
		}
	}
	return filtered
}

func parseMonthRange(month string, now time.Time) (time.Time, time.Time, bool) {
	month = strings.TrimSpace(month)
	if len(month) != 7 || month[4] != '-' {
		return time.Time{}, time.Time{}, false
	}
	year, err := strconv.Atoi(month[:4])
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	monthNum, err := strconv.Atoi(month[5:])
	if err != nil || monthNum < 1 || monthNum > 12 {
		return time.Time{}, time.Time{}, false
	}
	loc := now.Location()
	start := time.Date(year, time.Month(monthNum), 1, 0, 0, 0, 0, loc)
	return start, start.AddDate(0, 1, 0), true
}

func sortRecordRowsByCollection(rows []recordRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].CollectionID == rows[j].CollectionID {
			return rows[i].SubmittedAt.Before(rows[j].SubmittedAt)
		}
		return rows[i].CollectionID < rows[j].CollectionID
	})
}
