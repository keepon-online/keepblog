package post

import (
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitee.com/jieepre/keepblog/internal/model"
	"gitee.com/jieepre/keepblog/pkg/md"
)

// revisionLimitPerPost 每篇文章保留的版本历史上限。足够覆盖一次深度改稿的
// 反复保存，又不至于让 post_revision 无限膨胀拖慢列表查询。
const revisionLimitPerPost = 50

// VersionConflictError 乐观锁冲突：请求携带的基准版本与库中 post.version
// 不一致。Handler 据此渲染 HTTP 409 并附上库中当前版本，前端据此提示重新加载。
type VersionConflictError struct {
	CurrentVersion uint64
}

func (e *VersionConflictError) Error() string {
	return "文章已在别处被修改，请重新加载后再保存"
}

// BumpVersionWithCheck 内容落库前的乐观锁 check-and-set：原子地把 version
// 从 expected 推进到 expected+1，行不匹配（别人已保存）时返回冲突错误并
// 携带库中当前版本。必须在写内容列之前、与内容写入同一事务内调用——
// 冲突时整个事务回滚，不会留下半份新内容。先推进版本再写内容是刻意的：
// 内容列更新走显式列白名单，永远不会回写 version，两者互不干扰。
func (service Service) BumpVersionWithCheck(postId uint64, expected uint64) error {
	res := service.db.Table(model.TPostsTable).
		Where("post_id = ? AND version = ?", postId, expected).
		UpdateColumn("version", gorm.Expr("version + ?", 1))
	if res.Error != nil {
		return errors.New("更新失败: " + res.Error.Error())
	}
	if res.RowsAffected == 0 {
		// 行不匹配的两种可能：版本已被推进，或文章行不存在。统一回读当前
		// 版本给前端兜底（文章不存在时读到 0，请求校验此前已拦过）。
		var current uint64
		if err := service.db.Table(model.TPostsTable).
			Select("version").
			Where("post_id", postId).
			Scan(&current).Error; err != nil {
			return errors.New("读取文章版本失败: " + err.Error())
		}
		return &VersionConflictError{CurrentVersion: current}
	}
	return nil
}

// SaveDraft 落库编辑器自动保存的工作草稿（每篇文章最多一条，upsert）。
// 只写 post_draft，绝不触碰文章行——已发布文章在作者编辑期间对外仍呈现
// 已保存的内容。baseVersion 未携带时取文章当前版本。
func (service Service) SaveDraft(postId uint64, payload model.PostPayload, baseVersion *uint64, updateBy string) (savedAt uint64, base uint64, err error) {
	var postRow model.Post
	if err := service.db.Table(model.TPostsTable).
		Where("post_id = ? AND is_deleted = 0", postId).
		Take(&postRow).Error; err != nil {
		return 0, 0, errors.New("文章不存在")
	}
	base = postRow.Version
	if baseVersion != nil {
		base = *baseVersion
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0, 0, errors.New("序列化草稿失败: " + err.Error())
	}
	draft := model.PostDraft{
		PostId:      postId,
		Payload:     string(raw),
		BaseVersion: base,
		UpdateBy:    updateBy,
	}
	// post_id 是主键，OnConflict UpdateAll 即"存在则整行覆盖"，天然幂等且
	// 并发自动保存不会撞主键
	if err := service.db.Clauses(clause.OnConflict{UpdateAll: true}).
		Create(&draft).Error; err != nil {
		return 0, 0, errors.New("保存草稿失败: " + err.Error())
	}
	return uint64(time.Now().Unix()), base, nil
}

// GetDraft 读取工作草稿与文章当前版本。无草稿返回 nil draft（payload 为
// null 的语义），postVersion 始终回传，编辑器据此判断文章是否在草稿开始
// 编辑后被别处保存过。
func (service Service) GetDraft(postId uint64) (*model.PostDraft, uint64, error) {
	var postRow model.Post
	if err := service.db.Table(model.TPostsTable).
		Select("version").
		Where("post_id = ? AND is_deleted = 0", postId).
		Take(&postRow).Error; err != nil {
		return nil, 0, errors.New("文章不存在")
	}
	var draft model.PostDraft
	if err := service.db.Table(model.TPostDraftTable).
		Where("post_id", postId).
		Take(&draft).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, postRow.Version, nil
		}
		return nil, 0, errors.New("读取草稿失败: " + err.Error())
	}
	return &draft, postRow.Version, nil
}

// DeleteDraft 丢弃工作草稿。幂等：草稿本就不存在时同样视为成功。
func (service Service) DeleteDraft(postId uint64) error {
	if err := service.db.Table(model.TPostDraftTable).
		Where("post_id", postId).
		Delete(&model.PostDraft{}).Error; err != nil {
		return errors.New("删除草稿失败: " + err.Error())
	}
	return nil
}

