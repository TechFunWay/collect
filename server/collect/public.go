package collect

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"smallgo/server/realtime"
	"smallgo/server/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// handlePublicView 公开表单视图：只含填写者需要的信息，不暴露判重设置等组织者配置。
func handlePublicView(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		coll, err := findCollectionByToken(db, c.Param("token"))
		if err != nil {
			response.ErrorNotFound(c, "搜集不存在或链接已失效")
			return
		}
		fields, perr := ParseFields(coll.Fields)
		if perr != nil {
			response.ErrorInternal(c, "字段定义损坏")
			return
		}
		status := coll.Status
		if status == StatusOpen && coll.Deadline != nil && time.Now().After(*coll.Deadline) {
			status = "expired"
		}
		response.Success(c, gin.H{
			"title":          coll.Title,
			"description":    coll.Description,
			"fields":         fields,
			"status":         status,
			"deadline":       coll.Deadline,
			"allow_edit":     coll.AllowEdit,
			"require_review": coll.RequireReview,
			"after_message":  coll.AfterMessage,
		})
	}
}

// submitRequest 提交/修改请求体。
type submitRequest struct {
	Values map[string]interface{} `json:"values" binding:"required"`
}

var errOverwriteApproved = errors.New("approved response cannot be overwritten")

type overwriteFilesError struct {
	err error
}

func (e *overwriteFilesError) Error() string { return e.err.Error() }
func (e *overwriteFilesError) Unwrap() error { return e.err }

// handlePublicSubmit 免登录提交：值校验 → 判重策略 → 附件落位 → 实时通知。
func handlePublicSubmit(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		coll, err := findCollectionByToken(db, c.Param("token"))
		if err != nil {
			response.ErrorNotFound(c, "搜集不存在或链接已失效")
			return
		}
		if reason := closedReason(coll); reason != "" {
			response.ErrorForbidden(c, reason)
			return
		}

		fields, perr := ParseFields(coll.Fields)
		if perr != nil {
			response.ErrorInternal(c, "字段定义损坏")
			return
		}

		var req submitRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求格式不正确")
			return
		}
		doPublicSubmit(c, db, coll, fields, req, nil)
	}
}

// doPublicSubmit 提交主体。unit 非空表示这是扫码提交（会记下 unit_id，并按
// 「维度组合 + 判重字段」判重）。普通链接提交传 nil。
func doPublicSubmit(c *gin.Context, db *gorm.DB, coll *Collection, fields []Field, req submitRequest, unit *Unit) {
	{
		if reason := closedReason(coll); reason != "" {
			response.ErrorForbidden(c, reason)
			return
		}
		values, verr := normalizeValues(fields, req.Values)
		if verr != nil {
			response.ErrorBadRequest(c, verr.Error())
			return
		}
		valuesJSON, _ := json.Marshal(values)
		dv := dedupValue(coll, fields, values)
		// 按维度组合判重：判重值带上维度组合的标签，这样每个产品各自独立判重，
		// 而不是全表共用一个判重值（否则第二个产品提交就会被当成重复）。
		if unit != nil && dv != "" && coll.DedupScope == DedupScopeUnit {
			dv = "unit:" + unit.Code + "|" + dv
		}
		// 按天判重：判重值再带上日期，同一天只能交一条，第二天可以再交。
		if dv != "" && coll.DedupDaily {
			dv = "day:" + time.Now().Format("2006-01-02") + "|" + dv
		}

		strategy := coll.DedupStrategy
		if dv == "" {
			strategy = DedupAllow
		}

		if strategy == DedupReject {
			var n int64
			db.Model(&Response{}).Where("collection_id = ? AND dedup_value = ?", coll.ID, dv).Count(&n)
			if n > 0 {
				label := "内容"
				if f := FindField(fields, coll.DedupField); f != nil {
					label = f.Label
				}
				response.Error(c, 409, 40902, fmt.Sprintf("该「%s」已提交过，请勿重复填写", label))
				return
			}
		}

		if strategy == DedupOverwrite {
			var old Response
			err := db.Transaction(func(tx *gorm.DB) error {
				if err := tx.Where("collection_id = ? AND dedup_value = ?", coll.ID, dv).First(&old).Error; err != nil {
					return err
				}
				// 审核通过是冻结状态：即使组织者刚在外部把记录改为有效，也必须
				// 在本次覆盖事务内重新确认，避免检查后到写入前的竞态。
				// 关掉审核的搜集不走这条：那里的 valid 只是「提交即通过」的默认
				// 结果，不是人工冻结，覆盖策略照常生效。
				if coll.RequireReview && normalizeRecordStatus(old.Status) == RecordStatusValid {
					return errOverwriteApproved
				}
				if err := placeFiles(tx, coll.ID, &old, fields, values, true); err != nil {
					return &overwriteFilesError{err: err}
				}
				return touchResp(tx, &old, string(valuesJSON), dv, initialRecordStatus(coll))
			})
			switch {
			case errors.Is(err, errOverwriteApproved):
				response.ErrorForbidden(c, "该提交已审核通过，不能被覆盖")
				return
			case errors.Is(err, gorm.ErrRecordNotFound):
				// 没有同判重值的旧记录，走下方新建流程。
			case err != nil:
				var filesErr *overwriteFilesError
				if errors.As(err, &filesErr) {
					response.ErrorBadRequest(c, filesErr.err.Error())
				} else {
					response.ErrorInternal(c, "覆盖旧记录失败")
				}
				return
			default:
				publishCollect(coll, "overwritten")
				response.Success(c, gin.H{
					"response_id": old.ID,
					"edit_code":   old.EditCode,
					"overwritten": true,
				})
				return
			}
		}

		resp := Response{
			CollectionID: coll.ID,
			DedupValue:   dv,
			Status:       initialRecordStatus(coll),
			EditCode:     newEditCode(),
			SubmitterIP:  ipOf(c),
			SubmittedAt:  time.Now(),
		}
		if unit != nil {
			resp.UnitID = unit.ID
		}
		resp.Values = string(valuesJSON)
		if err := db.Create(&resp).Error; err != nil {
			response.ErrorInternal(c, "提交失败")
			return
		}
		if err := placeFiles(db, coll.ID, &resp, fields, values, false); err != nil {
			// 附件落位失败：硬删除这次提交并清理可能已落位的附件。
			_ = removeResponseFiles(db, coll.ID, resp.ID)
			db.Unscoped().Delete(&resp)
			response.ErrorBadRequest(c, err.Error())
			return
		}
		publishCollect(coll, "submitted")
		response.Success(c, gin.H{
			"response_id": resp.ID,
			"edit_code":   resp.EditCode,
		})
	}
}

