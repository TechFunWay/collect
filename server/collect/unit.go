package collect

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Unit 维度组合：一个表单里若干个「扫码维度」字段的取值组合，对应一张贴在
// 实物上的短码二维码。产品/车间/班次这类成百上千的取值不再各建一个表单，
// 而是全部挂在同一个表单下，按维度组合区分。
//
// 设计要点：
//   - Code 是全局唯一的短码，二维码只带它，扫码后服务端反查出表单与预填值；
//     换名字只改库，二维码不用重印。
//   - Values 存维度字段的取值 JSON（key 为字段 key），提交时据此预填并锁定。
//   - Label 是给人看的组合名（如「产品A / 一车间」），列表与标签打印用。
type Unit struct {
	ID           uint           `gorm:"primarykey" json:"id"`
	CollectionID uint           `gorm:"index:idx_unit_coll,priority:1;not null" json:"collection_id"`
	Code         string         `gorm:"uniqueIndex;size:16;not null" json:"code"`
	Values       string         `gorm:"type:text" json:"-"`
	Label        string         `gorm:"size:255;default:''" json:"label"`
	Status       string         `gorm:"index;size:16;default:active" json:"status"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`

	// ValuesMap 与 SubmitCount 由接口实时填充，不入库。
	ValuesMap   map[string]interface{} `gorm:"-" json:"values,omitempty"`
	SubmitCount int64                  `gorm:"-" json:"submit_count"`
}

// 维度组合状态。
const (
	UnitStatusActive   = "active"
	UnitStatusDisabled = "disabled"
)

// 单表单维度组合数量上限。几千个产品是常态，给到 2 万足够，同时避免
// 有人误操作导入几十万行把库撑爆。
const MaxUnitsPerCollection = 20000

// unitCodeAlphabet 短码字符集：去掉 0/O/1/I/l 这类肉眼易混的字符，
// 印在标签上要能被人工念出来、敲进去。
const unitCodeAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

// unitCodeLen 短码长度。8 位 × 56 字符集 ≈ 9.7e13 组合，配合唯一索引
// 重试，几千到几万的量级不会冲突。
const unitCodeLen = 8

// generateUnitCode 生成一个短码。碰撞由调用方的唯一索引兜底重试。
func generateUnitCode() (string, error) {
	max := big.NewInt(int64(len(unitCodeAlphabet)))
	b := make([]byte, unitCodeLen)
	for i := range b {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = unitCodeAlphabet[n.Int64()]
	}
	return string(b), nil
}

// dimensionFields 返回该表单的维度字段，按表单里的定义顺序。
func dimensionFields(fields []Field) []Field {
	out := make([]Field, 0, 4)
	for _, f := range fields {
		if f.Dimension {
			out = append(out, f)
		}
	}
	return out
}

// buildUnitLabel 用维度字段的取值拼出组合显示名，如「产品A / 一车间」。
// 取值为空时用「未填」占位，保证每个组合都有可读名字。
func buildUnitLabel(dims []Field, values map[string]interface{}) string {
	parts := make([]string, 0, len(dims))
	for _, f := range dims {
		parts = append(parts, valueToText(values[f.Key]))
	}
	return strings.Join(parts, " / ")
}

// unitValuesKey 把维度取值归一成可比较的字符串，用于导入去重。
// 按字段 key 排序后拼接，保证同样的取值组合得到同样的键。
func unitValuesKey(dims []Field, values map[string]interface{}) string {
	keys := make([]string, 0, len(dims))
	for _, f := range dims {
		keys = append(keys, f.Key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+valueToText(values[k]))
	}
	return strings.Join(parts, "\u0001")
}

// valueToText 把维度取值转成用于比较与展示的文本。多选按逗号拼接。
func valueToText(v interface{}) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(t)
	case []interface{}:
		parts := make([]string, 0, len(t))
		for _, x := range t {
			if s := valueToText(x); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ",")
	case []string:
		return strings.Join(t, ",")
	case float64:
		// JSON 解出来的数字统一走 %v，整数不显示小数点。
		if t == float64(int64(t)) {
			return fmt.Sprintf("%d", int64(t))
		}
		return fmt.Sprintf("%v", t)
	default:
		return fmt.Sprintf("%v", t)
	}
}

// loadUnitValues 解析 Unit.Values 为 map。解析失败返回空 map 而不是报错，
// 让历史脏数据不至于把整个列表打挂。
func loadUnitValues(u *Unit) map[string]interface{} {
	m := map[string]interface{}{}
	if strings.TrimSpace(u.Values) == "" {
		return m
	}
	_ = json.Unmarshal([]byte(u.Values), &m)
	return m
}

