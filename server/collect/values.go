package collect

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// 单个值的长度上限（text/textarea 通用）。
const MaxValueLen = 5000

// fileRef 附件字段在 Values 里的引用形态：key 是服务端返回的存储名
// （提交前在临时区，落位后与 Attachment.StoredName 一致）。
type fileRef struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// normalizeValues 把客户端提交的裸 map 规范化为「字段定义形状」的干净值：
// - 只保留字段定义里存在的 key（未知 key 一律剔除，防脏客户端）；
// - 按类型做必填/格式/选项范围校验，文本统一 TrimSpace；
// - 返回可直接 json.Marshal 的 canonical map（file 字段值为 []fileRef）。
// 校验失败返回带字段标签的中文错误。
func normalizeValues(fields []Field, raw map[string]interface{}) (map[string]interface{}, error) {
	values := make(map[string]interface{}, len(raw))
	for _, f := range fields {
		v, present := raw[f.Key]
		out, err := normalizeOne(f, v, present)
		if err != nil {
			return nil, err
		}
		if out != nil {
			values[f.Key] = out
		}
	}
	return values, nil
}

func normalizeOne(f Field, v interface{}, present bool) (interface{}, error) {
	if !present || v == nil {
		if f.Required {
			return nil, fmt.Errorf("请填写「%s」", f.Label)
		}
		return nil, nil
	}

	switch f.Type {
	case FieldText, FieldTextarea:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("「%s」格式不正确", f.Label)
		}
		s = strings.TrimSpace(s)
		if s == "" {
			if f.Required {
				return nil, fmt.Errorf("请填写「%s」", f.Label)
			}
			return nil, nil
		}
		if len(s) > MaxValueLen {
			return nil, fmt.Errorf("「%s」内容过长", f.Label)
		}
		return s, nil

	case FieldNumber:
		n, err := toNumber(v)
		if err != nil {
			return nil, fmt.Errorf("「%s」需要是数字", f.Label)
		}
		return n, nil

	case FieldPhone, FieldIDCard:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("「%s」格式不正确", f.Label)
		}
		s = strings.TrimSpace(s)
		if s == "" {
			if f.Required {
				return nil, fmt.Errorf("请填写「%s」", f.Label)
			}
			return nil, nil
		}
		if f.Type == FieldPhone {
			if !isValidPhone(s) {
				return nil, fmt.Errorf("「%s」需要是 11 位手机号", f.Label)
			}
		} else {
			if !isValidIDCard(s) {
				return nil, fmt.Errorf("「%s」需要是有效的 18 位身份证号", f.Label)
			}
			// 校验位 X 统一大写，保证判重与导出的一致性。
			s = strings.ToUpper(s)
		}
		return s, nil

	case FieldDate:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("「%s」格式不正确", f.Label)
		}
		s = strings.TrimSpace(s)
		if s == "" {
			if f.Required {
				return nil, fmt.Errorf("请填写「%s」", f.Label)
			}
			return nil, nil
		}
		if _, err := time.Parse("2006-01-02", s); err != nil {
			return nil, fmt.Errorf("「%s」需要是日期（YYYY-MM-DD）", f.Label)
		}
		return s, nil

	case FieldSelect:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("「%s」格式不正确", f.Label)
		}
		s = strings.TrimSpace(s)
		if s == "" {
			if f.Required {
				return nil, fmt.Errorf("请选择「%s」", f.Label)
			}
			return nil, nil
		}
		if !containsString(f.Options, s) {
			return nil, fmt.Errorf("「%s」的选项无效", f.Label)
		}
		return s, nil

	case FieldMultiselect:
		items, err := toMultiSelect(f, v)
		if err != nil {
			return nil, err
		}
		if len(items) == 0 {
			if f.Required {
				return nil, fmt.Errorf("请选择「%s」", f.Label)
			}
			return nil, nil
		}
		return items, nil

	case FieldFile:
		refs, err := toFileRefs(f, v)
		if err != nil {
			return nil, err
		}
		if len(refs) == 0 {
			if f.Required {
				return nil, fmt.Errorf("请上传「%s」的附件", f.Label)
			}
			return nil, nil
		}
		return refs, nil
	}
	return nil, fmt.Errorf("「%s」类型不支持", f.Label)
}

// toNumber 接受 JSON number（float64）或 json.Number，拒绝其它类型。
func toNumber(v interface{}) (json.Number, error) {
	switch n := v.(type) {
	case float64:
		return json.Number(strconv.FormatFloat(n, 'f', -1, 64)), nil
	case json.Number:
		if _, err := n.Float64(); err != nil {
			return "", err
		}
		return n, nil
	case string:
		n = strings.TrimSpace(n)
		if _, err := strconv.ParseFloat(n, 64); err != nil {
			return "", fmt.Errorf("not a number")
		}
		return json.Number(n), nil
	}
	return "", fmt.Errorf("not a number")
}

func toMultiSelect(f Field, v interface{}) ([]string, error) {
	arr, ok := v.([]interface{})
	if !ok {
		return nil, fmt.Errorf("「%s」格式不正确", f.Label)
	}
	seen := map[string]bool{}
	items := make([]string, 0, len(arr))
	for _, item := range arr {
		s, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("「%s」格式不正确", f.Label)
		}
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		if !containsString(f.Options, s) {
			return nil, fmt.Errorf("「%s」的选项无效", f.Label)
		}
		seen[s] = true
		items = append(items, s)
	}
	return items, nil
}

func toFileRefs(f Field, v interface{}) ([]fileRef, error) {
	arr, ok := v.([]interface{})
	if !ok {
		return nil, fmt.Errorf("「%s」附件格式不正确", f.Label)
	}
	if len(arr) > clampInt(f.MaxFiles, 1, 3) {
		return nil, fmt.Errorf("「%s」附件最多 %d 个", f.Label, clampInt(f.MaxFiles, 1, 3))
	}
	refs := make([]fileRef, 0, len(arr))
	for _, item := range arr {
		m, ok := item.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("「%s」附件格式不正确", f.Label)
		}
		key, _ := m["key"].(string)
		name, _ := m["name"].(string)
		size, _ := m["size"].(float64)
		key = strings.TrimSpace(key)
		name = strings.TrimSpace(name)
		if key == "" || name == "" {
			return nil, fmt.Errorf("「%s」附件格式不正确", f.Label)
		}
		refs = append(refs, fileRef{Key: key, Name: name, Size: int64(size)})
	}
	return refs, nil
}

// dedupValue 提取判重键：未设置判重字段、判重字段不是文本类、或值为空时
// 返回 ""（不判重）。文本类字段（text/number/date/select）取 TrimSpace 后
// 的字符串形态。
func dedupValue(coll *Collection, fields []Field, values map[string]interface{}) string {
	if coll.DedupField == "" {
		return ""
	}
	f := FindField(fields, coll.DedupField)
	if f == nil || f.Type == FieldFile || f.Type == FieldTextarea || f.Type == FieldMultiselect {
		return ""
	}
	v, ok := values[coll.DedupField]
	if !ok || v == nil {
		return ""
	}
	switch s := v.(type) {
	case string:
		return strings.TrimSpace(s)
	case json.Number:
		return s.String()
	}
	return ""
}

func containsString(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}
