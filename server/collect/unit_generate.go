package collect

import (
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"smallgo/server/response"
)

// 从数据集一键生成维度组合。
//
// 背景：维度字段关联了数据集（几百上千个产品）后，用户还得把同一批产品名
// 在维度组合里再粘一遍才能生成二维码。这里直接把数据集条目铺成组合。

// genFromDatasetPayload 请求体。
//
// 只支持「单维度」与「多维度笛卡尔积」两种模式：
//   - single：一个维度字段 + 一个数据集，每条生成一个组合
//   - cross：多个维度字段各自绑数据集，取笛卡尔积（如 产品 × 车间）
type genFromDatasetPayload struct {
	// Fields 参与生成的维度字段 key 顺序，与 DatasetIDs 一一对应
	Fields     []string `json:"fields"`
	DatasetIDs []uint   `json:"dataset_ids"`
}

// handleGenerateUnitsFromDatasets 从数据集批量生成维度组合，已存在的自动跳过。
func handleGenerateUnitsFromDatasets(db *gorm.DB) gin.HandlerFunc {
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
		var req genFromDatasetPayload
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求格式不正确")
			return
		}
		if len(req.Fields) == 0 || len(req.Fields) != len(req.DatasetIDs) {
			response.ErrorBadRequest(c, "请为每个维度字段选择一个数据集")
			return
		}
		uid := currentUserID(c)

		// 逐字段校验：必须是本表单的维度字段，数据集必须属于当前用户
		dimByKey := make(map[string]Field, len(dims))
		for _, d := range dims {
			dimByKey[d.Key] = d
		}
		groups := make([][]string, 0, len(req.Fields))
		for i, key := range req.Fields {
			if _, ok := dimByKey[key]; !ok {
				response.ErrorBadRequest(c, "字段不是扫码维度："+key)
				return
			}
			if _, err := datasetForUser(db, uid, req.DatasetIDs[i]); err != nil {
				response.ErrorNotFound(c, "数据集不存在")
				return
			}
			values := listDatasetItemValues(db, req.DatasetIDs[i])
			if len(values) == 0 {
				response.ErrorBadRequest(c, "所选数据集没有条目")
				return
			}
			groups = append(groups, values)
		}

		// 组合数上限保护：产品 1000 × 车间 10 就是 1 万，再多会拖垮页面
		total := 1
		for _, g := range groups {
			total *= len(g)
			if total > MaxUnitsPerCollection {
				response.ErrorBadRequest(c, "组合数量超过上限，请减少数据集或分批生成")
				return
			}
		}
		if n := unitCount(db, coll.ID); n >= MaxUnitsPerCollection {
			response.ErrorBadRequest(c, "维度组合已达上限")
			return
		}

		// 已存在的组合键，用于跳过重复（支持反复生成）
		existing := map[string]bool{}
		var old []Unit
		db.Select("id", "values").Where("collection_id = ?", coll.ID).Find(&old)
		for i := range old {
			existing[unitValuesKey(dims, loadUnitValues(&old[i]))] = true
		}

		created, skipped := 0, 0
		// 笛卡尔积展开：逐层拼接
		for _, combo := range cartesian(groups) {
			values := make(map[string]interface{}, len(req.Fields))
			for i, key := range req.Fields {
				values[key] = combo[i]
			}
			key := unitValuesKey(dims, values)
			if existing[key] {
				skipped++
				continue
			}
			if _, err := createUnit(db, coll, fields, values); err != nil {
				// 单条失败不中断，跳过继续
				skipped++
				continue
			}
			existing[key] = true
			created++
		}

		response.Success(c, gin.H{
			"created": created,
			"skipped": skipped,
			"total":   unitCount(db, coll.ID),
		})
	}
}

// cartesian 展开多组取值的笛卡尔积。
// 单组时直接返回该组，每组一个元素。
func cartesian(groups [][]string) [][]string {
	if len(groups) == 0 {
		return nil
	}
	result := [][]string{{}}
	for _, g := range groups {
		next := make([][]string, 0, len(result)*len(g))
		for _, prefix := range result {
			for _, v := range g {
				item := make([]string, len(prefix), len(prefix)+1)
				copy(item, prefix)
				next = append(next, append(item, v))
			}
		}
		result = next
	}
	return result
}

var _ = strings.TrimSpace
