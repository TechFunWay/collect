package collect

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"smallgo/server/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 标题长度上限。
const MaxTitleLen = 120

// 提交后提示语长度上限（展示在填写成功页）。
const MaxAfterMessageLen = 500

var dedupStrategies = map[string]bool{DedupAllow: true, DedupReject: true, DedupOverwrite: true}

type collectionPayload struct {
	Title         string     `json:"title"`
	Description   string     `json:"description"`
	Fields        []Field    `json:"fields"`
	Deadline      *time.Time `json:"deadline"`
	AllowEdit     *bool      `json:"allow_edit"`
	RequireReview *bool      `json:"require_review"`
	DedupField    string     `json:"dedup_field"`
	DedupStrategy string     `json:"dedup_strategy"`
	DedupScope    string     `json:"dedup_scope"`
	DedupDaily    bool       `json:"dedup_daily"`
	AfterMessage  string     `json:"after_message"`
}

// normalizeDedupScope 规范化判重范围：只认 unit，其余一律按全表判重（空）。
func normalizeDedupScope(s string) string {
	if strings.TrimSpace(s) == DedupScopeUnit {
		return DedupScopeUnit
	}
	return ""
}

// normalizeAfterMessage 校验提交后提示语：仅去首尾空白，内部换行保留。
func normalizeAfterMessage(s string) (string, error) {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > MaxAfterMessageLen {
		return "", fmt.Errorf("提交后提示过长（最多 %d 字）", MaxAfterMessageLen)
	}
	return s, nil
}

// handleListCollections 当前用户的搜集列表（倒序，带已填份数）。
func handleListCollections(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var colls []Collection
		if err := db.Where("user_id = ?", currentUserID(c)).Order("id DESC").Find(&colls).Error; err != nil {
			response.ErrorInternal(c, "查询失败")
			return
		}

		type counted struct {
			CollectionID uint
			N            int64
		}
		var counts []counted
		db.Model(&Response{}).
			Select("collection_id, COUNT(*) as n").
			Where("collection_id IN ?", collectionIDs(colls)).
			Group("collection_id").Scan(&counts)
		byID := map[uint]int64{}
		for _, cnt := range counts {
			byID[cnt.CollectionID] = cnt.N
		}

		items := make([]Collection, 0, len(colls))
		for i := range colls {
			colls[i].ResponseCount = byID[colls[i].ID]
			items = append(items, colls[i])
		}
		response.Success(c, gin.H{"items": items})
	}
}

func collectionIDs(colls []Collection) []uint {
	ids := make([]uint, 0, len(colls))
	for _, coll := range colls {
		ids = append(ids, coll.ID)
	}
	return ids
}

// handleCreateCollection 创建搜集：字段规范化、判重设置校验、生成分享令牌。
func handleCreateCollection(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req collectionPayload
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求格式不正确")
			return
		}

		fields, title, dedupField, dedupStrategy, err := validatePayloadWithDB(db, currentUserID(c), req)
		if err != nil {
			response.ErrorBadRequest(c, err.Error())
			return
		}
		afterMessage, aerr := normalizeAfterMessage(req.AfterMessage)
		if aerr != nil {
			response.ErrorBadRequest(c, aerr.Error())
			return
		}
		fieldsJSON, _ := json.Marshal(fields)

		coll := Collection{
			UserID:        currentUserID(c),
			Token:         newShareToken(),
			Title:         title,
			Description:   req.Description,
			Fields:        string(fieldsJSON),
			Status:        StatusOpen,
			Deadline:      req.Deadline,
			AllowEdit:     req.AllowEdit == nil || *req.AllowEdit,
			RequireReview: req.RequireReview == nil || *req.RequireReview,
			DedupField:    dedupField,
			DedupStrategy: dedupStrategy,
			DedupScope:    normalizeDedupScope(req.DedupScope),
			DedupDaily:    req.DedupDaily,
			AfterMessage:  afterMessage,
		}
		if err := db.Create(&coll).Error; err != nil {
			response.ErrorInternal(c, "创建失败")
			return
		}
		// GORM 对带 default:true 的布尔列会跳过零值（false）并把结构体字段回填成
		// true，所以这里不能看 coll.RequireReview，要按请求里的意图判断。
		if req.RequireReview != nil && !*req.RequireReview {
			if err := db.Exec("UPDATE collections SET require_review = ? WHERE id = ?", false, coll.ID).Error; err != nil {
				response.ErrorInternal(c, "创建失败")
				return
			}
			coll.RequireReview = false
		}
		coll.ResponseCount = 0
		coll.FieldsList = fields
		response.Success(c, coll)
	}
}