// RecordRevision 把一次显式保存的生效内容记为一条版本历史。调用方处于
// 文章写入的同一事务内（service 持有的 db 即事务 tx），文章回滚则快照一并回滚。
// dedup 为 true 时与该文章最新一条版本的快照做字节级比较，内容未变的重复
// 保存不产生新版本（重存不堆积）；恢复操作不做去重，每次都留痕。
func (service Service) RecordRevision(postId uint64, payload model.PostPayload, kind string, version uint64, createBy string, dedup bool) error {
	// Tags 为 nil 表示请求未携带标签（保留原关联）：按文章当前标签补齐快照，
	// 否则恢复这个版本时会把标签静默清空
	if payload.Tags == nil {
		tags, err := service.getPostTags(int(postId), false, false)
		if err != nil {
			return err
		}
		payload.Tags = tags
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return errors.New("序列化版本快照失败: " + err.Error())
	}
	if dedup {
		var latest model.PostRevision
		if err := service.db.Table(model.TPostRevisionTable).
			Where("post_id", postId).
			Order("revision_id DESC").
			Take(&latest).Error; err == nil && latest.Payload == string(raw) {
			return nil
		}
	}
	revision := model.PostRevision{
		PostId:    postId,
		Payload:   string(raw),
		Title:     payload.Title,
		WordCount: uint32(md.CountWords([]byte(payload.PostContent))),
		Kind:      kind,
		Version:   version,
		CreateBy:  createBy,
	}
	if err := service.db.Create(&revision).Error; err != nil {
		return errors.New("记录版本历史失败: " + err.Error())
	}
	return service.pruneRevisions(postId)
}

// pruneRevisions 把版本历史修剪到每篇最多 revisionLimitPerPost 条，
// 保留 revision_id 最大的（即最新的）50 条。
func (service Service) pruneRevisions(postId uint64) error {
	return service.db.Exec(
		"DELETE FROM "+model.TPostRevisionTable+
			" WHERE post_id = ? AND revision_id NOT IN ("+
			"SELECT revision_id FROM "+model.TPostRevisionTable+
			" WHERE post_id = ? ORDER BY revision_id DESC LIMIT ?)",
		postId, postId, revisionLimitPerPost,
	).Error
}

// ListRevisions 分页列出文章的版本历史（不含 payload 大字段），最新在前。
// 以 revision_id 倒序：同一秒内连续保存的 createTime 相同，自增主键才是
// 可靠的新旧顺序。
func (service Service) ListRevisions(postId uint64, pageNum, pageSize int) ([]model.PostRevisionSummary, int64, error) {
	if pageNum <= 0 {
		pageNum = 1
	}
	if pageSize <= 0 {
		pageSize = DefaultPageSize
	}
	var total int64
	if err := service.db.Table(model.TPostRevisionTable).
		Where("post_id", postId).
		Count(&total).Error; err != nil {
		return nil, 0, errors.New("统计版本历史失败: " + err.Error())
	}
	items := make([]model.PostRevisionSummary, 0)
	if err := service.db.Table(model.TPostRevisionTable).
		Select("revision_id, title, word_count, kind, version, create_time, create_by").
		Where("post_id", postId).
		Order("revision_id DESC").
		Offset((pageNum - 1) * pageSize).
		Limit(pageSize).
		Scan(&items).Error; err != nil {
		return nil, 0, errors.New("查询版本历史失败: " + err.Error())
	}
	return items, total, nil
}

// GetRevision 取单条版本详情。版本不属于该文章（或不存在）时返回错误，
// 调用方渲染 400。
func (service Service) GetRevision(postId, revisionId uint64) (*model.PostRevision, error) {
	var revision model.PostRevision
	if err := service.db.Table(model.TPostRevisionTable).
		Where("post_id = ? AND revision_id = ?", postId, revisionId).
		Take(&revision).Error; err != nil {
		return nil, errors.New("版本不存在")
	}
	return &revision, nil
}

// DeleteRevision 删除单条版本。版本不属于该文章（或不存在）时返回错误。
func (service Service) DeleteRevision(postId, revisionId uint64) error {
	res := service.db.Table(model.TPostRevisionTable).
		Where("post_id = ? AND revision_id = ?", postId, revisionId).
		Delete(&model.PostRevision{})
	if res.Error != nil {
		return errors.New("删除版本失败: " + res.Error.Error())
	}
	if res.RowsAffected == 0 {
		return errors.New("版本不存在")
	}
	return nil
}

// RestorePostContent 把版本快照的内容字段写回文章行（仅恢复流程调用，
// 处于恢复事务内）。发布状态、发布时间、置顶、阅读量、创建时间、作者一概
// 不动——恢复的是"内容"，不是文章的发布履历。version 在此原子 +1：
// 恢复不与任何基准比较，总是成功（restore always wins）。
func (service Service) RestorePostContent(postId uint64, payload model.PostPayload, slug string) error {
	return service.db.Table(model.TPostsTable).
		Where("post_id", postId).
		Updates(map[string]any{
			"title":        payload.Title,
			"post_content": payload.PostContent,
			"summary":      payload.Summary,
			"cover_image":  payload.CoverImage,
			"series":       payload.Series,
			"type":         payload.Type,
			"category_id":  payload.CategoryId,
			"post_slug":    slug,
			"word_count":   uint32(md.CountWords([]byte(payload.PostContent))),
			"version":      gorm.Expr("version + ?", 1),
		}).Error
}
