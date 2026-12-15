package collect

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
)

// Excel（.xlsx）读取器。
//
// 导出那边是手写 ZIP+XML 生成的（见 xlsx.go），读这边也保持同一套做法，
// 不引入第三方 xlsx 库——只需要读出单元格文本，手写解析足够，
// 也避免为了一个导入功能拉进几 MB 依赖。
//
// 支持范围：单个工作表的前若干行，共享字符串与内联字符串、数字、布尔。
// 不支持公式求值（读缓存值）、不支持 .xls（旧二进制格式）。

// maxXlsxRows 单次导入最多读取的行数，防止超大文件把内存打满。
const maxXlsxRows = 50000

// xlsxSharedStrings xl/sharedStrings.xml 的结构。
type xlsxSharedStrings struct {
	Items []struct {
		// 富文本会拆成多个 t 片段，要全部拼起来
		T []string `xml:"t"`
		R []struct {
			T string `xml:"t"`
		} `xml:"r"`
	} `xml:"si"`
}

// xlsxWorksheet xl/worksheets/sheetN.xml 的结构（只取需要的字段）。
//
// 注意行必须写成 "sheetData>row" 的嵌套路径：单元格藏在
// <worksheet><sheetData><row><c> 里，只写 xml:"row" 一个都匹配不到（读成 0 行）。
type xlsxWorksheet struct {
	Rows []struct {
		Cells []struct {
			Ref    string `xml:"r,attr"`
			Type   string `xml:"t,attr"`
			Value  string `xml:"v"`
			Inline struct {
				T []string `xml:"t"`
			} `xml:"is"`
		} `xml:"c"`
	} `xml:"sheetData>row"`
}

// ReadXlsxRows 读取 .xlsx 第一张工作表的全部单元格文本，按行返回。
// 空行保留为空切片，由调用方决定怎么处理。
func ReadXlsxRows(data []byte) ([][]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("不是有效的 Excel 文件")
	}

	// 先收集所有文件内容，按路径索引
	files := make(map[string][]byte, len(zr.File))
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			continue
		}
		content, err := io.ReadAll(io.LimitReader(rc, 64<<20))
		_ = rc.Close()
		if err != nil {
			continue
		}
		files[path.Clean(f.Name)] = content
	}

	// 共享字符串表（很多单元格是 s 类型，值指向这张表）
	var shared []string
	if raw, ok := files["xl/sharedStrings.xml"]; ok {
		var ss xlsxSharedStrings
		if err := xml.Unmarshal(raw, &ss); err == nil {
			shared = make([]string, 0, len(ss.Items))
			for _, it := range ss.Items {
				var sb strings.Builder
				for _, t := range it.T {
					sb.WriteString(t)
				}
				for _, r := range it.R {
					sb.WriteString(r.T)
				}
				shared = append(shared, sb.String())
			}
		}
	}

	// 取第一张工作表：优先按 workbook 的顺序解析，取不到就退回 sheet1.xml
	sheetPath := firstSheetPath(files)
	raw, ok := files[sheetPath]
	if !ok {
		return nil, fmt.Errorf("Excel 里没有找到工作表")
	}
	var ws xlsxWorksheet
	if err := xml.Unmarshal(raw, &ws); err != nil {
		return nil, fmt.Errorf("解析工作表失败：%v", err)
	}

	rows := make([][]string, 0, len(ws.Rows))
	for i, row := range ws.Rows {
		if i >= maxXlsxRows {
			break
		}
		// Excel 会跳过空单元格，只用 append 会让后面的列错位。
		// 按单元格的 r 属性（如 "C5"）算出真实列号，中间的空列补空串。
		cells := make([]string, 0, len(row.Cells))
		for _, c := range row.Cells {
			if idx := xlsxColumnIndex(c.Ref); idx >= 0 {
				for len(cells) < idx {
					cells = append(cells, "")
				}
			}
			cells = append(cells, xlsxCellText(c.Type, c.Value, c.Inline.T, shared))
		}
		rows = append(rows, cells)
	}
	return rows, nil
}

// xlsxCellText 把一个单元格转成文本。
//
// t 属性的含义：s=共享字符串、inlineStr=内联字符串、str=公式结果字符串、
// b=布尔、n 或空=数字。数字要保持原样，不能转 float 再格式化（会丢精度、
// 把 100 显示成 100.000000）。
func xlsxCellText(cellType, value string, inline []string, shared []string) string {
	switch cellType {
	case "s":
		idx, err := strconv.Atoi(strings.TrimSpace(value))
		if err == nil && idx >= 0 && idx < len(shared) {
			return shared[idx]
		}
		return ""
	case "inlineStr":
		return strings.Join(inline, "")
	case "b":
		if strings.TrimSpace(value) == "1" {
			return "TRUE"
		}
		return "FALSE"
	case "str", "e":
		return value
	default:
		// 数字：Excel 里整数会存成 100、小数存成 100.5，原样返回即可
		return value
	}
}

// firstSheetPath 找出第一张工作表的 zip 路径。
//
// 标准结构是 xl/worksheets/sheet1.xml，但顺序由 workbook.xml.rels 决定，
// 有些工具导出的文件里 sheet1.xml 并不是第一张表。优先按 rels 解析，
// 解析不出来再退回固定路径。
func firstSheetPath(files map[string][]byte) string {
	// workbook.xml 里第一个 <sheet r:id="rIdN"/>，再到 rels 里查对应 Target
	if wb, ok := files["xl/workbook.xml"]; ok {
		var doc struct {
			Sheets []struct {
				RID string `xml:"id,attr"`
			} `xml:"sheets>sheet"`
		}
		if err := xml.Unmarshal(wb, &doc); err == nil && len(doc.Sheets) > 0 {
			rid := doc.Sheets[0].RID
			if rels, ok := files["xl/_rels/workbook.xml.rels"]; ok {
				var rel struct {
					Items []struct {
						ID     string `xml:"Id,attr"`
						Target string `xml:"Target,attr"`
					} `xml:"Relationship"`
				}
				if err := xml.Unmarshal(rels, &rel); err == nil {
					for _, it := range rel.Items {
						if it.ID != rid {
							continue
						}
						target := strings.TrimPrefix(it.Target, "/")
						if strings.HasPrefix(target, "xl/") {
							return path.Clean(target)
						}
						return path.Clean("xl/" + target)
					}
				}
			}
		}
	}
	if _, ok := files["xl/worksheets/sheet1.xml"]; ok {
		return "xl/worksheets/sheet1.xml"
	}
	// 兜底：随便找一张表
	for name := range files {
		if strings.HasPrefix(name, "xl/worksheets/") && strings.HasSuffix(name, ".xml") {
			return name
		}
	}
	return "xl/worksheets/sheet1.xml"
}

// xlsxFirstColumn 从 xlsx 的单元格引用（如 "C5"）取出列号（从 0 开始）。
// 用于处理空单元格——Excel 会跳过空单元格，导致后面的列错位。
func xlsxColumnIndex(ref string) int {
	col := 0
	for _, ch := range ref {
		if ch < 'A' || ch > 'Z' {
			break
		}
		col = col*26 + int(ch-'A'+1)
	}
	return col - 1
}
