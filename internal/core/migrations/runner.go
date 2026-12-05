package migrations

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"gitee.com/jieepre/keepblog/internal/model"
	"gitee.com/jieepre/keepblog/internal/model/system"
	"github.com/pressly/goose/v3"
	"gorm.io/gorm"
)

//go:embed sql/*.sql
var migrationFS embed.FS

// Run 将 SQLite schema 通过版本化迁移推进到最新版本。
// 迁移使用 IF NOT EXISTS，因此对已有 AutoMigrate 数据库是无损的；
// 后续字段变更应新增 migration 文件，不再直接修改历史基线。
func Run(db *gorm.DB) error {
	if db == nil {
		return fmt.Errorf("migration database is nil")
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("get sql database: %w", err)
	}
	sqlFS, err := fs.Sub(migrationFS, "sql")
	if err != nil {
		return fmt.Errorf("open embedded migrations: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, sqlDB, sqlFS)
	if err != nil {
		return fmt.Errorf("create migration provider: %w", err)
	}

	ctx := context.Background()
	version, err := provider.GetDBVersion(ctx)
	if err != nil {
		return fmt.Errorf("read migration version: %w", err)
	}
	if version == 0 {
		if err := bootstrapLegacySchema(db); err != nil {
			return fmt.Errorf("bootstrap legacy schema: %w", err)
		}
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}

	if err := ensureSearchVerificationColumns(db); err != nil {
		return fmt.Errorf("ensure search verification columns: %w", err)
	}
	if err := ensurePostSeriesColumn(db); err != nil {
		return fmt.Errorf("ensure post series column: %w", err)
	}
	if err := ensureUserCreateAtColumn(db); err != nil {
		return fmt.Errorf("ensure user create_at column: %w", err)
	}
	if err := ensurePostVersionColumn(db); err != nil {
		return fmt.Errorf("ensure post version column: %w", err)
	}
	return nil
}

// ensurePostVersionColumn 给 post 补乐观锁版本列（2026-12 加入）。与
// ensurePostSeriesColumn 同理：SQLite 的 ADD COLUMN 没有 IF NOT EXISTS，
// 版本 0 引导路径的 AutoMigrate 已按模型建出该列，SQL 迁移在全新库上会撞
// 重复列；已有版本记录的旧库则缺列需补。存量文章版本从 0 起算，与
// "首次保存即产生版本 1" 的语义衔接。幂等，已有列时仅一次 pragma 查询。
func ensurePostVersionColumn(db *gorm.DB) error {
	var exists int64
	if err := db.Raw(
		"SELECT COUNT(1) FROM pragma_table_info('post') WHERE name = 'version'",
	).Scan(&exists).Error; err != nil {
		return err
	}
	if exists > 0 {
		return nil
	}
	return db.Exec("ALTER TABLE post ADD COLUMN version INTEGER NOT NULL DEFAULT 0").Error
}

// ensurePostSeriesColumn 给 post 补文章系列列（2026-09 加入）。与
// ensureSearchVerificationColumns 同理：SQLite 的 ADD COLUMN 没有 IF NOT EXISTS，
// 版本 0 引导路径的 AutoMigrate 已按模型建出该列，SQL 迁移在全新库上会撞
// 重复列；已有版本记录的旧库则缺列需补。幂等，已有列时仅一次 pragma 查询。
func ensurePostSeriesColumn(db *gorm.DB) error {
	var exists int64
	if err := db.Raw(
		"SELECT COUNT(1) FROM pragma_table_info('post') WHERE name = 'series'",
	).Scan(&exists).Error; err != nil {
		return err
	}
	if exists > 0 {
		return nil
	}
	return db.Exec("ALTER TABLE post ADD COLUMN series TEXT DEFAULT ''").Error
}

// ensureUserCreateAtColumn 给 user 补注册时间列（2026-11 加入），同
// ensurePostSeriesColumn 的幂等补列模式。存量用户的真实注册时间不可考，
// 补列时回填为补列时刻；新用户由模型 autoCreateTime 自动写入。
func ensureUserCreateAtColumn(db *gorm.DB) error {
	var exists int64
	if err := db.Raw(
		"SELECT COUNT(1) FROM pragma_table_info('user') WHERE name = 'create_at'",
	).Scan(&exists).Error; err != nil {
		return err
	}
	if exists > 0 {
		return nil
	}
	if err := db.Exec("ALTER TABLE user ADD COLUMN create_at INTEGER NOT NULL DEFAULT 0").Error; err != nil {
		return err
	}
	return db.Exec("UPDATE user SET create_at = CAST(strftime('%s','now') AS INTEGER) WHERE create_at = 0").Error
}

// bootstrapLegacySchema 仅处理尚未接入 goose 的旧部署：AutoMigrate 会补齐
// 基线缺少的字段/表，但不会删除或重建已有数据。完成后基线 SQL 的
// IF NOT EXISTS 语句负责索引与新表，后续启动不再调用此函数。
func bootstrapLegacySchema(db *gorm.DB) error {
	return db.AutoMigrate(
		&model.Post{},
		&model.Category{},
		&model.FriendLink{},
		&model.Tag{},
		&model.PostTag{},
		&model.About{},
		&model.User{},
		&model.Music{},
		&model.PostDraft{},
		&model.PostRevision{},
		&system.AccessLog{},
		&system.WebSite{},
		&system.LoginLog{},
		&system.Notice{},
	)
}

// ensureSearchVerificationColumns 给 web_site 补 Google/Bing 站长平台验证与头像列
// （2026-09 加入）。不走 goose 迁移文件：SQLite 的 ADD COLUMN 没有
// IF NOT EXISTS，而版本 0 引导路径的 AutoMigrate 已按模型建出这两列，
// SQL 迁移在全新库上必然撞重复列。此处幂等补列，已有列时为轻量
// pragma 查询，成本可忽略。
func ensureSearchVerificationColumns(db *gorm.DB) error {
	for _, col := range []string{"google_site", "bing_site", "avatar"} {
		var exists int64
		if err := db.Raw(
			"SELECT COUNT(1) FROM pragma_table_info('web_site') WHERE name = ?", col,
		).Scan(&exists).Error; err != nil {
			return err
		}
		if exists > 0 {
			continue
		}
		if err := db.Exec(
			fmt.Sprintf("ALTER TABLE web_site ADD COLUMN %s TEXT DEFAULT ''", col),
		).Error; err != nil {
			return err
		}
	}
	return nil
}
