package collect

import (
	"encoding/csv"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"smallgo/server/response"
	"smallgo/server/utils"
)

// 维度组合（Unit）的组织者接口。
//
// 一个表单下可以挂几百上千个维度组合（产品、车间、班次的任意组合），
// 每个组合有自己的短码二维码。这里的接口负责组合的增删改查、批量导入与
// 启停，二维码由 qrcode 相关接口按 code 生成。

// unitPayload 创建/更新维度组合的请求体。
type unitPayload struct {
	Values map[string]interface{} `json:"values"`
	Label  string                 `json:"label"`
	Status string                 `json:"status"`
}

// handleListUnits 分页列出维度组合，支持关键词搜索与状态筛选。
// 几千个组合不能一次全给前端，必须分页 + 服务端搜索。
func handleListUnits(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		coll, ok := collectionForOrganizer(db, c, "id")
		if !ok {
			return
		}
		page := utils.Atoi(c.Query("page"), 1)
		if page < 1 {
			page = 1
		}
		pageSize := utils.Atoi(c.Query("page_size"), 50)
		if pageSize < 1 || pageSize > 200 {
			pageSize = 50
		}
		q := strings.TrimSpace(c.Query("q"))
		status := strings.TrimSpace(c.Query("status"))

		tx := db.Model(&Unit{}).Where("collection_id = ?", coll.ID)
		if q != "" {
			like := "%" + q + "%"
			tx = tx.Where("label LIKE ? OR code LIKE ?", like, like)
		}
		if status != "" {
			tx = tx.Where("status = ?", status)
		}
		var total int64
		if err := tx.Count(&total).Error; err != nil {
			response.ErrorInternal(c, "查询失败")
			return
		}
		var units []Unit
		if err := tx.Order("id").Limit(pageSize).Offset((page - 1) * pageSize).Find(&units).Error; err != nil {
			response.ErrorInternal(c, "查询失败")
			return
		}
		for i := range units {
			units[i].ValuesMap = loadUnitValues(&units[i])
		}
		response.Success(c, gin.H{"items": units, "total": total, "page": page, "page_size": pageSize})
	}
}

// handleCreateUnit 新增一个维度组合。
func handleCreateUnit(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		coll, ok := collectionForOrganizer(db, c, "id")
		if !ok {
			return
		}
		var req unitPayload
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求格式不正确")
			return
		}
		fields, err := ParseFields(coll.Fields)
		if err != nil {
			response.ErrorInternal(c, "字段定义解析失败")
			return
		}
		if len(dimensionFields(fields)) == 0 {
			response.ErrorBadRequest(c, "请先在表单设置里把字段标记为「扫码维度」")
			return
		}
		if n := unitCount(db, coll.ID); n >= MaxUnitsPerCollection {
			response.ErrorBadRequest(c, "维度组合已达上限")
			return
		}
		// 同组合去重：避免同一个产品被重复建档
		if dup, err := findUnitByValues(db, coll.ID, fields, req.Values); err == nil && dup != nil {
			response.Error(c, http.StatusConflict, 40901, "该维度组合已存在")
			return
		}
		u, err := createUnit(db, coll, fields, req.Values)
		if err != nil {
			// 取值不合法属于用户输入问题，返回 400 让前端直接展示原因
			response.ErrorBadRequest(c, err.Error())
			return
		}
		if req.Label != "" {
			u.Label = strings.TrimSpace(req.Label)
			db.Model(u).Update("label", u.Label)
		}
		u.ValuesMap = loadUnitValues(u)
		response.Success(c, u)
	}
}

