package collect

import (
	"encoding/json"
	"mime"
	"strconv"
	"strings"
	"time"

	"smallgo/server/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func currentUserID(c *gin.Context) uint {
	return c.GetUint("userID")
}

// findCollectionByToken 按分享令牌取搜集（公开接口寻址的唯一入口）。
func findCollectionByToken(db *gorm.DB, token string) (*Collection, error) {
	if token == "" {
		return nil, gorm.ErrRecordNotFound
	}
	var coll Collection
	if err := db.Where("token = ?", token).First(&coll).Error; err != nil {
		return nil, err
	}
	return &coll, nil
}

// collectionForOrganizer 取当前用户名下的搜集；不存在或越权一律 404
// （不区分「不存在」与「不是你的」）。
func collectionForOrganizer(db *gorm.DB, c *gin.Context, param string) (*Collection, bool) {
	id, err := strconv.ParseUint(c.Param(param), 10, 64)
	if err != nil || id == 0 {
		response.ErrorBadRequest(c, "无效的 ID")
		return nil, false
	}
	var coll Collection
	if err := db.First(&coll, uint(id)).Error; err != nil || coll.UserID != currentUserID(c) {
		response.ErrorNotFound(c, "搜集不存在")
		return nil, false
	}
	return &coll, true
}

// responseCount 搜集的提交份数。
func responseCount(db *gorm.DB, collectionID uint) int64 {
	var n int64
	db.Model(&Response{}).Where("collection_id = ?", collectionID).Count(&n)
	return n
}

// closedReason 搜集是否可提交：可提交返回 ""，否则返回给填写者的提示语。
func closedReason(coll *Collection) string {
	if coll.Status == StatusClosed {
		return "搜集已关闭，停止收集"
	}
	if coll.Deadline != nil && time.Now().After(*coll.Deadline) {
		return "已过截止时间，停止收集"
	}
	return ""
}

// collectionLocked 已有提交时字段与判重设置冻结（保证回收数据可按 Fields 渲染）。
func collectionLocked(db *gorm.DB, collectionID uint) bool {
	return responseCount(db, collectionID) > 0
}

// findResponseByEditCode 凭修改码定位提交（大小写不敏感，便于抄写）。
func findResponseByEditCode(db *gorm.DB, collectionID uint, code string) (*Response, error) {
	var resp Response
	err := db.Where("collection_id = ? AND UPPER(edit_code) = ?", collectionID, strings.ToUpper(strings.TrimSpace(code))).
		First(&resp).Error
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// exportBaseName 导出文件名基础串：清洗标题里的路径与控制字符。
func exportBaseName(title string) string {
	return sanitizeZipSegment(title)
}

// mimeFormatDisposition RFC 5987 兼容的下载文件名（中文安全）。
func mimeFormatDisposition(name string) string {
	return mime.FormatMediaType("attachment", map[string]string{"filename": name})
}

// decodeValues 存储的 Values JSON → map；损坏数据按空值处理（不 panic）。
func decodeValues(raw string) map[string]interface{} {
	var values map[string]interface{}
	if raw != "" && json.Unmarshal([]byte(raw), &values) == nil {
		return values
	}
	return map[string]interface{}{}
}

// formatCellValue 汇总展示里单个值的字符串形态（列表摘要 / CSV 单元格共用）。
// 入参是 JSON 解码后的值（数字为 float64，文件引用为 []interface{}）。
func formatCellValue(f Field, v interface{}) string {
	switch val := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(val)
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	case []interface{}:
		if f.Type == FieldMultiselect {
			parts := make([]string, 0, len(val))
			for _, item := range val {
				if s, ok := item.(string); ok {
					parts = append(parts, s)
				}
			}
			return strings.Join(parts, "、")
		}
		// 附件字段：值形如 [{key,name,size}]，取原始文件名。
		names := make([]string, 0, len(val))
		for _, item := range val {
			if m, ok := item.(map[string]interface{}); ok {
				if n, _ := m["name"].(string); n != "" {
					names = append(names, n)
				}
			}
		}
		return strings.Join(names, "；")
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return ""
		}
		return string(b)
	}
}

// ipOf 提交者 IP（仅记录展示，供组织者核对）。
func ipOf(c *gin.Context) string {
	return c.ClientIP()
}

// touch 更新提交的 UpdatedAt（覆盖/修改场景手动保存并刷新）。
// status 传 initialRecordStatus(coll)：搜集关掉审核时修改后直接仍算有效。
func touchResp(db *gorm.DB, resp *Response, values string, dedup string, status string) error {
	resp.Values = values
	resp.DedupValue = dedup
	resp.Status = status
	resp.ReviewNote = ""
	resp.UpdatedAt = time.Now()
	return db.Save(resp).Error
}
