package collect

import (
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"smallgo/server/logger"
	"smallgo/server/response"
	"smallgo/server/utils"
)

// 数据集的组织者接口。
//
// 数据集是「可复用的选项库」：几百上千个产品名放在这里统一维护，
// 表单的单选/多选字段关联它即可，不必在字段里手填。

// datasetPayload 创建/更新数据集的请求体。
type datasetPayload struct {
	Name  string   `json:"name"`
	Note  string   `json:"note"`
	Items []string `json:"items"`
	Text  string   `json:"text"` // 批量粘贴的文本，一行一条
}

// handleListDatasets 分页列出数据集，带条目数与引用数。
// RunDatasetItemMigration 启动时把历史 JSON 条目搬进独立表。
// 幂等：已有行的数据集跳过，重复执行不会产生重复条目。
func RunDatasetItemMigration(db *gorm.DB) {
	if _, err := migrateDatasetItems(db); err != nil {
		logger.Error("数据集条目迁移失败: %v", err)
	}
}

// handleListDatasets 分页列出数据集，带条目数与引用数。
func handleListDatasets(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := currentUserID(c)
		page := utils.Atoi(c.Query("page"), 1)
		if page < 1 {
			page = 1
		}
		pageSize := utils.Atoi(c.Query("page_size"), 20)
		if pageSize < 1 || pageSize > 100 {
			pageSize = 20
		}
		q := strings.TrimSpace(c.Query("q"))

		tx := db.Model(&Dataset{}).Where("user_id = ?", uid)
		if q != "" {
			tx = tx.Where("name LIKE ?", "%"+q+"%")
		}
		var total int64
		if err := tx.Count(&total).Error; err != nil {
			response.ErrorInternal(c, "查询失败")
			return
		}
		var list []Dataset
		if err := tx.Order("id DESC").Limit(pageSize).Offset((page - 1) * pageSize).Find(&list).Error; err != nil {
			response.ErrorInternal(c, "查询失败")
			return
		}
		items := make([]gin.H, 0, len(list))
		for i := range list {
			d := &list[i]
			items = append(items, gin.H{
				"id":          d.ID,
				"name":        d.Name,
				"note":        d.Note,
				"item_count":  countDatasetItems(db, d.ID),
				"usage_count": datasetUsageCount(db, uid, d.ID),
				"created_at":  d.CreatedAt,
				"updated_at":  d.UpdatedAt,
			})
		}
		response.Success(c, gin.H{"items": items, "total": total, "page": page, "page_size": pageSize})
	}
}

// handleGetDataset 取单个数据集（含全部条目，供字段关联时预览）。
func handleGetDataset(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := currentUserID(c)
		d, err := datasetForUser(db, uid, uint(utils.Atoi(c.Param("id"), 0)))
		if err != nil {
			response.ErrorNotFound(c, "数据集不存在")
			return
		}
		response.Success(c, gin.H{
			"id":          d.ID,
			"name":        d.Name,
			"note":        d.Note,
			"items":       listDatasetItemValues(db, d.ID),
			"usage_count": datasetUsageCount(db, uid, d.ID),
			"created_at":  d.CreatedAt,
			"updated_at":  d.UpdatedAt,
		})
	}
}

// collectItems 从请求里取条目：显式 items 优先，否则解析 text。
func (p datasetPayload) collectItems() []string {
	if len(p.Items) > 0 {
		return p.Items
	}
	return splitDatasetText(p.Text)
}

// handleCreateDataset 新建数据集。
func handleCreateDataset(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := currentUserID(c)
		var req datasetPayload
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求格式不正确")
			return
		}
		name := strings.TrimSpace(req.Name)
		if name == "" || len([]rune(name)) > 120 {
			response.ErrorBadRequest(c, "名称不能为空且不超过 120 字")
			return
		}
		items, err := normalizeDatasetItems(req.collectItems())
		if err != nil {
			response.ErrorBadRequest(c, err.Error())
			return
		}
		d := &Dataset{UserID: uid, Name: name, Note: strings.TrimSpace(req.Note)}
		if err := db.Create(d).Error; err != nil {
			response.ErrorInternal(c, "创建失败")
			return
		}
		if len(items) > 0 {
			if _, err := replaceDatasetItems(db, d.ID, items); err != nil {
				// 条目写入失败要把刚建的数据集删掉，避免留下空壳
				db.Unscoped().Delete(d)
				response.ErrorInternal(c, "保存条目失败")
				return
			}
		}
		response.Success(c, gin.H{"id": d.ID, "name": d.Name, "item_count": len(items)})
	}
}

