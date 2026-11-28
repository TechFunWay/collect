package collect

import (
	"smallgo/server/database"
	"smallgo/server/version"

	"gorm.io/gorm"
)

func init() {
	// 旧版本把内部应用标识 collect 当成站点标题默认值。仅迁移仍是旧默认值的
	// 配置，管理员已经自定义的站点标题保持不变。
	database.Upgrades = append(database.Upgrades, database.Upgrade{
		Version: "0.1.0",
		Name:    "collect_site_title_display_name_zh",
		Upgrade: migrateDefaultSiteTitle,
	})
}

func migrateDefaultSiteTitle(db *gorm.DB) error {
	return db.Model(&database.SystemConfig{}).
		Where("user_id = ? AND key = ? AND value = ?", 0, "site_title", "collect").
		Update("value", version.DisplayName).Error
}
