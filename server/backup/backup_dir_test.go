package backup

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"smallgo/server/sysconfig"
)

// TestValidateDir 目录校验：绝对路径、不能是文件、必须可写。
func TestValidateDir(t *testing.T) {
	base := t.TempDir()

	t.Run("合法目录会创建并可写", func(t *testing.T) {
		target := filepath.Join(base, "a", "b", "backups")
		got, err := ValidateDir(target)
		if err != nil {
			t.Fatalf("应通过：%v", err)
		}
		if got != target {
			t.Fatalf("返回路径 = %q，期望 %q", got, target)
		}
		if info, err := os.Stat(target); err != nil || !info.IsDir() {
			t.Fatalf("目录应已创建：%v", err)
		}
		// 探针文件必须被清掉
		if _, err := os.Stat(filepath.Join(target, ".write_probe")); !os.IsNotExist(err) {
			t.Fatal("探针文件未清理")
		}
	})

	t.Run("空路径拒绝", func(t *testing.T) {
		if _, err := ValidateDir("   "); err == nil {
			t.Fatal("空路径应报错")
		}
	})

	t.Run("相对路径拒绝", func(t *testing.T) {
		_, err := ValidateDir("backups/sub")
		if err == nil || !strings.Contains(err.Error(), "绝对路径") {
			t.Fatalf("相对路径应报错，实际：%v", err)
		}
	})

	t.Run("根目录拒绝", func(t *testing.T) {
		if _, err := ValidateDir("/"); err == nil {
			t.Fatal("根目录应报错")
		}
	})

	t.Run("指向文件时拒绝", func(t *testing.T) {
		f := filepath.Join(base, "note.txt")
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := ValidateDir(f)
		if err == nil || !strings.Contains(err.Error(), "文件") {
			t.Fatalf("指向文件应报错，实际：%v", err)
		}
	})
}

// TestBackupDirConfig 切换备份目录后，新建的备份落在新目录，旧备份留在原地。
func TestBackupDirConfig(t *testing.T) {
	r, db, dataDir := setup(t)

	// 默认目录先建一份备份
	postJSON(t, r, "/api/backups", nil)
	oldItems, err := ListIn(defaultDir(dataDir))
	if err != nil || len(oldItems) != 1 {
		t.Fatalf("默认目录应有 1 份备份：%v, %d", err, len(oldItems))
	}

	// 切到自定义目录
	custom := filepath.Join(t.TempDir(), "mybackups")
	resp := putJSON(t, r, "/api/backups/dir", map[string]string{"dir": custom})
	if resp.Code != http.StatusOK {
		t.Fatalf("设置目录失败：%d %s", resp.Code, resp.Body.String())
	}
	var parsed map[string]interface{}
	_ = json.Unmarshal(resp.Body.Bytes(), &parsed)
	data, _ := parsed["data"].(map[string]interface{})
	if data["dir"] != custom {
		t.Fatalf("返回目录 = %v，期望 %s", data["dir"], custom)
	}
	// 旧目录里已有 1 份，提示里要带上这个数量
	if n, _ := data["old_backup_count"].(float64); int(n) != 1 {
		t.Fatalf("old_backup_count = %v，期望 1", data["old_backup_count"])
	}

	// 新备份应落在自定义目录
	postJSON(t, r, "/api/backups", nil)
	newItems, err := ListIn(custom)
	if err != nil || len(newItems) != 1 {
		t.Fatalf("自定义目录应有 1 份备份：%v, %d", err, len(newItems))
	}
	// 旧目录保持 1 份（不自动迁移）
	still, _ := ListIn(defaultDir(dataDir))
	if len(still) != 1 {
		t.Fatalf("旧目录应仍有 1 份（手动迁移），实际 %d", len(still))
	}

	// 配置已持久化
	v, err := sysconfig.GetConfig(db, "backup_dir", 0)
	if err != nil || v != custom {
		t.Fatalf("配置未持久化：%q %v", v, err)
	}
}

