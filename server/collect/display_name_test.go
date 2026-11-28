package collect

import (
	"path/filepath"
	"testing"

	"smallgo/server/database"
	"smallgo/server/version"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestMigrateDefaultSiteTitle(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "旧默认英文名改为中文", value: "collect", want: version.DisplayName},
		{name: "保留管理员自定义标题", value: "我的搜集站", want: "我的搜集站"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "display-name-test.db")), &gorm.Config{})
			if err != nil {
				t.Fatalf("open sqlite: %v", err)
			}
			if err := db.AutoMigrate(&database.SystemConfig{}); err != nil {
				t.Fatalf("migrate system config: %v", err)
			}
			if err := db.Create(&database.SystemConfig{Key: "site_title", Value: tt.value, Public: true}).Error; err != nil {
				t.Fatalf("seed site title: %v", err)
			}

			if err := migrateDefaultSiteTitle(db); err != nil {
				t.Fatalf("migrate site title: %v", err)
			}

			var row database.SystemConfig
			if err := db.Where("user_id = ? AND key = ?", 0, "site_title").First(&row).Error; err != nil {
				t.Fatalf("read site title: %v", err)
			}
			if row.Value != tt.want {
				t.Fatalf("site title = %q, want %q", row.Value, tt.want)
			}
		})
	}
}
