package admin

import (
	"context"
	"strings"

	"nairo/api_service/internal/config"
	"nairo/api_service/internal/logger"
	"nairo/api_service/internal/mysql"
	"nairo/api_service/internal/pkg/secrethash"
	"nairo/api_service/internal/snowflake"

	"go.uber.org/fx"
)

// Bootstrap 仅在显式配置 ADMIN_BOOTSTRAP_USERNAME + ADMIN_BOOTSTRAP_PASSWORD
// 且库中尚无管理员时创建账号；不再内置默认口令。
func Bootstrap(lc fx.Lifecycle, cfg *config.Config, db *mysql.Client, log *logger.Logger) {
	if cfg == nil || !cfg.Admin.Enabled {
		return
	}
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			n, err := db.Ent().Admin.Query().Count(ctx)
			if err != nil {
				return err
			}
			if n > 0 {
				return nil
			}
			username := strings.TrimSpace(cfg.Admin.BootstrapUsername)
			password := cfg.Admin.BootstrapPassword
			if username == "" || strings.TrimSpace(password) == "" {
				log.Info(ctx, "admin bootstrap skipped: no admins yet; set ADMIN_BOOTSTRAP_* or use /api/v1/admin/setup")
				return nil
			}
			if len(password) < 8 {
				log.Info(ctx, "admin bootstrap skipped: ADMIN_BOOTSTRAP_PASSWORD too short (min 8)")
				return nil
			}
			hash, err := secrethash.HashPassword(password)
			if err != nil {
				return err
			}
			id, err := snowflake.NextID()
			if err != nil {
				return err
			}
			a, err := db.Ent().Admin.Create().
				SetID(id).
				SetUsername(username).
				SetPasswordHash(hash).
				SetName("超级管理员").
				SetStatus("active").
				Save(ctx)
			if err != nil {
				return err
			}
			log.Info(ctx, "admin bootstrap account created", "username", a.Username, "id", a.ID)
			return nil
		},
	})
}