// handleUpdateUnit 修改维度组合的取值、显示名或启停状态。
// 短码不变，所以已打印的二维码继续有效。
func handleUpdateUnit(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		coll, ok := collectionForOrganizer(db, c, "id")
		if !ok {
			return
		}
		var u Unit
		if err := db.Where("id = ? AND collection_id = ?", c.Param("unitId"), coll.ID).First(&u).Error; err != nil {
			response.ErrorNotFound(c, "维度组合不存在")
			return
		}
		var req unitPayload
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求格式不正确")
			return
		}
		fields, err := ParseFields(coll.Fields)
		if err != nil {
			response.ErrorInternal(c, "字段定义解析失败")
			return
		}
		updates := map[string]interface{}{}
		if req.Values != nil {
			dims := dimensionFields(fields)
			clean := make(map[string]interface{}, len(dims))
			for _, f := range dims {
				if v, ok := req.Values[f.Key]; ok {
					clean[f.Key] = v
				}
			}
			raw, err := saveValuesJSON(clean)
			if err != nil {
				response.ErrorInternal(c, "保存失败")
				return
			}
			updates["values"] = raw
			if req.Label == "" {
				updates["label"] = buildUnitLabel(dims, clean)
			}
		}
		if req.Label != "" {
			updates["label"] = strings.TrimSpace(req.Label)
		}
		if req.Status == UnitStatusActive || req.Status == UnitStatusDisabled {
			updates["status"] = req.Status
		}
		if len(updates) > 0 {
			if err := db.Model(&u).Updates(updates).Error; err != nil {
				response.ErrorInternal(c, "保存失败")
				return
			}
		}
		db.First(&u, u.ID)
		u.ValuesMap = loadUnitValues(&u)
		response.Success(c, u)
	}
}

// handleDeleteUnit 删除维度组合（软删除，回收站可恢复）。
func handleDeleteUnit(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		coll, ok := collectionForOrganizer(db, c, "id")
		if !ok {
			return
		}
		var u Unit
		if err := db.Where("id = ? AND collection_id = ?", c.Param("unitId"), coll.ID).First(&u).Error; err != nil {
			response.ErrorNotFound(c, "维度组合不存在")
			return
		}
		if err := db.Delete(&u).Error; err != nil {
			response.ErrorInternal(c, "删除失败")
			return
		}
		response.Success(c, gin.H{"deleted": u.ID})
	}
}

// importResult 批量导入的结果统计。
type importResult struct {
	Created int      `json:"created"`
	Skipped int      `json:"skipped"`
	Failed  int      `json:"failed"`
	Errors  []string `json:"errors,omitempty"`
}

