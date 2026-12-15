package collect

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"smallgo/server/response"
)

// 扫码短码的公开接口。
//
// 二维码里只有短码（如 /s/7Kd9mPq2），扫开后由这里反查出表单与维度组合，
// 把维度字段的取值预填给前端并告诉它哪些字段要锁定。
// 这样二维码短、可批量打印、换名字不用重印、停用即失效。

// handlePublicScanView 按短码返回表单视图（含预填与锁定信息）。
func handlePublicScanView(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, coll, err := findUnitByCode(db, c.Param("code"))
		if err != nil {
			response.ErrorNotFound(c, "二维码无效或已停用")
			return
		}
		if u.Status == UnitStatusDisabled {
			response.Error(c, 403, 40301, "该二维码已停用")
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
		locked := make([]string, 0, 4)
		for k := range lockedDimensionKeys(fields) {
			locked = append(locked, k)
		}
		response.Success(c, gin.H{
			"token":          coll.Token,
			"title":          coll.Title,
			"description":    coll.Description,
			"fields":         fields,
			"status":         status,
			"deadline":       coll.Deadline,
			"allow_edit":     coll.AllowEdit,
			"require_review": coll.RequireReview,
			"after_message":  coll.AfterMessage,
			"unit_code":      u.Code,
			"unit_label":     u.Label,
			"prefill":        unitPrefill(u),
			"locked_fields":  locked,
		})
	}
}

// handlePublicScanSubmit 扫码页提交：与普通提交相同，但会记下 unit_id，
// 并且强制用维度组合的取值覆盖被锁定字段，防止绕过前端改数据。
func handlePublicScanSubmit(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, coll, err := findUnitByCode(db, c.Param("code"))
		if err != nil {
			response.ErrorNotFound(c, "二维码无效或已停用")
			return
		}
		if u.Status == UnitStatusDisabled {
			response.Error(c, 403, 40301, "该二维码已停用")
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
		// 锁定字段一律以维度组合为准，不信任前端传上来的值
		prefill := unitPrefill(u)
		for k := range lockedDimensionKeys(fields) {
			if v, ok := prefill[k]; ok {
				req.Values[k] = v
			}
		}
		doPublicSubmit(c, db, coll, fields, req, u)
	}
}

// handlePublicScanMine 扫码页凭修改码查看自己的提交。
func handlePublicScanMine(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, _, err := findUnitByCode(db, c.Param("code")); err != nil {
			response.ErrorNotFound(c, "二维码无效或已停用")
			return
		}
		handlePublicMine(db)(c)
	}
}

// handlePublicScanUpdateMine 扫码页凭修改码修改自己的提交。
func handlePublicScanUpdateMine(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, coll, err := findUnitByCode(db, c.Param("code"))
		if err != nil {
			response.ErrorNotFound(c, "二维码无效或已停用")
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
		prefill := unitPrefill(u)
		for k := range lockedDimensionKeys(fields) {
			if v, ok := prefill[k]; ok {
				req.Values[k] = v
			}
		}
		// 凭修改码定位这次提交，再走与普通链接一致的修改逻辑
		editCode := c.Query("code")
		if editCode == "" {
			response.ErrorBadRequest(c, "缺少修改码")
			return
		}
		resp, rerr := findResponseByEditCode(db, coll.ID, editCode)
		if rerr != nil {
			response.ErrorNotFound(c, "修改码不正确，无法查看或修改")
			return
		}
		doPublicUpdateMine(c, db, coll, fields, req, resp)
	}
}

// scanCodeOf 从请求里取短码，统一小写化处理前后的空白。
func scanCodeOf(c *gin.Context) string {
	return strings.TrimSpace(c.Param("code"))
}

var _ = scanCodeOf
