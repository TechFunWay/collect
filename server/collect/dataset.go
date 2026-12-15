package collect

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Dataset 数据集：一组可复用的条目（产品名、车间、型号等），供表单的单选/多选
// 字段直接关联，避免在字段里手填成百上千个选项。
//
// 为什么需要它：字段自带的选项上限是 50（Field.Options），而「几百上千种产品」
// 这类场景根本放不进去。数据集独立存储、可批量导入、可被多个表单复用，
// 保存表单时再把条目快照进字段选项（保证提交后历史记录可读）。
type Dataset struct {
	ID        uint           `gorm:"primarykey" json:"id"`
	UserID    uint           `gorm:"index;not null" json:"user_id"`
	Name      string         `gorm:"size:120;not null" json:"name"`
	Note      string         `gorm:"size:500;default:''" json:"note"`
	Items     string         `gorm:"type:text" json:"-"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	// ItemsList 与 UsageCount 由接口实时填充，不入库。
	ItemsList  []string `gorm:"-" json:"items,omitempty"`
	UsageCount int64    `gorm:"-" json:"usage_count"`
}

// DatasetItem 数据集的单个条目。
//
// 早期把条目存在 Dataset.Items 一个 JSON 字段里，简单但有两个硬伤：
// 改一条要整体重写、没法按条目做 SQL 查询与反查。条目量级上千后改成独立表。
//
// 迁移：Dataset.Items 字段保留（读旧数据用），启动时把还没有对应行的
// JSON 条目搬进这张表，搬完即幂等跳过（见 migrateDatasetItems）。
type DatasetItem struct {
	ID        uint      `gorm:"primarykey" json:"id"`
	DatasetID uint      `gorm:"index:idx_item_dataset,priority:1;not null" json:"dataset_id"`
	Value     string    `gorm:"size:200;not null" json:"value"`
	SortOrder int       `gorm:"index:idx_item_dataset,priority:2;default:0" json:"sort_order"`
	CreatedAt time.Time `json:"created_at"`
}

// TableName 固定表名，避免 GORM 复数化规则变化影响迁移。
func (DatasetItem) TableName() string { return "dataset_items" }

// 数据集条目上限。几千个产品是常态，给到 5 万足够，同时防止误导入把库撑爆。
const MaxDatasetItems = 50000

// MaxDatasetItemLen 单条最大长度，与字段选项上限保持一致。
const MaxDatasetItemLen = MaxOptionLen

// loadDatasetItems 解析条目 JSON（旧存储）。
//
// 现在条目以行为准（dataset_items 表），这个函数只用于迁移与兜底读取。
func loadDatasetItems(d *Dataset) []string {
	if strings.TrimSpace(d.Items) == "" {
		return []string{}
	}
	var items []string
	if err := json.Unmarshal([]byte(d.Items), &items); err != nil {
		return []string{}
	}
	return items
}

// listDatasetItemValues 按顺序取数据集的全部条目值。
// 这是对外提供「选项」的唯一入口：字段快照、下拉展示都走它。
func listDatasetItemValues(db *gorm.DB, datasetID uint) []string {
	var rows []DatasetItem
	if err := db.Where("dataset_id = ?", datasetID).
		Order("sort_order ASC, id ASC").Find(&rows).Error; err != nil {
		return []string{}
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Value)
	}
	return out
}

// countDatasetItems 条目数（走 COUNT，不把全量读进内存）。
func countDatasetItems(db *gorm.DB, datasetID uint) int64 {
	var n int64
	db.Model(&DatasetItem{}).Where("dataset_id = ?", datasetID).Count(&n)
	return n
}

// saveDatasetItems 把条目写回 JSON 字段。
func saveDatasetItems(d *Dataset, items []string) error {
	raw, err := json.Marshal(items)
	if err != nil {
		return err
	}
	d.Items = string(raw)
	return nil
}

// normalizeDatasetItems 清洗条目：去首尾空白、丢空行、去重（保留首次出现顺序）、
// 校验长度与总量。
func normalizeDatasetItems(in []string) ([]string, error) {
	if len(in) > MaxDatasetItems {
		return nil, fmt.Errorf("条目数量超过上限 %d", MaxDatasetItems)
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		v := strings.TrimSpace(raw)
		if v == "" || seen[v] {
			continue
		}
		if len([]rune(v)) > MaxDatasetItemLen {
			return nil, fmt.Errorf("条目「%s」过长（最多 %d 字）", v, MaxDatasetItemLen)
		}
		seen[v] = true
		out = append(out, v)
	}
	return out, nil
}

// splitDatasetText 把粘贴的文本拆成条目：一行一个。
// 也支持逗号/制表符分隔（从表格复制出来常见），但优先按行——
// 产品名里可能带逗号，按行最安全。
func splitDatasetText(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	raw := strings.Split(text, "\n")
	out := make([]string, 0, len(raw))
	for _, line := range raw {
		s := strings.TrimSpace(line)
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		// 一行里若含制表符（从表格粘贴），按制表符拆成多条
		if strings.Contains(s, "\t") {
			for _, cell := range strings.Split(s, "\t") {
				if c := strings.TrimSpace(cell); c != "" {
					out = append(out, c)
				}
			}
			continue
		}
		out = append(out, s)
	}
	return out
}

// datasetForUser 按 id 取数据集并校验归属，越权一律当成不存在。
func datasetForUser(db *gorm.DB, userID, id uint) (*Dataset, error) {
	var d Dataset
	if err := db.Where("id = ? AND user_id = ?", id, userID).First(&d).Error; err != nil {
		return nil, err
	}
	return &d, nil
}

// datasetItemsByID 取数据集条目，用于保存表单时快照进字段选项。
// 数据集不存在或不属于该用户时返回空，调用方按「没有选项」处理。
func datasetItemsByID(db *gorm.DB, userID, id uint) []string {
	if _, err := datasetForUser(db, userID, id); err != nil {
		return nil
	}
	return listDatasetItemValues(db, id)
}

// applyDatasetOptions 把字段关联的数据集条目填进 Options。
//
// 这是「快照」而不是「引用」：表单保存时把当时的条目抄进字段定义，
// 之后数据集改了不会影响已建表单，也不会让历史提交的选项对不上。
func applyDatasetOptions(db *gorm.DB, userID uint, fields []Field) []Field {
	out := make([]Field, len(fields))
	copy(out, fields)
	for i := range out {
		if out[i].DatasetID == 0 {
			continue
		}
		if items := datasetItemsByID(db, userID, out[i].DatasetID); len(items) > 0 {
			out[i].Options = items
		}
	}
	return out
}

// datasetUsageCount 统计有多少个表单引用了该数据集（用于列表展示与删除提示）。
func datasetUsageCount(db *gorm.DB, userID, datasetID uint) int64 {
	if datasetID == 0 {
		return 0
	}
	var cols []Collection
	if err := db.Select("id", "fields").Where("user_id = ?", userID).Find(&cols).Error; err != nil {
		return 0
	}
	var n int64
	for _, c := range cols {
		if collectionUsesDataset(c.Fields, datasetID) {
			n++
		}
	}
	return n
}

// collectionUsesDataset 判断某个表单是否引用了指定数据集。
//
// 必须解析 JSON 后逐个字段比对，不能用字符串包含：
// `"dataset_id":2` 会误命中 `"dataset_id":20`、`"dataset_id":213`，
// 导致引用数虚高、删除提示误导用户。
func collectionUsesDataset(fieldsJSON string, datasetID uint) bool {
	if strings.TrimSpace(fieldsJSON) == "" {
		return false
	}
	var fields []Field
	if err := json.Unmarshal([]byte(fieldsJSON), &fields); err != nil {
		// 解析失败时退回保守判断：宁可少算，也不误报引用
		return false
	}
	for _, f := range fields {
		if f.DatasetID == datasetID {
			return true
		}
	}
	return false
}

var _ = errors.New
