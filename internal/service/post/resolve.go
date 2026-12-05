package post

import (
	"strconv"
	"strings"

	"gitee.com/jieepre/keepblog/internal/model"
	"gitee.com/jieepre/keepblog/pkg/hash"
)

// ResolvePostRef 把文章引用解析为 post_id。解析顺序：post_slug 精确匹配优先，
// 其次 hashids 解码，最后按正整数处理。
//
// slug 必须排在 hashids 之前：作者自定义的合法别名（小写字母/数字/连字符）完全
// 可能恰好构成一串可解码的 hashids，若先走 hashids 会命中另一篇文章。
// slug 匹配不过滤 is_deleted——这里只负责"引用指向哪一篇"，草稿/已删除是否可见
// 由调用方的后续查询决定（后台详情任意状态可见，前台 GetPost 自带可见性过滤）。
func (service Service) ResolvePostRef(ref string) (int, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return 0, false
	}
	// 1. 自定义别名精确匹配（含软删除行，状态规则留给调用方）
	var row struct {
		PostId int64 `gorm:"column:post_id"`
	}
	err := service.db.Table(model.TPostsTable).
		Select("post_id").
		Where("post_slug = ?", ref).
		Take(&row).Error
	if err == nil && row.PostId > 0 {
		return int(row.PostId), true
	}
	// 2. hashids 解码（自动生成的历史 URL 形态）
	if ids, err := hash.New().HashidsDecode(ref); err == nil && len(ids) > 0 {
		return ids[0], true
	}
	// 3. 正整数形式的文章 ID 兜底
	if id, err := strconv.Atoi(ref); err == nil && id > 0 {
		return id, true
	}
	return 0, false
}