// validatePayload 通用于创建与更新的字段/判重校验，返回规范化结果。
func validatePayload(req collectionPayload) ([]Field, string, string, string, error) {
	return validatePayloadWithDB(nil, 0, req)
}

// validatePayloadWithDB 带数据集快照的校验：字段关联了数据集时，
// 把该数据集当前的条目填进 Options 再走常规校验。
//
// db 为 nil 时退化为纯字段校验（单测与内部复用场景）。
func validatePayloadWithDB(db *gorm.DB, userID uint, req collectionPayload) ([]Field, string, string, string, error) {
	title := req.Title
	if len([]rune(title)) == 0 || len([]rune(title)) > MaxTitleLen {
		return nil, "", "", "", fmt.Errorf("标题不能为空且不超过 %d 字", MaxTitleLen)
	}
	fieldsIn := req.Fields
	if db != nil && userID != 0 {
		fieldsIn = applyDatasetOptions(db, userID, fieldsIn)
	}
	fields, err := NormalizeFields(fieldsIn)
	if err != nil {
		return nil, "", "", "", err
	}

	strategy := req.DedupStrategy
	if strategy == "" {
		strategy = DedupAllow
	}
	if !dedupStrategies[strategy] {
		return nil, "", "", "", fmt.Errorf("重复写入策略无效")
	}
	dedupField := req.DedupField
	if dedupField != "" {
		f := FindField(fields, dedupField)
		if f == nil {
			return nil, "", "", "", fmt.Errorf("判重字段不存在")
		}
		if f.Type == FieldFile || f.Type == FieldTextarea || f.Type == FieldMultiselect {
			return nil, "", "", "", fmt.Errorf("判重字段不能是附件、多行文本或多选类型")
		}
	} else {
		dedupField = ""
		strategy = DedupAllow
	}
	return fields, title, dedupField, strategy, nil
}

// handleGetCollection 搜集详情（含实时已填份数、解析后的字段定义与分享链接基址）。
func handleGetCollection(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		coll, ok := collectionForOrganizer(db, c, "id")
		if !ok {
			return
		}
		coll.ResponseCount = responseCount(db, coll.ID)
		if fields, err := ParseFields(coll.Fields); err == nil {
			coll.FieldsList = fields
		}
		// 分享链接基址：网关域上换成应用直连地址，队员（没有 NAS 账号）才打得开。
		coll.ShareBase, _, _ = shareLinkBase(c, db)
		response.Success(c, coll)
	}
}

