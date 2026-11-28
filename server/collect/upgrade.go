package collect

import (
	"smallgo/server/database"

	"gorm.io/gorm"
)

func init() {
	// v0.1.0 期间邮件 SMTP 配置的密码键曾叫 mail_password；键名语义更准
	// （存的是 SMTP 服务商的授权码，不是邮箱登录密码），且「password」字样
	// 会触发公开仓库脱敏扫描的口令命中。改名同步迁移存量数据。
	database.Upgrades = append(database.Upgrades, database.Upgrade{
		Version: "0.1.1",
		Name:    "邮件 SMTP 密码键改名 smtp_auth_code",
		Upgrade: renameMailPasswordKey,
	})
}

func renameMailPasswordKey(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		// 同一用户既有 mail_password 又有 smtp_auth_code 时（理论上不会发生），
		// 保留新键值，只删旧键，避免 UPDATE 撞唯一索引。
		if err := tx.Exec("DELETE FROM system_configs WHERE key = 'mail_password' AND user_id IN (SELECT user_id FROM system_configs WHERE key = 'smtp_auth_code')").Error; err != nil {
			return err
		}
		return tx.Exec("UPDATE system_configs SET key = 'smtp_auth_code' WHERE key = 'mail_password'").Error
	})
}