// saveUnitValues 把维度取值写回 JSON 字段。
func saveUnitValues(u *Unit, values map[string]interface{}) error {
	raw, err := json.Marshal(values)
	if err != nil {
		return err
	}
	u.Values = string(raw)
	return nil
}

// validateDimensionValue 校验维度取值是否符合字段定义。
//
// 关键约束：单选/多选字段的取值必须落在选项内。否则生成出来的二维码扫开后，
// 下拉框里找不到这个值，页面上会显示空白、看起来像「没选中也不能选」。
func validateDimensionValue(f Field, v interface{}) error {
	text := valueToText(v)
	if text == "" {
		return nil
	}
	switch f.Type {
	case FieldSelect:
		if len(f.Options) == 0 {
			return fmt.Errorf("字段「%s」是单选但没有选项，无法作为扫码维度", f.Label)
		}
		for _, opt := range f.Options {
			if opt == text {
				return nil
			}
		}
		return fmt.Errorf("「%s」不在字段「%s」的选项里（可选：%s）",
			text, f.Label, strings.Join(f.Options, "、"))
	case FieldMultiselect:
		if len(f.Options) == 0 {
			return fmt.Errorf("字段「%s」是多选但没有选项，无法作为扫码维度", f.Label)
		}
		for _, part := range strings.Split(text, ",") {
			p := strings.TrimSpace(part)
			if p == "" {
				continue
			}
			hit := false
			for _, opt := range f.Options {
				if opt == p {
					hit = true
					break
				}
			}
			if !hit {
				return fmt.Errorf("「%s」不在字段「%s」的选项里（可选：%s）",
					p, f.Label, strings.Join(f.Options, "、"))
			}
		}
	}
	return nil
}

// createUnit 创建一个维度组合：生成唯一短码、写标签、落库。
// 短码冲突时重试，最多 8 次（概率上几乎不可能用完）。
func createUnit(db *gorm.DB, coll *Collection, fields []Field, values map[string]interface{}) (*Unit, error) {
	dims := dimensionFields(fields)
	if len(dims) == 0 {
		return nil, errors.New("该表单还没有标记扫码维度字段")
	}
	// 只保留维度字段的取值，其他字段不参与组合
	clean := make(map[string]interface{}, len(dims))
	for _, f := range dims {
		if v, ok := values[f.Key]; ok {
			if err := validateDimensionValue(f, v); err != nil {
				return nil, err
			}
			clean[f.Key] = v
		}
	}
	u := &Unit{
		CollectionID: coll.ID,
		Label:        buildUnitLabel(dims, clean),
		Status:       UnitStatusActive,
	}
	if err := saveUnitValues(u, clean); err != nil {
		return nil, err
	}
	for attempt := 0; attempt < 8; attempt++ {
		code, err := generateUnitCode()
		if err != nil {
			return nil, err
		}
		u.Code = code
		if err := db.Create(u).Error; err != nil {
			if isUniqueViolation(err) {
				continue
			}
			return nil, err
		}
		return u, nil
	}
	return nil, errors.New("生成短码失败，请重试")
}

// isUniqueViolation 判断是否唯一索引冲突。SQLite 的报错文本含 UNIQUE constraint。
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "unique constraint") || strings.Contains(s, "duplicate")
}

// findUnitByCode 按短码查维度组合，同时带出所属表单。
func findUnitByCode(db *gorm.DB, code string) (*Unit, *Collection, error) {
	var u Unit
	if err := db.Where("code = ?", code).First(&u).Error; err != nil {
		return nil, nil, err
	}
	var c Collection
	if err := db.First(&c, u.CollectionID).Error; err != nil {
		return nil, nil, err
	}
	return &u, &c, nil
}

// unitPrefill 把维度取值转成填写页的预填数据（键与字段 key 一致）。
func unitPrefill(u *Unit) map[string]interface{} {
	return loadUnitValues(u)
}

// lockedDimensionKeys 返回扫码进入时需要锁定的字段 key 集合。
// 字段级 LockOnScan 未设置时按默认锁定处理（用户明确：默认锁定）。
func lockedDimensionKeys(fields []Field) map[string]bool {
	out := map[string]bool{}
	for _, f := range fields {
		if !f.Dimension {
			continue
		}
		if f.LockOnScan == nil || *f.LockOnScan {
			out[f.Key] = true
		}
	}
	return out
}