// handleUpdateCollection 编辑搜集：已有提交时字段与判重设置冻结，
// 仅标题/说明/截止时间/允许修改可改。
func handleUpdateCollection(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		coll, ok := collectionForOrganizer(db, c, "id")
		if !ok {
			return
		}

		var req map[string]json.RawMessage
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求格式不正确")
			return
		}
		if len(req) == 0 {
			response.ErrorBadRequest(c, "没有要修改的内容")
			return
		}

		locked := collectionLocked(db, coll.ID)

		// 字段定义与判重设置：锁定时若请求里带了这些键，直接拒绝。
		structural := req["fields"] != nil || req["dedup_field"] != nil || req["dedup_strategy"] != nil ||
			req["dedup_scope"] != nil || req["dedup_daily"] != nil
		if locked && structural {
			response.Error(c, 409, 40901, "已有提交，字段定义已锁定，不能再修改字段与判重设置")
			return
		}

		updates := map[string]interface{}{}
		if raw, ok := req["title"]; ok {
			var title string
			if json.Unmarshal(raw, &title) != nil || title == "" || len([]rune(title)) > MaxTitleLen {
				response.ErrorBadRequest(c, "标题不能为空且不超过 120 字")
				return
			}
			updates["title"] = title
		}
		if raw, ok := req["description"]; ok {
			var desc string
			if json.Unmarshal(raw, &desc) != nil {
				response.ErrorBadRequest(c, "说明格式不正确")
				return
			}
			updates["description"] = desc
		}
		if raw, ok := req["deadline"]; ok {
			var dl *time.Time
			if json.Unmarshal(raw, &dl) != nil {
				response.ErrorBadRequest(c, "截止时间格式不正确")
				return
			}
			updates["deadline"] = dl
		}
		if raw, ok := req["allow_edit"]; ok {
			var allow bool
			if json.Unmarshal(raw, &allow) != nil {
				response.ErrorBadRequest(c, "允许修改格式不正确")
				return
			}
			updates["allow_edit"] = allow
		}
		if raw, ok := req["require_review"]; ok {
			var requireReview bool
			if json.Unmarshal(raw, &requireReview) != nil {
				response.ErrorBadRequest(c, "审核开关格式不正确")
				return
			}
			updates["require_review"] = requireReview
		}
		if raw, ok := req["dedup_scope"]; ok {
			var scope string
			if json.Unmarshal(raw, &scope) != nil {
				response.ErrorBadRequest(c, "判重范围格式不正确")
				return
			}
			updates["dedup_scope"] = normalizeDedupScope(scope)
		}
		if raw, ok := req["dedup_daily"]; ok {
			var daily bool
			if json.Unmarshal(raw, &daily) != nil {
				response.ErrorBadRequest(c, "按天判重格式不正确")
				return
			}
			updates["dedup_daily"] = daily
		}
		if raw, ok := req["status"]; ok {
			var status string
			if json.Unmarshal(raw, &status) != nil || (status != StatusOpen && status != StatusClosed) {
				response.ErrorBadRequest(c, "状态无效")
				return
			}
			updates["status"] = status
		}
		if raw, ok := req["after_message"]; ok {
			var msg string
			if json.Unmarshal(raw, &msg) != nil {
				response.ErrorBadRequest(c, "提交后提示格式不正确")
				return
			}
			msg, aerr := normalizeAfterMessage(msg)
			if aerr != nil {
				response.ErrorBadRequest(c, aerr.Error())
				return
			}
			updates["after_message"] = msg
		}
		if !locked && structural {
			var fieldsPayload struct {
				Fields        []Field `json:"fields"`
				DedupField    string  `json:"dedup_field"`
				DedupStrategy string  `json:"dedup_strategy"`
			}
			if err := unmarshalInto(req, &fieldsPayload); err != nil {
				response.ErrorBadRequest(c, "字段定义格式不正确")
				return
			}
			payload := collectionPayload{
				Title:         coll.Title,
				Fields:        fieldsPayload.Fields,
				DedupField:    fieldsPayload.DedupField,
				DedupStrategy: fieldsPayload.DedupStrategy,
			}
			fields, _, dedupField, dedupStrategy, err := validatePayloadWithDB(db, currentUserID(c), payload)
			if err != nil {
				response.ErrorBadRequest(c, err.Error())
				return
			}
			fieldsJSON, _ := json.Marshal(fields)
			updates["fields"] = string(fieldsJSON)
			updates["dedup_field"] = dedupField
			updates["dedup_strategy"] = dedupStrategy
		}

		if err := db.Model(coll).Updates(updates).Error; err != nil {
			response.ErrorInternal(c, "保存失败")
			return
		}
		coll.ResponseCount = responseCount(db, coll.ID)
		response.Success(c, coll)
	}
}

// unmarshalInto 把整个请求 map 重新编码后绑定到目标结构（复用 json 标签）。
func unmarshalInto(req map[string]json.RawMessage, target interface{}) error {
	data, err := json.Marshal(req)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

// handleDeleteCollection 软删除搜集；提交与附件保留到回收站彻底删除时再清理。
func handleDeleteCollection(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		coll, ok := collectionForOrganizer(db, c, "id")
		if !ok {
			return
		}
		if err := db.Delete(coll).Error; err != nil {
			response.ErrorInternal(c, "删除失败")
			return
		}
		response.Success(c, nil)
	}
}

// handleResetToken 重置分享令牌：旧链接立即失效。
func handleResetToken(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		coll, ok := collectionForOrganizer(db, c, "id")
		if !ok {
			return
		}
		token := newShareToken()
		if err := db.Model(coll).Update("token", token).Error; err != nil {
			response.ErrorInternal(c, "重置失败")
			return
		}
		coll.Token = token
		response.Success(c, gin.H{"token": coll.Token})
	}
}
