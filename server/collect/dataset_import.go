package collect

import (
	"fmt"
	"io"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"smallgo/server/response"
	"smallgo/server/utils"
)

// 从 Excel / CSV 文件导入数据集条目。
//
// 两段式：先 preview 解析出表头与行，让用户确认用哪一列；
// 再 import 按选定的列真正写入。这样不用猜列位置，也不会导错列。

// maxImportFileSize 导入文件上限。5 万条目 × 每条约 20 字节，10MB 足够。
const maxImportFileSize = 10 << 20

// parseImportFile 把上传的文件解析成二维文本表。
// 按扩展名分派：.xlsx 走手写解析，其余按 CSV/纯文本处理。
func parseImportFile(name string, data []byte) ([][]string, error) {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".xlsx"):
		return ReadXlsxRows(data)
	case strings.HasSuffix(lower, ".xls"):
		return nil, fmt.Errorf("不支持旧版 .xls 格式，请在 Excel 里另存为 .xlsx 或 CSV")
	case strings.HasSuffix(lower, ".csv"), strings.HasSuffix(lower, ".txt"):
		return parseCSVRows(string(data)), nil
	default:
		// 没有扩展名时按内容嗅探：zip 头就是 xlsx
		if len(data) > 4 && data[0] == 'P' && data[1] == 'K' {
			return ReadXlsxRows(data)
		}
		return parseCSVRows(string(data)), nil
	}
}

// parseCSVRows 把 CSV/文本拆成二维表，兼容制表符与逗号分隔。
func parseCSVRows(text string) [][]string {
	text = strings.TrimPrefix(text, "\ufeff") // 去掉 Excel 导出的 BOM
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	out := make([][]string, 0, len(lines))
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var sep string
		switch {
		case strings.Contains(line, "\t"):
			sep = "\t"
		case strings.Contains(line, ","):
			sep = ","
		case strings.Contains(line, "，"):
			sep = "，"
		default:
			out = append(out, []string{strings.TrimSpace(line)})
			continue
		}
		parts := strings.Split(line, sep)
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		out = append(out, parts)
	}
	return out
}

// looksLikeHeader 猜首行是不是表头：全部是短文本且不含纯数字。
// 猜错不影响使用——preview 会返回表格让用户自己看，导入时也有 skip_header 选项。
func looksLikeHeader(row []string) bool {
	if len(row) == 0 {
		return false
	}
	nonEmpty := 0
	for _, cell := range row {
		v := strings.TrimSpace(cell)
		if v == "" {
			continue
		}
		nonEmpty++
		if len([]rune(v)) > 20 {
			return false
		}
	}
	return nonEmpty > 0
}

// handlePreviewDatasetImport 解析上传文件，返回表头、前若干行与列数。
// 不写库，只用于让用户选列。
func handlePreviewDatasetImport(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := currentUserID(c)
		if _, err := datasetForUser(db, uid, uint(utils.Atoi(c.Param("id"), 0))); err != nil {
			response.ErrorNotFound(c, "数据集不存在")
			return
		}
		file, err := c.FormFile("file")
		if err != nil {
			response.ErrorBadRequest(c, "请选择要上传的文件")
			return
		}
		if file.Size > maxImportFileSize {
			response.ErrorBadRequest(c, fmt.Sprintf("文件过大，最多 %d MB", maxImportFileSize>>20))
			return
		}
		f, err := file.Open()
		if err != nil {
			response.ErrorInternal(c, "读取文件失败")
			return
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, maxImportFileSize))
		if err != nil {
			response.ErrorInternal(c, "读取文件失败")
			return
		}
		rows, err := parseImportFile(file.Filename, data)
		if err != nil {
			response.ErrorBadRequest(c, err.Error())
			return
		}
		if len(rows) == 0 {
			response.ErrorBadRequest(c, "文件里没有可导入的内容")
			return
		}
		// 列数按最宽的一行算，避免表头比数据窄时丢掉后面的列
		cols := 0
		for _, r := range rows {
			if len(r) > cols {
				cols = len(r)
			}
		}
		// 只返回前 20 行做预览，避免大文件把响应撑大
		preview := rows
		if len(preview) > 20 {
			preview = preview[:20]
		}
		response.Success(c, gin.H{
			"file_name":  file.Filename,
			"total_rows": len(rows),
			"columns":    cols,
			"header":     rows[0],
			"has_header": looksLikeHeader(rows[0]),
			"preview":    preview,
		})
	}
}

// handleImportDatasetFile 按选定的列把文件内容写入数据集。
// 需要重新上传文件（浏览器端把文件内容缓存在内存里传回来也行，
// 但为简单起见这里要求带上 file 与 column 参数一起提交）。
func handleImportDatasetFile(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := currentUserID(c)
		d, err := datasetForUser(db, uid, uint(utils.Atoi(c.Param("id"), 0)))
		if err != nil {
			response.ErrorNotFound(c, "数据集不存在")
			return
		}
		file, err := c.FormFile("file")
		if err != nil {
			response.ErrorBadRequest(c, "请选择要上传的文件")
			return
		}
		if file.Size > maxImportFileSize {
			response.ErrorBadRequest(c, fmt.Sprintf("文件过大，最多 %d MB", maxImportFileSize>>20))
			return
		}
		column := utils.Atoi(c.PostForm("column"), 0)
		if column < 0 {
			column = 0
		}
		skipHeader := c.PostForm("skip_header") == "true"
		// mode: append（默认，追加并跳过重复）/ replace（清空后写入）
		mode := c.PostForm("mode")

		f, err := file.Open()
		if err != nil {
			response.ErrorInternal(c, "读取文件失败")
			return
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, maxImportFileSize))
		if err != nil {
			response.ErrorInternal(c, "读取文件失败")
			return
		}
		rows, err := parseImportFile(file.Filename, data)
		if err != nil {
			response.ErrorBadRequest(c, err.Error())
			return
		}
		if len(rows) == 0 {
			response.ErrorBadRequest(c, "文件里没有可导入的内容")
			return
		}
		start := 0
		if skipHeader {
			start = 1
		}
		values := make([]string, 0, len(rows)-start)
		for i := start; i < len(rows); i++ {
			row := rows[i]
			if column >= len(row) {
				continue
			}
			v := strings.TrimSpace(row[column])
			if v == "" || strings.HasPrefix(v, "#") {
				continue
			}
			values = append(values, v)
		}
		if len(values) == 0 {
			response.ErrorBadRequest(c, "所选列没有可用内容，请换一列试试")
			return
		}

		var added, total int
		if mode == "replace" {
			n, rerr := replaceDatasetItems(db, d.ID, values)
			if rerr != nil {
				response.ErrorBadRequest(c, rerr.Error())
				return
			}
			added = n
		} else {
			n, aerr := appendDatasetItems(db, d.ID, values)
			if aerr != nil {
				response.ErrorBadRequest(c, aerr.Error())
				return
			}
			added = n
		}
		total = int(countDatasetItems(db, d.ID))
		response.Success(c, gin.H{"added": added, "total": total, "mode": mode})
	}
}