// TestBackupDirResetToDefault 传空串恢复默认目录。
func TestBackupDirResetToDefault(t *testing.T) {
	r, _, dataDir := setup(t)
	custom := filepath.Join(t.TempDir(), "custom")
	putJSON(t, r, "/api/backups/dir", map[string]string{"dir": custom})
	resp := putJSON(t, r, "/api/backups/dir", map[string]string{"dir": ""})
	if resp.Code != http.StatusOK {
		t.Fatalf("恢复默认失败：%d", resp.Code)
	}
	var parsed map[string]interface{}
	_ = json.Unmarshal(resp.Body.Bytes(), &parsed)
	data, _ := parsed["data"].(map[string]interface{})
	if data["dir"] != defaultDir(dataDir) {
		t.Fatalf("应恢复默认目录，实际 %v", data["dir"])
	}
}

// TestBackupDirInvalidRejected 非法目录不能保存。
func TestBackupDirInvalidRejected(t *testing.T) {
	r, _, _ := setup(t)
	for _, bad := range []string{"relative/path", "/"} {
		resp := putJSON(t, r, "/api/backups/dir", map[string]string{"dir": bad})
		if resp.Code != http.StatusBadRequest {
			t.Fatalf("目录 %q 应被拒绝，实际 %d %s", bad, resp.Code, resp.Body.String())
		}
	}
}

// TestDefaultDirIsAbsolute 默认目录必须是绝对路径。
//
// 数据目录可以是相对路径（启动参数常传 ./demo-data-8912），而自定义目录要求
// 绝对路径；若默认目录返回相对路径，用户从下拉选中默认目录保存时会被后端拒绝。
func TestDefaultDirIsAbsolute(t *testing.T) {
	// 相对数据目录也要推出绝对路径
	got := defaultDir("demo-data-8912")
	if !filepath.IsAbs(got) {
		t.Fatalf("默认目录应为绝对路径，实际 %q", got)
	}
	if !strings.HasSuffix(got, "demo-data-8912/backups") {
		t.Fatalf("默认目录应以 demo-data-8912/backups 结尾，实际 %q", got)
	}
	// 绝对数据目录保持不变
	if got2 := defaultDir("/vol1/@appdata/techfunway-collect"); got2 != "/vol1/@appdata/techfunway-collect/backups" {
		t.Fatalf("绝对数据目录推导错误：%q", got2)
	}
}

// TestCandidatesIncludesDefault 候选列表至少包含默认目录，且路径唯一。
func TestCandidatesIncludesDefault(t *testing.T) {
	dataDir := "/vol1/@appdata/techfunway-collect"
	list := Candidates(dataDir)
	if len(list) == 0 {
		t.Fatal("候选不能为空")
	}
	seen := map[string]bool{}
	for _, c := range list {
		if seen[c.Path] {
			t.Fatalf("候选重复：%s", c.Path)
		}
		seen[c.Path] = true
	}
	if !seen[defaultDir(dataDir)] {
		t.Fatalf("候选应含默认目录 %s", defaultDir(dataDir))
	}
	// 飞牛环境应推出 /vol1/<包名> 共享目录
	if !seen["/vol1/techfunway-collect"] {
		t.Fatalf("飞牛环境应含共享目录候选，实际：%+v", list)
	}
}

// ---- 测试辅助 ----

func postJSON(t *testing.T, r interface {
	ServeHTTP(http.ResponseWriter, *http.Request)
}, path string, body interface{}) *httptest.ResponseRecorder {
	t.Helper()
	return doJSON(t, r, http.MethodPost, path, body)
}

func putJSON(t *testing.T, r interface {
	ServeHTTP(http.ResponseWriter, *http.Request)
}, path string, body interface{}) *httptest.ResponseRecorder {
	t.Helper()
	return doJSON(t, r, http.MethodPut, path, body)
}

func doJSON(t *testing.T, r interface {
	ServeHTTP(http.ResponseWriter, *http.Request)
}, method, path string, body interface{}) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == nil {
		reader = strings.NewReader("")
	} else {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reader = strings.NewReader(string(raw))
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}