// publishCollect 向组织者推送实时事件（新提交/覆盖/修改），汇总页据此刷新。
func publishCollect(coll *Collection, action string) {
	realtime.Publish(coll.UserID, "collect", gin.H{
		"collection_id": coll.ID,
		"action":        action,
	})
}

// handlePublicMine 凭码取回自己的提交（回显，兼作「查看」与「修改前回填」）。
// 只做 token + code 校验，不拦状态：能不能改由 handlePublicUpdateMine 判。
func handlePublicMine(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		coll, resp, ok := publicResponseForEdit(db, c)
		if !ok {
			return
		}
		returnMine(db, c, coll, resp)
	}
}

// handlePublicUpdateMine 凭修改码修改自己的提交：跳过判重，附件可换可删。
func handlePublicUpdateMine(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		coll, resp, ok := publicResponseForEdit(db, c)
		if !ok {
			return
		}
		fields, perr := ParseFields(coll.Fields)
		if perr != nil {
			response.ErrorInternal(c, "字段定义损坏")
			return
		}
		var req submitRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求格式不正确")
			return
		}
		doPublicUpdateMine(c, db, coll, fields, req, resp)
	}
}

// doPublicUpdateMine 修改提交主体，供普通链接与扫码两条路径共用。
func doPublicUpdateMine(c *gin.Context, db *gorm.DB, coll *Collection, fields []Field, req submitRequest, existing ...*Response) {
	{
		var resp *Response
		if len(existing) > 0 {
			resp = existing[0]
		}
		if resp == nil {
			var ok bool
			coll, resp, ok = publicResponseForEdit(db, c)
			if !ok {
				return
			}
		}
		if !coll.AllowEdit {
			response.ErrorForbidden(c, "该搜集未开放修改")
			return
		}
		// 免审核的搜集：提交即为有效，但填写者可以一直改，直到组织者关掉「允许修改」。
		// 需要审核的搜集：有效 = 已人工确认，冻结；待审/驳回仍可改。
		if coll.RequireReview && normalizeRecordStatus(resp.Status) == RecordStatusValid {
			response.ErrorForbidden(c, "该提交已审核通过，不能再修改")
			return
		}
		values, verr := normalizeValues(fields, req.Values)
		if verr != nil {
			response.ErrorBadRequest(c, verr.Error())
			return
		}
		valuesJSON, _ := json.Marshal(values)
		dv := dedupValue(coll, fields, values)

		if err := placeFiles(db, coll.ID, resp, fields, values, true); err != nil {
			response.ErrorBadRequest(c, err.Error())
			return
		}
		if err := touchResp(db, resp, string(valuesJSON), dv, initialRecordStatus(coll)); err != nil {
			response.ErrorInternal(c, "保存失败")
			return
		}
		publishCollect(coll, "updated")
		response.Success(c, gin.H{"response_id": resp.ID})
	}
}

// publicResponseForEdit 公开修改链路的公共校验：token + code 双重校验。
func publicResponseForEdit(db *gorm.DB, c *gin.Context) (*Collection, *Response, bool) {
	coll, err := findCollectionByToken(db, c.Param("token"))
	if err != nil {
		response.ErrorNotFound(c, "搜集不存在或链接已失效")
		return nil, nil, false
	}
	code := c.Query("code")
	if code == "" {
		response.ErrorBadRequest(c, "缺少修改码")
		return nil, nil, false
	}
	resp, err := findResponseByEditCode(db, coll.ID, code)
	if err != nil {
		response.ErrorNotFound(c, "修改码不正确，无法查看或修改")
		return nil, nil, false
	}
	return coll, resp, true
}

// returnMine 输出修改视图：完整值 + 附件清单（文件名可见，不提供下载）。
func returnMine(db *gorm.DB, c *gin.Context, coll *Collection, resp *Response) {
	fields, _ := ParseFields(coll.Fields)
	values := decodeValues(resp.Values)

	type attInfo struct {
		ID       uint   `json:"id"`
		FieldKey string `json:"field_key"`
		Name     string `json:"name"`
		Size     int64  `json:"size"`
	}
	var atts []Attachment
	db.Where("response_id = ?", resp.ID).Order("id ASC").Find(&atts)
	attList := make([]attInfo, 0, len(atts))
	for _, a := range atts {
		attList = append(attList, attInfo{ID: a.ID, FieldKey: a.FieldKey, Name: a.OriginalName, Size: a.Size})
	}

	response.Success(c, gin.H{
		"response_id":  resp.ID,
		"status":       normalizeRecordStatus(resp.Status),
		"review_note":  resp.ReviewNote,
		"values":       values,
		"fields":       fields,
		"attachments":  attList,
		"submitted_at": resp.SubmittedAt,
		"updated_at":   resp.UpdatedAt,
	})
}
