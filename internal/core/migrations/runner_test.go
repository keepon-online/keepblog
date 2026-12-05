package migrations

import (
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openMigrationDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=private"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	return db
}

func TestRunCreatesSchemaAndIsIdempotent(t *testing.T) {
	db := openMigrationDB(t)
	if err := Run(db); err != nil {
		t.Fatalf("first migration run: %v", err)
	}
	if err := Run(db); err != nil {
		t.Fatalf("second migration run: %v", err)
	}

	var count int
	if err := db.Raw("SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name IN ('post', 'category', 'system_notice', 'post_draft', 'post_revision')").Scan(&count).Error; err != nil {
		t.Fatalf("inspect schema: %v", err)
	}
	if count != 5 {
		t.Fatalf("created table count = %d, want 5", count)
	}

	// post 表必须带乐观锁版本列（全新库由 AutoMigrate 按模型建出）
	var versionCol int64
	if err := db.Raw("SELECT COUNT(1) FROM pragma_table_info('post') WHERE name = 'version'").Scan(&versionCol).Error; err != nil {
		t.Fatalf("inspect post version column: %v", err)
	}
	if versionCol != 1 {
		t.Errorf("post.version 列存在性 = %d, want 1", versionCol)
	}

	var version int64
	if err := db.Raw("SELECT version_id FROM goose_db_version WHERE is_applied = 1 ORDER BY version_id DESC LIMIT 1").Scan(&version).Error; err != nil {
		t.Fatalf("inspect goose version: %v", err)
	}
	if version != 20261205000100 {
		t.Errorf("migration version = %d, want 20261205000100", version)
	}
}

func TestRunPreservesExistingData(t *testing.T) {
	db := openMigrationDB(t)
	// 模拟旧版本已存在的文章表；其字段覆盖历史索引所需列。
	if err := db.Exec(`CREATE TABLE post (
		post_id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT, post_slug TEXT, author TEXT, cover_image TEXT,
		post_content TEXT, post_content_html TEXT, summary TEXT,
		type INTEGER, top INTEGER, read_count INTEGER, word_count INTEGER,
		is_published INTEGER, is_deleted INTEGER, status INTEGER,
		create_time INTEGER, pub_time INTEGER, last_modified_time INTEGER,
		category_id INTEGER
	)`).Error; err != nil {
		t.Fatalf("create legacy table: %v", err)
	}
	if err := db.Exec("INSERT INTO post(post_id, title) VALUES (7, 'legacy')").Error; err != nil {
		t.Fatalf("insert legacy row: %v", err)
	}

	if err := Run(db); err != nil {
		t.Fatalf("migration run: %v", err)
	}
	var title string
	if err := db.Raw("SELECT title FROM post WHERE post_id = 7").Scan(&title).Error; err != nil {
		t.Fatalf("read legacy row: %v", err)
	}
	if title != "legacy" {
		t.Errorf("legacy title = %q, want legacy", title)
	}

	// 旧库补列：post.version 必须就位且存量行版本从 0 起算
	var versionCol int64
	if err := db.Raw("SELECT COUNT(1) FROM pragma_table_info('post') WHERE name = 'version'").Scan(&versionCol).Error; err != nil {
		t.Fatalf("inspect post version column: %v", err)
	}
	if versionCol != 1 {
		t.Errorf("post.version 列存在性 = %d, want 1", versionCol)
	}
	var legacyVersion int64
	if err := db.Raw("SELECT version FROM post WHERE post_id = 7").Scan(&legacyVersion).Error; err != nil {
		t.Fatalf("read legacy version: %v", err)
	}
	if legacyVersion != 0 {
		t.Errorf("legacy version = %d, want 0（存量行从 0 起算）", legacyVersion)
	}

	// 旧库补表：草稿与版本历史两张表必须在迁移后存在
	var tableCount int
	if err := db.Raw("SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name IN ('post_draft', 'post_revision')").Scan(&tableCount).Error; err != nil {
		t.Fatalf("inspect draft/revision tables: %v", err)
	}
	if tableCount != 2 {
		t.Errorf("draft/revision table count = %d, want 2", tableCount)
	}
}

// TestEnsurePostVersionColumn 版本列补齐幂等：新库已由 AutoMigrate 建列，
// 重复执行 ensurePostVersionColumn 不报错。
func TestEnsurePostVersionColumn(t *testing.T) {
	db := openMigrationDB(t)
	if err := Run(db); err != nil {
		t.Fatalf("first run: %v", err)
	}
	var exists int64
	db.Raw("SELECT COUNT(1) FROM pragma_table_info('post') WHERE name = 'version'").Scan(&exists)
	if exists != 1 {
		t.Fatalf("version 列存在性 = %d, want 1", exists)
	}
	if err := ensurePostVersionColumn(db); err != nil {
		t.Errorf("重复执行 ensurePostVersionColumn 报错: %v", err)
	}
}

// TestEnsurePostSeriesColumn 系列列补齐幂等：新库补列、重复执行不报错。
func TestEnsurePostSeriesColumn(t *testing.T) {
	db := openMigrationDB(t)
	if err := Run(db); err != nil {
		t.Fatalf("first run: %v", err)
	}
	// Run 内部已调用 ensure，这里验证列存在且重复调用无害
	var exists int64
	db.Raw("SELECT COUNT(1) FROM pragma_table_info('post') WHERE name = 'series'").Scan(&exists)
	if exists != 1 {
		t.Fatalf("series 列存在性 = %d, want 1", exists)
	}
	if err := ensurePostSeriesColumn(db); err != nil {
		t.Errorf("重复执行 ensurePostSeriesColumn 报错: %v", err)
	}
}
