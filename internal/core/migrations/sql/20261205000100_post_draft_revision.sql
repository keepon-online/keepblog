-- +goose NO TRANSACTION

-- +goose Up
-- 编辑器第四阶段：服务端草稿与版本历史。post 行在作者编辑期间保持只读
-- （自动保存只写 post_draft），显式保存/恢复在 post_revision 留快照。
CREATE TABLE IF NOT EXISTS post_draft (
    post_id INTEGER PRIMARY KEY,
    payload TEXT NOT NULL DEFAULT '',
    base_version INTEGER NOT NULL DEFAULT 0,
    update_time INTEGER NOT NULL DEFAULT 0,
    update_by TEXT DEFAULT ''
);

CREATE TABLE IF NOT EXISTS post_revision (
    revision_id INTEGER PRIMARY KEY AUTOINCREMENT,
    post_id INTEGER NOT NULL DEFAULT 0,
    payload TEXT NOT NULL DEFAULT '',
    title TEXT DEFAULT '',
    word_count INTEGER NOT NULL DEFAULT 0,
    kind TEXT DEFAULT '',
    version INTEGER NOT NULL DEFAULT 0,
    create_time INTEGER NOT NULL DEFAULT 0,
    create_by TEXT DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_post_revision_post ON post_revision (post_id);

-- +goose Down
-- 回滚为空操作：删除生产表（草稿与版本历史）属于破坏性操作。
SELECT 1;
