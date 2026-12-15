package collect

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"
)

// 字段类型白名单（严格枚举：未知类型在设计器阶段即拒绝，防脏数据进库）。
const (
	FieldText        = "text"
	FieldTextarea    = "textarea"
	FieldNumber      = "number"
	FieldDate        = "date"
	FieldSelect      = "select"
	FieldMultiselect = "multiselect"
	FieldFile        = "file"
	FieldPhone       = "phone"  // 手机号（11 位格式校验）
	FieldIDCard      = "idcard" // 身份证号（GB 11643 校验位 + 出生日期验证）
)

var fieldTypes = map[string]bool{
	FieldText: true, FieldTextarea: true, FieldNumber: true, FieldDate: true,
	FieldSelect: true, FieldMultiselect: true, FieldFile: true,
	FieldPhone: true, FieldIDCard: true,
}

// 字段与选项的规模上限。
const (
	MaxFields      = 50
	MaxFileFields  = 10
	MaxOptions     = 50
	MaxLabelLen    = 60
	MaxPlaceholder = 100
	MaxOptionLen   = 60
	// MaxDefaultValueLen 默认值长度上限（多选是把多个选项拼起来，留宽一点）。
	MaxDefaultValueLen = 200
)

// Field 字段定义。Fields JSON 协议的前后端共享结构，详见 docs/03-详细设计.md。
type Field struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"`
	Required    bool     `json:"required,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Options     []string `json:"options,omitempty"`
	MaxFiles    int      `json:"max_files,omitempty"`
	// DefaultValue 填写页预填的默认值。类型随字段走：文本类是字符串，
	// 数字是数字串（前端转 number），单选是选项之一，多选用逗号分隔的选项，
	// 日期是 YYYY-MM-DD。附件不支持默认值。
	DefaultValue string `json:"default_value,omitempty"`
	// Dimension 标记为「扫码维度」字段。维度字段的取值由二维码短码决定，
	// 一个表单可以有 1~N 个维度字段（如产品、车间、班次），系统按它们的
	// 取值组合生成独立的短码二维码，扫哪个码就填哪个组合的数据。
	// 附件不能做维度（没法用一段文本标识一个文件）。
	Dimension bool `json:"dimension,omitempty"`
	// LockOnScan 扫码进入时该维度字段是否只读。默认锁定，防止队员扫 A 产品
	// 却填成 B 产品的数据；关掉后允许现场改（如临时换批次）。
	LockOnScan *bool `json:"lock_on_scan,omitempty"`
	// DatasetID 关联的数据集。非 0 时该字段的选项来自该数据集，保存表单时
	// 把条目快照进 Options（不引用），这样数据集后续变化不影响已建表单。
	DatasetID uint `json:"dataset_id,omitempty"`
}

// NormalizeFields 校验并规范化字段定义：生成缺失的 key、去重选项、夹取
// max_files。任何非法输入返回带字段定位的中文错误。
func NormalizeFields(in []Field) ([]Field, error) {
	if len(in) == 0 {
		return nil, fmt.Errorf("至少需要一个填写字段")
	}
	if len(in) > MaxFields {
		return nil, fmt.Errorf("字段数量超过上限 %d", MaxFields)
	}

	usedKeys := map[string]bool{}
	fileFields := 0
	out := make([]Field, 0, len(in))
	for i, f := range in {
		label := strings.TrimSpace(f.Label)
		if label == "" {
			return nil, fmt.Errorf("第 %d 个字段缺少标签", i+1)
		}
		if len(label) > MaxLabelLen {
			return nil, fmt.Errorf("第 %d 个字段标签过长（最多 %d 字）", i+1, MaxLabelLen)
		}
		if !fieldTypes[f.Type] {
			return nil, fmt.Errorf("第 %d 个字段（%s）类型不支持", i+1, label)
		}
		placeholder := strings.TrimSpace(f.Placeholder)
		if len(placeholder) > MaxPlaceholder {
			return nil, fmt.Errorf("第 %d 个字段占位提示过长", i+1)
		}

		defaultValue, derr := normalizeDefaultValue(f)
		if derr != nil {
			return nil, fmt.Errorf("第 %d 个字段（%s）%s", i+1, label, derr)
		}

		// 维度字段校验：附件不能当维度；维度字段必须有稳定的文本标识，
		// 否则没法生成短码组合。
		if f.Dimension && f.Type == FieldFile {
			return nil, fmt.Errorf("第 %d 个字段（%s）附件不能作为扫码维度", i+1, label)
		}

		nf := Field{
			Label:        label,
			Type:         f.Type,
			Required:     f.Required,
			Placeholder:  placeholder,
			DefaultValue: defaultValue,
			Dimension:    f.Dimension,
			LockOnScan:   f.LockOnScan,
			DatasetID:    f.DatasetID,
		}

		switch f.Type {
		case FieldSelect, FieldMultiselect:
			// 关联数据集的字段用数据集条目数做上限，不受字段自带选项的 50 限制。
			limit := MaxOptions
			if f.DatasetID != 0 {
				limit = MaxDatasetItems
			}
			opts, err := normalizeOptionsWithLimit(f.Options, limit)
			if err != nil {
				return nil, fmt.Errorf("第 %d 个字段（%s）%s", i+1, label, err)
			}
			nf.Options = opts
		case FieldFile:
			fileFields++
			if fileFields > MaxFileFields {
				return nil, fmt.Errorf("附件字段最多 %d 个", MaxFileFields)
			}
			nf.MaxFiles = clampInt(f.MaxFiles, 1, 3)
		}

		key := strings.TrimSpace(f.Key)
		if key == "" || usedKeys[key] {
			key = newFieldKey(usedKeys)
		}
		usedKeys[key] = true
		nf.Key = key
		out = append(out, nf)
	}
	return out, nil
}

// normalizeDefaultValue 校验并规范化默认值：附件不支持，单选/多选必须落在选项内，
// 日期必须是 YYYY-MM-DD，数字必须是合法数字。其余类型只去首尾空白并卡长度。
func normalizeDefaultValue(f Field) (string, error) {
	v := strings.TrimSpace(f.DefaultValue)
	if v == "" {
		return "", nil
	}
	if f.Type == FieldFile {
		return "", fmt.Errorf("附件字段不支持默认值")
	}
	if len([]rune(v)) > MaxDefaultValueLen {
		return "", fmt.Errorf("默认值过长（最多 %d 字）", MaxDefaultValueLen)
	}

	switch f.Type {
	case FieldSelect:
		if !containsString(f.Options, v) {
			return "", fmt.Errorf("默认值「%s」不在选项里", v)
		}
	case FieldMultiselect:
		picked := splitDefaults(v)
		if len(picked) == 0 {
			return "", nil
		}
		for _, p := range picked {
			if !containsString(f.Options, p) {
				return "", fmt.Errorf("默认值「%s」不在选项里", p)
			}
		}
		return strings.Join(picked, ","), nil
	case FieldDate:
		if _, err := time.Parse("2006-01-02", v); err != nil {
			return "", fmt.Errorf("默认值需要是 YYYY-MM-DD 格式的日期")
		}
	case FieldNumber:
		if _, err := strconv.ParseFloat(v, 64); err != nil {
			return "", fmt.Errorf("默认值需要是数字")
		}
	case FieldPhone:
		if !isValidPhone(v) {
			return "", fmt.Errorf("默认值需要是 11 位手机号")
		}
	case FieldIDCard:
		if !isValidIDCard(v) {
			return "", fmt.Errorf("默认值需要是 18 位身份证号")
		}
	}
	return v, nil
}

// splitDefaults 把多选默认值（逗号分隔）拆成去空白、去重的选项列表。
func splitDefaults(s string) []string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '，' })
	out := make([]string, 0, len(parts))
	seen := map[string]bool{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func normalizeOptions(in []string) ([]string, error) {
	return normalizeOptionsWithLimit(in, MaxOptions)
}

// normalizeOptionsWithLimit 按指定上限校验选项。关联数据集的字段上限更宽。
func normalizeOptionsWithLimit(in []string, limit int) ([]string, error) {
	if len(in) == 0 {
		return nil, fmt.Errorf("选项不能为空")
	}
	if len(in) > limit {
		return nil, fmt.Errorf("选项数量超过上限 %d", limit)
	}
	seen := map[string]bool{}
	opts := make([]string, 0, len(in))
	for _, o := range in {
		o = strings.TrimSpace(o)
		if o == "" || seen[o] {
			continue
		}
		if len(o) > MaxOptionLen {
			return nil, fmt.Errorf("选项过长（最多 %d 字）", MaxOptionLen)
		}
		seen[o] = true
		opts = append(opts, o)
	}
	if len(opts) == 0 {
		return nil, fmt.Errorf("选项不能为空")
	}
	return opts, nil
}

// ParseFields 从存储的 JSON 还原字段定义。存储值出自 NormalizeFields，
// 再遇错误属于数据损坏，直接透传。
func ParseFields(raw string) ([]Field, error) {
	if raw == "" {
		return nil, fmt.Errorf("字段定义为空")
	}
	var fields []Field
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		return nil, err
	}
	return fields, nil
}

// FindField 按返回字段定义；找不到返回 nil。
func FindField(fields []Field, key string) *Field {
	for i := range fields {
		if fields[i].Key == key {
			return &fields[i]
		}
	}
	return nil
}

func newFieldKey(used map[string]bool) string {
	for {
		key := "f_" + randomString(6, "abcdefghijklmnopqrstuvwxyz0123456789")
		if !used[key] {
			return key
		}
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// randomString 从字符集随机取 n 个字符（crypto/rand）。
func randomString(n int, charset string) string {
	out := make([]byte, n)
	max := big.NewInt(int64(len(charset)))
	for i := range out {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			// crypto/rand 失败属于系统级故障，直接 panic 与全局策略一致。
			panic(fmt.Errorf("collect: rand: %w", err))
		}
		out[i] = charset[n.Int64()]
	}
	return string(out)
}

// newShareToken 22 位 base62 分享令牌（不可枚举）。
func newShareToken() string {
	return randomString(22, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789")
}

// editCodeCharset 去掉易混淆的 0/O/1/I，便于用户抄写修改码。
const editCodeCharset = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// newEditCode 8 位修改码。
func newEditCode() string {
	return randomString(8, editCodeCharset)
}
