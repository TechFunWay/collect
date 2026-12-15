package collect

import (
	"fmt"

	"gorm.io/gorm"

	"smallgo/server/logger"
)

// 数据集条目从 JSON 字段迁到独立表。
//
// 迁移必须幂等：应用每次启动都会调，重复执行不能产生重复行。
// 判定依据是「该数据集在 dataset_items 里已有行」——有就跳过，
// 说明之前已经迁过（或本来就是新建的）。

// migrateDatasetItems 把所有数据集的历史 JSON 条目搬进 dataset_items。
// 返回迁移了多少条，便于日志与测试断言。
func migrateDatasetItems(db *gorm.DB) (int, error) {
	if db == nil {
		return 0, nil
	}
	// 只看还有 JSON 内容的数据集；Items 为空的新数据集不用处理
	var list []Dataset
	if err := db.Unscoped().Where("items IS NOT NULL AND items != ''").Find(&list).Error; err != nil {
		return 0, err
	}
	total := 0
	for i := range list {
		d := &list[i]
		// 已有行 = 迁过了，跳过。这是幂等的关键。
		if countDatasetItems(db, d.ID) > 0 {
			continue
		}
		values := loadDatasetItems(d)
		if len(values) == 0 {
			continue
		}
		n, err := replaceDatasetItems(db, d.ID, values)
		if err != nil {
			logger.Error("迁移数据集 %d 条目失败: %v", d.ID, err)
			continue
		}
		total += n
	}
	if total > 0 {
		logger.Info("数据集条目迁移完成：%d 条", total)
	}
	return total, nil
}

// replaceDatasetItems 用给定值整体替换某数据集的条目（先删后插），
// 按数组顺序写 sort_order。用于「编辑条目」这种整体保存的场景。
func replaceDatasetItems(db *gorm.DB, datasetID uint, values []string) (int, error) {
	clean, err := normalizeDatasetItems(values)
	if err != nil {
		return 0, err
	}
	inserted := 0
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("dataset_id = ?", datasetID).Delete(&DatasetItem{}).Error; err != nil {
			return err
		}
		if len(clean) == 0 {
			return nil
		}
		rows := make([]DatasetItem, 0, len(clean))
		for i, v := range clean {
			rows = append(rows, DatasetItem{DatasetID: datasetID, Value: v, SortOrder: i})
		}
		// 分批插入，避免单条 SQL 参数过多（SQLite 默认上限 999 个变量）
		const batch = 200
		for start := 0; start < len(rows); start += batch {
			end := start + batch
			if end > len(rows) {
				end = len(rows)
			}
			if err := tx.Create(rows[start:end]).Error; err != nil {
				return err
			}
		}
		inserted = len(rows)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return inserted, nil
}

// appendDatasetItems 追加条目，跳过已存在的（同数据集内按值去重）。
// 返回实际新增数。
func appendDatasetItems(db *gorm.DB, datasetID uint, values []string) (int, error) {
	clean, err := normalizeDatasetItems(values)
	if err != nil {
		return 0, err
	}
	if len(clean) == 0 {
		return 0, nil
	}
	// 取已有值做去重（只取 value 列，不整行加载）
	var existingVals []string
	if err := db.Model(&DatasetItem{}).Where("dataset_id = ?", datasetID).
		Pluck("value", &existingVals).Error; err != nil {
		return 0, err
	}
	seen := make(map[string]bool, len(existingVals))
	for _, v := range existingVals {
		seen[v] = true
	}
	maxOrder := len(existingVals)
	rows := make([]DatasetItem, 0, len(clean))
	for _, v := range clean {
		if seen[v] {
			continue
		}
		seen[v] = true
		rows = append(rows, DatasetItem{DatasetID: datasetID, Value: v, SortOrder: maxOrder})
		maxOrder++
	}
	if len(rows) == 0 {
		return 0, nil
	}
	if len(existingVals)+len(rows) > MaxDatasetItems {
		return 0, fmt.Errorf("条目数量超过上限 %d", MaxDatasetItems)
	}
	const batch = 200
	for start := 0; start < len(rows); start += batch {
		end := start + batch
		if end > len(rows) {
			end = len(rows)
		}
		if err := db.Create(rows[start:end]).Error; err != nil {
			return 0, err
		}
	}
	return len(rows), nil
}
