package collect

import (
	"testing"

	"smallgo/server/database"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// TestRenameMailPasswordKey 覆盖 v0.1.1 迁移：旧键 mail_password 改名
// smtp_auth_code 且值保留；新旧键并存时保留新键删旧键。
func TestRenameMailPasswordKey(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.Exec("CREATE TABLE system_configs (id integer PRIMARY KEY AUTOINCREMENT, user_id integer DEFAULT 0, key text NOT NULL, value text, public numeric DEFAULT false, created_at datetime, updated_at datetime)").Error; err != nil {
		t.Fatalf("create table: %v", err)
	}
	rows := []struct {
		userID     uint
		key, value string
	}{
		{1, "mail_password", "auth-code-old"},
		{2, "mail_password", "auth-code-user2"},
		{3, "smtp_auth_code", "auth-code-new"},
		{3, "mail_password", "auth-code-dup"},
	}
	for _, r := range rows {
		if err := db.Exec("INSERT INTO system_configs (user_id, key, value) VALUES (?, ?, ?)", r.userID, r.key, r.value).Error; err != nil {
			t.Fatalf("seed row: %v", err)
		}
	}

	if err := renameMailPasswordKey(db); err != nil {
		t.Fatalf("rename: %v", err)
	}

	var n int64
	db.Table("system_configs").Where("key = ?", "mail_password").Count(&n)
	if n != 0 {
		t.Fatalf("mail_password rows left: %d", n)
	}

	type row struct {
		UserID uint
		Value  string
	}
	var got []row
	db.Table("system_configs").Select("user_id, value").Where("key = ?", "smtp_auth_code").Order("user_id").Scan(&got)
	want := map[uint]string{1: "auth-code-old", 2: "auth-code-user2", 3: "auth-code-new"}
	if len(got) != len(want) {
		t.Fatalf("smtp_auth_code rows = %d, want %d", len(got), len(want))
	}
	for _, r := range got {
		if want[r.UserID] != r.Value {
			t.Fatalf("user %d value = %q, want %q", r.UserID, r.Value, want[r.UserID])
		}
	}

	// 注册表里确实挂着这条迁移
	found := false
	for _, u := range database.Upgrades {
		if u.Version == "0.1.1" {
			found = true
		}
	}
	if !found {
		t.Fatalf("upgrade 0.1.1 not registered")
	}
}