// handleImportUnits 批量导入维度组合。支持两种文本：
//   - 粘贴/CSV：每行一个组合，列按维度字段顺序用逗号、制表符或竖线分隔
//   - 首行若是表头（列名匹配维度字段标签），自动跳过
//
// 已存在的组合跳过不报错，方便反复导入同一份清单。
func handleImportUnits(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		coll, ok := collectionForOrganizer(db, c, "id")
		if !ok {
			return
		}
		fields, err := ParseFields(coll.Fields)
		if err != nil {
			response.ErrorInternal(c, "字段定义解析失败")
			return
		}
		dims := dimensionFields(fields)
		if len(dims) == 0 {
			response.ErrorBadRequest(c, "请先在表单设置里把字段标记为「扫码维度」")
			return
		}
		var req struct {
			Text string `json:"text"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求格式不正确")
			return
		}
		lines := splitImportLines(req.Text)
		if len(lines) == 0 {
			response.ErrorBadRequest(c, "没有可导入的内容")
			return
		}
		if n := unitCount(db, coll.ID); n >= MaxUnitsPerCollection {
			response.ErrorBadRequest(c, "维度组合已达上限")
			return
		}

		result := importResult{}
		// 已存在的组合键，用于跳过重复
		existing := map[string]bool{}
		var old []Unit
		db.Select("id", "values").Where("collection_id = ?", coll.ID).Find(&old)
		for i := range old {
			existing[unitValuesKey(dims, loadUnitValues(&old[i]))] = true
		}

		for idx, line := range lines {
			cells := splitImportCells(line)
			if len(cells) == 0 {
				continue
			}
			// 表头行跳过
			if idx == 0 && isHeaderRow(cells, dims) {
				continue
			}
			values := map[string]interface{}{}
			for i, f := range dims {
				if i < len(cells) {
					values[f.Key] = cells[i]
				}
			}
			// 所有维度都为空的行视为空行
			allEmpty := true
			for _, f := range dims {
				if s, _ := values[f.Key].(string); strings.TrimSpace(s) != "" {
					allEmpty = false
					break
				}
			}
			if allEmpty {
				continue
			}
			key := unitValuesKey(dims, values)
			if existing[key] {
				result.Skipped++
				continue
			}
			if _, err := createUnit(db, coll, fields, values); err != nil {
				result.Failed++
				if len(result.Errors) < 10 {
					result.Errors = append(result.Errors, err.Error())
				}
				continue
			}
			existing[key] = true
			result.Created++
		}
		response.Success(c, result)
	}
}

// splitImportLines 按行切分导入文本，忽略空行与 # 开头的注释行。
func splitImportLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	raw := strings.Split(text, "\n")
	out := make([]string, 0, len(raw))
	for _, line := range raw {
		if s := strings.TrimSpace(line); s != "" && !strings.HasPrefix(s, "#") {
			out = append(out, s)
		}
	}
	return out
}

// splitImportCells 按制表符、逗号或竖线切分一行。制表符优先，因为从表格
// 复制出来的内容就是制表符分隔，且产品名里可能有逗号。
func splitImportCells(line string) []string {
	var sep string
	switch {
	case strings.Contains(line, "\t"):
		sep = "\t"
	case strings.Contains(line, "|"):
		sep = "|"
	case strings.Contains(line, ","):
		sep = ","
	case strings.Contains(line, "，"):
		sep = "，"
	default:
		return []string{strings.TrimSpace(line)}
	}
	// CSV 切分要处理引号包裹的字段
	if sep == "," {
		if r := csv.NewReader(strings.NewReader(line)); r != nil {
			if rec, err := r.Read(); err == nil {
				for i := range rec {
					rec[i] = strings.TrimSpace(rec[i])
				}
				return rec
			}
		}
	}
	parts := strings.Split(line, sep)
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// isHeaderRow 判断首行是否是表头：任一列等于某个维度字段的标签。
func isHeaderRow(cells []string, dims []Field) bool {
	for _, cell := range cells {
		for _, f := range dims {
			if cell == f.Label {
				return true
			}
		}
	}
	return false
}

// unitCount 统计该表单下的维度组合数（不含软删除）。
func unitCount(db *gorm.DB, collectionID uint) int64 {
	var n int64
	db.Model(&Unit{}).Where("collection_id = ?", collectionID).Count(&n)
	return n
}

// findUnitByValues 按维度取值找已存在的组合，没有返回 nil。
func findUnitByValues(db *gorm.DB, collectionID uint, fields []Field, values map[string]interface{}) (*Unit, error) {
	dims := dimensionFields(fields)
	key := unitValuesKey(dims, values)
	var all []Unit
	if err := db.Where("collection_id = ?", collectionID).Find(&all).Error; err != nil {
		return nil, err
	}
	for i := range all {
		if unitValuesKey(dims, loadUnitValues(&all[i])) == key {
			return &all[i], nil
		}
	}
	return nil, nil
}

// saveValuesJSON 把 map 序列化成 JSON 字符串。
func saveValuesJSON(values map[string]interface{}) (string, error) {
	u := &Unit{}
	if err := saveUnitValues(u, values); err != nil {
		return "", err
	}
	return u.Values, nil
}

// handleUnitStats 按维度组合汇总提交数，用于「哪些还没交」。
func handleUnitStats(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		coll, ok := collectionForOrganizer(db, c, "id")
		if !ok {
			return
		}
		type row struct {
			UnitID uint  `json:"unit_id"`
			Count  int64 `json:"count"`
		}
		var rows []row
		if err := db.Model(&Response{}).
			Select("unit_id, COUNT(*) as count").
			Where("collection_id = ? AND unit_id > 0", coll.ID).
			Group("unit_id").Scan(&rows).Error; err != nil {
			response.ErrorInternal(c, "统计失败")
			return
		}
		response.Success(c, gin.H{"items": rows})
	}
}
