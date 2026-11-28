package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"smallgo/server/database"
	"smallgo/server/sysconfig"
)

func registerApprovalUser(t *testing.T, r http.Handler, username, password string) (string, uint, string) {
	t.Helper()
	w := doJSON(r, http.MethodPost, "/api/auth/register", "", map[string]string{"username": username, "password": password})
	if w.Code != http.StatusOK {
		t.Fatalf("register %s: %d %s", username, w.Code, w.Body.String())
	}
	data := decode(t, w)["data"].(map[string]interface{})
	user := data["user"].(map[string]interface{})
	return data["token"].(string), uint(user["id"].(float64)), user["approval_status"].(string)
}

func TestRegistrationApprovalFlow(t *testing.T) {
	r, _, _ := setupTestRouter(t)
	adminToken, adminID, adminStatus := registerApprovalUser(t, r, "admin", "secret123")
	if adminStatus != database.UserApprovalApproved {
		t.Fatalf("first user approval = %q, want approved", adminStatus)
	}
	if w := doJSON(r, http.MethodPut, "/api/configs", adminToken, map[string]string{"key": "register_need_approval", "value": "true"}); w.Code != http.StatusOK {
		t.Fatalf("enable registration approval: %d %s", w.Code, w.Body.String())
	}

	pendingToken, pendingID, pendingStatus := registerApprovalUser(t, r, "pending", "secret123")
	if pendingStatus != database.UserApprovalPending {
		t.Fatalf("new user approval = %q, want pending", pendingStatus)
	}
	login := doJSON(r, http.MethodPost, "/api/auth/login", "", map[string]string{"username": "pending", "password": "secret123"})
	if login.Code != http.StatusOK {
		t.Fatalf("pending login: %d %s", login.Code, login.Body.String())
	}
	loginData := decode(t, login)["data"].(map[string]interface{})
	if loginData["token"].(string) == "" || loginData["user"].(map[string]interface{})["approval_status"] != database.UserApprovalPending {
		t.Fatalf("pending login payload = %v", loginData)
	}
	pendingToken = loginData["token"].(string)

	check := doJSON(r, http.MethodGet, "/api/auth/check", pendingToken, nil)
	checkData := decode(t, check)["data"].(map[string]interface{})
	if check.Code != http.StatusOK || checkData["authenticated"] != true || checkData["require_login"] != true || checkData["user"].(map[string]interface{})["approval_status"] != database.UserApprovalPending {
		t.Fatalf("pending auth check = %d %v", check.Code, checkData)
	}
	bootstrap := doJSON(r, http.MethodGet, "/api/bootstrap", pendingToken, nil)
	bootstrapData := decode(t, bootstrap)["data"].(map[string]interface{})
	if bootstrap.Code != http.StatusOK || bootstrapData["auth"].(map[string]interface{})["require_login"] != true {
		t.Fatalf("pending bootstrap = %d %v", bootstrap.Code, bootstrapData)
	}
	if _, exists := bootstrapData["configs"].(map[string]interface{})["require_login"]; exists {
		t.Fatalf("bootstrap leaked deprecated require_login: %v", bootstrapData["configs"])
	}
	if w := doJSON(r, http.MethodPost, "/api/auth/logout", pendingToken, nil); w.Code != http.StatusOK {
		t.Fatalf("pending logout: %d %s", w.Code, w.Body.String())
	}

	protected := doJSON(r, http.MethodGet, "/api/collect/records", pendingToken, nil)
	if protected.Code != http.StatusForbidden || decode(t, protected)["message"] != "账号待审核，请联系管理员" {
		t.Fatalf("pending protected API = %d %s", protected.Code, protected.Body.String())
	}

	users := doJSON(r, http.MethodGet, "/api/users", adminToken, nil)
	if users.Code != http.StatusOK {
		t.Fatalf("admin user list: %d %s", users.Code, users.Body.String())
	}
	foundPending := false
	for _, raw := range decode(t, users)["data"].(map[string]interface{})["items"].([]interface{}) {
		item := raw.(map[string]interface{})
		if uint(item["id"].(float64)) == pendingID {
			foundPending = true
			if item["approval_status"] != database.UserApprovalPending {
				t.Fatalf("user list pending status = %v", item["approval_status"])
			}
		}
	}
	if !foundPending {
		t.Fatal("pending user missing from admin user list")
	}

	if w := doJSON(r, http.MethodPut, fmt.Sprintf("/api/users/%d/approval", pendingID), pendingToken, map[string]string{"status": "approved"}); w.Code != http.StatusForbidden {
		t.Fatalf("non-admin approval = %d, want 403", w.Code)
	}
	if w := doJSON(r, http.MethodPut, fmt.Sprintf("/api/users/%d/approval", pendingID), adminToken, map[string]string{"status": "approved"}); w.Code != http.StatusOK {
		t.Fatalf("admin approve: %d %s", w.Code, w.Body.String())
	}
	if w := doJSON(r, http.MethodGet, "/api/collect/records", pendingToken, nil); w.Code != http.StatusOK {
		t.Fatalf("approved protected API = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	me := doJSON(r, http.MethodGet, "/api/auth/me", pendingToken, nil)
	if me.Code != http.StatusOK || decode(t, me)["data"].(map[string]interface{})["approval_status"] != database.UserApprovalApproved {
		t.Fatalf("approved current user = %d %s", me.Code, me.Body.String())
	}

	rejectedToken, rejectedID, rejectedStatus := registerApprovalUser(t, r, "rejected", "secret123")
	if rejectedStatus != database.UserApprovalPending {
		t.Fatalf("second pending approval = %q", rejectedStatus)
	}
	if w := doJSON(r, http.MethodPut, fmt.Sprintf("/api/users/%d/approval", rejectedID), adminToken, map[string]string{"status": "rejected"}); w.Code != http.StatusOK {
		t.Fatalf("admin reject: %d %s", w.Code, w.Body.String())
	}
	rejectedLogin := doJSON(r, http.MethodPost, "/api/auth/login", "", map[string]string{"username": "rejected", "password": "secret123"})
	if rejectedLogin.Code != http.StatusOK {
		t.Fatalf("rejected login: %d %s", rejectedLogin.Code, rejectedLogin.Body.String())
	}
	rejectedData := decode(t, rejectedLogin)["data"].(map[string]interface{})
	rejectedToken = rejectedData["token"].(string)
	if rejectedData["user"].(map[string]interface{})["approval_status"] != database.UserApprovalRejected {
		t.Fatalf("rejected login payload = %v", rejectedData)
	}
	rejectedProtected := doJSON(r, http.MethodGet, "/api/collect/records", rejectedToken, nil)
	if rejectedProtected.Code != http.StatusForbidden || decode(t, rejectedProtected)["message"] != "账号审核未通过，请联系管理员" {
		t.Fatalf("rejected protected API = %d %s", rejectedProtected.Code, rejectedProtected.Body.String())
	}
	if w := doJSON(r, http.MethodGet, "/api/auth/check", rejectedToken, nil); w.Code != http.StatusOK {
		t.Fatalf("rejected auth check should remain available: %d", w.Code)
	}

	if w := doJSON(r, http.MethodPut, fmt.Sprintf("/api/users/%d/approval", rejectedID), adminToken, map[string]string{"status": "pending"}); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid approval status = %d, want 400", w.Code)
	}
	if w := doJSON(r, http.MethodPut, fmt.Sprintf("/api/users/%d/approval", adminID), adminToken, map[string]string{"status": "rejected"}); w.Code != http.StatusBadRequest {
		t.Fatalf("rejecting last admin = %d, want 400", w.Code)
	}
}

func TestRegistrationApprovalDisabledByDefault(t *testing.T) {
	r, _, _ := setupTestRouter(t)
	registerApprovalUser(t, r, "admin", "secret123")
	_, _, status := registerApprovalUser(t, r, "normal", "secret123")
	if status != database.UserApprovalApproved {
		t.Fatalf("default registration approval = %q, want approved", status)
	}
}

func TestDeprecatedRequireLoginHiddenAndCheckAuthForced(t *testing.T) {
	r, db, _ := setupTestRouter(t)
	if err := db.Create(&database.SystemConfig{UserID: 0, Key: "require_login", Value: "false", Public: true}).Error; err != nil {
		t.Fatalf("seed deprecated config: %v", err)
	}
	adminToken, _, _ := registerApprovalUser(t, r, "admin", "secret123")

	bootstrap := doJSON(r, http.MethodGet, "/api/bootstrap", "", nil)
	if bootstrap.Code != http.StatusOK {
		t.Fatalf("bootstrap: %d %s", bootstrap.Code, bootstrap.Body.String())
	}
	data := decode(t, bootstrap)["data"].(map[string]interface{})
	if data["auth"].(map[string]interface{})["require_login"] != true {
		t.Fatalf("require_login must be fixed true: %v", data["auth"])
	}
	if _, exists := data["configs"].(map[string]interface{})["require_login"]; exists {
		t.Fatalf("deprecated require_login leaked in bootstrap: %v", data["configs"])
	}
	for _, path := range []string{"/api/configs/public", "/api/configs/system", "/api/configs/meta"} {
		w := doJSON(r, http.MethodGet, path, adminToken, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "require_login") {
			t.Fatalf("%s leaked deprecated require_login: %s", path, w.Body.String())
		}
	}
	if _, err := sysconfig.GetConfig(db, "require_login", 0); err == nil {
		t.Fatal("deprecated require_login must not be readable")
	}
}

func TestFnOSRegistrationUsesApprovalPolicy(t *testing.T) {
	r, db := setupFnOSTestRouter(t)
	if err := sysconfig.UpdateConfig(db, "register_need_approval", "true", 0); err != nil {
		t.Fatalf("enable approval: %v", err)
	}
	const base = "/app/techfunway-collect/api/auth/fnos"
	first := doFnOSJSON(r, http.MethodPost, base+"/bind", "1000", "nas-admin", map[string]string{
		"mode": "register", "username": "gateway-admin", "password": "secret123",
	})
	if first.Code != http.StatusOK {
		t.Fatalf("first fnos bind: %d %s", first.Code, first.Body.String())
	}
	firstUser := decode(t, first)["data"].(map[string]interface{})["user"].(map[string]interface{})
	if firstUser["approval_status"] != database.UserApprovalApproved {
		t.Fatalf("first fnos user approval = %v", firstUser["approval_status"])
	}
	second := doFnOSJSON(r, http.MethodPost, base+"/bind", "1001", "nas-user", map[string]string{
		"mode": "register", "username": "gateway-user", "password": "secret123",
	})
	if second.Code != http.StatusOK {
		t.Fatalf("second fnos bind: %d %s", second.Code, second.Body.String())
	}
	secondUser := decode(t, second)["data"].(map[string]interface{})["user"].(map[string]interface{})
	if secondUser["approval_status"] != database.UserApprovalPending {
		t.Fatalf("second fnos user approval = %v", secondUser["approval_status"])
	}
}