// handleUpdateDataset 修改数据集名称、说明或条目。
// 注意：改动不会回写到已建表单——表单里存的是保存时的快照。
func handleUpdateDataset(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := currentUserID(c)
		d, err := datasetForUser(db, uid, uint(utils.Atoi(c.Param("id"), 0)))
		if err != nil {
			response.ErrorNotFound(c, "数据集不存在")
			return
		}
		var req datasetPayload
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求格式不正确")
			return
		}
		updates := map[string]interface{}{}
		if strings.TrimSpace(req.Name) != "" {
			name := strings.TrimSpace(req.Name)
			if len([]rune(name)) > 120 {
				response.ErrorBadRequest(c, "名称不超过 120 字")
				return
			}
			updates["name"] = name
		}
		if req.Note != "" {
			updates["note"] = strings.TrimSpace(req.Note)
		}
		// 只有显式给了 items 或 text 才改条目，避免改名字时把条目清空
		if len(req.Items) > 0 || strings.TrimSpace(req.Text) != "" {
			if _, ierr := replaceDatasetItems(db, d.ID, req.collectItems()); ierr != nil {
				response.ErrorBadRequest(c, ierr.Error())
				return
			}
		}
		if len(updates) > 0 {
			if err := db.Model(d).Updates(updates).Error; err != nil {
				response.ErrorInternal(c, "保存失败")
				return
			}
		}
		db.First(d, d.ID)
		response.Success(c, gin.H{"id": d.ID, "name": d.Name, "item_count": countDatasetItems(db, d.ID)})
	}
}

// handleDeleteDataset 删除数据集。被表单引用时仍允许删除（表单已存快照，
// 不受影响），但返回引用数供前端提示。
func handleDeleteDataset(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := currentUserID(c)
		d, err := datasetForUser(db, uid, uint(utils.Atoi(c.Param("id"), 0)))
		if err != nil {
			response.ErrorNotFound(c, "数据集不存在")
			return
		}
		usage := datasetUsageCount(db, uid, d.ID)
		if err := db.Delete(d).Error; err != nil {
			response.ErrorInternal(c, "删除失败")
			return
		}
		response.Success(c, gin.H{"deleted": d.ID, "usage_count": usage})
	}
}

// handleListDatasetItems 分页列出条目，供大清单逐页浏览与单条编辑。
// 上千条时不能一次全给前端。
func handleListDatasetItems(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := currentUserID(c)
		d, err := datasetForUser(db, uid, uint(utils.Atoi(c.Param("id"), 0)))
		if err != nil {
			response.ErrorNotFound(c, "数据集不存在")
			return
		}
		page := utils.Atoi(c.Query("page"), 1)
		if page < 1 {
			page = 1
		}
		pageSize := utils.Atoi(c.Query("page_size"), 100)
		if pageSize < 1 || pageSize > 500 {
			pageSize = 100
		}
		q := strings.TrimSpace(c.Query("q"))

		tx := db.Model(&DatasetItem{}).Where("dataset_id = ?", d.ID)
		if q != "" {
			tx = tx.Where("value LIKE ?", "%"+q+"%")
		}
		var total int64
		if err := tx.Count(&total).Error; err != nil {
			response.ErrorInternal(c, "查询失败")
			return
		}
		var rows []DatasetItem
		if err := tx.Order("sort_order ASC, id ASC").Limit(pageSize).Offset((page - 1) * pageSize).Find(&rows).Error; err != nil {
			response.ErrorInternal(c, "查询失败")
			return
		}
		response.Success(c, gin.H{"items": rows, "total": total, "page": page, "page_size": pageSize})
	}
}

// handleCreateDatasetItem 新增单条条目，追加到末尾。
func handleCreateDatasetItem(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := currentUserID(c)
		d, err := datasetForUser(db, uid, uint(utils.Atoi(c.Param("id"), 0)))
		if err != nil {
			response.ErrorNotFound(c, "数据集不存在")
			return
		}
		var req struct {
			Value string `json:"value"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求格式不正确")
			return
		}
		v := strings.TrimSpace(req.Value)
		if v == "" {
			response.ErrorBadRequest(c, "条目不能为空")
			return
		}
		if len([]rune(v)) > MaxDatasetItemLen {
			response.ErrorBadRequest(c, "条目过长")
			return
		}
		if countDatasetItems(db, d.ID) >= MaxDatasetItems {
			response.ErrorBadRequest(c, "条目数量超过上限")
			return
		}
		// 同数据集内不许重复
		var dup int64
		db.Model(&DatasetItem{}).Where("dataset_id = ? AND value = ?", d.ID, v).Count(&dup)
		if dup > 0 {
			response.Error(c, 409, 40901, "该条目已存在")
			return
		}
		var maxOrder struct{ N int }
		db.Model(&DatasetItem{}).Select("COALESCE(MAX(sort_order), -1) + 1 AS n").
			Where("dataset_id = ?", d.ID).Scan(&maxOrder)
		item := DatasetItem{DatasetID: d.ID, Value: v, SortOrder: maxOrder.N}
		if err := db.Create(&item).Error; err != nil {
			response.ErrorInternal(c, "保存失败")
			return
		}
		response.Success(c, item)
	}
}

// handleUpdateDatasetItem 修改单条条目（只改值，顺序不变）。
func handleUpdateDatasetItem(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := currentUserID(c)
		d, err := datasetForUser(db, uid, uint(utils.Atoi(c.Param("id"), 0)))
		if err != nil {
			response.ErrorNotFound(c, "数据集不存在")
			return
		}
		var item DatasetItem
		if err := db.Where("id = ? AND dataset_id = ?", c.Param("itemId"), d.ID).First(&item).Error; err != nil {
			response.ErrorNotFound(c, "条目不存在")
			return
		}
		var req struct {
			Value string `json:"value"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求格式不正确")
			return
		}
		v := strings.TrimSpace(req.Value)
		if v == "" {
			response.ErrorBadRequest(c, "条目不能为空")
			return
		}
		if len([]rune(v)) > MaxDatasetItemLen {
			response.ErrorBadRequest(c, "条目过长")
			return
		}
		// 改成别的值时要查重；改成自己不算重复
		if v != item.Value {
			var dup int64
			db.Model(&DatasetItem{}).Where("dataset_id = ? AND value = ? AND id <> ?", d.ID, v, item.ID).Count(&dup)
			if dup > 0 {
				response.Error(c, 409, 40901, "该条目已存在")
				return
			}
		}
		if err := db.Model(&item).Update("value", v).Error; err != nil {
			response.ErrorInternal(c, "保存失败")
			return
		}
		item.Value = v
		response.Success(c, item)
	}
}

// handleDeleteDatasetItem 删除单条条目。
func handleDeleteDatasetItem(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := currentUserID(c)
		d, err := datasetForUser(db, uid, uint(utils.Atoi(c.Param("id"), 0)))
		if err != nil {
			response.ErrorNotFound(c, "数据集不存在")
			return
		}
		res := db.Where("id = ? AND dataset_id = ?", c.Param("itemId"), d.ID).Delete(&DatasetItem{})
		if res.Error != nil {
			response.ErrorInternal(c, "删除失败")
			return
		}
		if res.RowsAffected == 0 {
			response.ErrorNotFound(c, "条目不存在")
			return
		}
		response.Success(c, gin.H{"deleted": true, "total": countDatasetItems(db, d.ID)})
	}
}

// handleDatasetUsage 反查哪些表单引用了这个数据集。
//
// 这是拆表后的直接收益：原来只能靠字符串包含猜，现在能精确列出表单。
func handleDatasetUsage(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := currentUserID(c)
		d, err := datasetForUser(db, uid, uint(utils.Atoi(c.Param("id"), 0)))
		if err != nil {
			response.ErrorNotFound(c, "数据集不存在")
			return
		}
		var cols []Collection
		if err := db.Select("id", "title", "fields").Where("user_id = ?", uid).Find(&cols).Error; err != nil {
			response.ErrorInternal(c, "查询失败")
			return
		}
		type usageRow struct {
			ID      uint   `json:"id"`
			Title   string `json:"title"`
			FieldID string `json:"field_label"`
		}
		rows := make([]usageRow, 0, 4)
		for _, col := range cols {
			fields, ferr := ParseFields(col.Fields)
			if ferr != nil {
				continue
			}
			for _, f := range fields {
				if f.DatasetID == d.ID {
					rows = append(rows, usageRow{ID: col.ID, Title: col.Title, FieldID: f.Label})
				}
			}
		}
		response.Success(c, gin.H{"items": rows, "total": len(rows)})
	}
}

// handleDatasetImport 往已有数据集追加条目（批量粘贴），自动跳过已存在的。
func handleDatasetImport(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := currentUserID(c)
		d, err := datasetForUser(db, uid, uint(utils.Atoi(c.Param("id"), 0)))
		if err != nil {
			response.ErrorNotFound(c, "数据集不存在")
			return
		}
		var req struct {
			Text string `json:"text"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求格式不正确")
			return
		}
		added, aerr := appendDatasetItems(db, d.ID, splitDatasetText(req.Text))
		if aerr != nil {
			response.ErrorBadRequest(c, aerr.Error())
			return
		}
		response.Success(c, gin.H{"added": added, "total": countDatasetItems(db, d.ID)})
	}
}
