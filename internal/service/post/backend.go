package post

import (
	"errors"
	"time"

	"github.com/gookit/slog"

	"gitee.com/jieepre/keepblog/internal/model"
	"gitee.com/jieepre/keepblog/internal/model/request"
	"gitee.com/jieepre/keepblog/internal/pkg/querybuilder"
	"gitee.com/jieepre/keepblog/pkg"
	"gitee.com/jieepre/keepblog/pkg/hash"
	"gitee.com/jieepre/keepblog/pkg/md"
	"gitee.com/jieepre/keepblog/pkg/page"
)

// SavePost 保存文章
func (service Service) SavePost(content model.Post) (uint64, error) {
	// pub_time 不再依赖 gorm autoUpdateTime（Save 会覆盖非零值）：
	// 新建未指定发布时间时默认当前时间，指定（定时发布）则原样保留。
	if content.PubTime == 0 {
		content.PubTime = uint64(time.Now().Unix())
	}
	content.WordCount = uint32(md.CountWords([]byte(content.PostContent)))
	if err := service.db.Table(model.TPostsTable).Create(&content).Error; err != nil {
		return content.PostId, errors.New("保存失败: " + err.Error())
	}
	// 作者显式指定了合法别名时原样保留（处理器已做过格式/保留字/唯一性校验）；
	// 未指定才沿用历史行为：插入后用 hashids 覆盖 post_slug。
	if content.PostSlug == "" {
		hid, _ := hash.New().HashidsEncode([]int{int(content.PostId)})
		if err := service.UpdatePostHashids(hid, content.PostId); err != nil {
			return 0, err
		}
	}
	return content.PostId, nil
}

// UpdatePostHashids 更新文章 Hashids
func (service Service) UpdatePostHashids(postSlug string, postId uint64) error {
	if err := service.db.Table(model.TPostsTable).
		Where("post_id", postId).
		Update("post_slug", postSlug).Error; err != nil {
		return errors.New("更新失败: " + err.Error())
	}
	return nil
}

// postUpdateColumns 编辑接口允许覆盖的列。UpdatePost 用 Select 显式圈定写入范围：
// 旧行为 Save 全列覆盖，请求里缺省的字段会把 summary/cover/series 等清零，
// 还会把 is_deleted 复位为 0。read_count/top/create_time/is_deleted 等不属于
// 编辑器可编辑范围，永远不在此列；post_content_html 与 status 是只写不读的
// 历史遗留列（见 model.Post 的说明），同样不在此列。
var postUpdateColumns = []string{
	"title", "post_slug", "author", "cover_image", "post_content", "summary",
	"type", "is_published", "pub_time", "category_id", "series", "word_count",
}

// randomCover 取随机封面：Pixabay 失败（未配置 key、接口异常）时回退到内置壁纸，
// 不把空串写进 cover_image 抹掉作者已选封面。
func randomCover() string {
	if img := pkg.GetPixabayImage(); img != "" {
		return img
	}
	return pkg.CoverImage()
}

// UpdatePost 更新文章
func (service Service) UpdatePost(obj model.Post) error {
	var old model.Post
	if err := service.db.Table(model.TPostsTable).
		Where("post_id", obj.PostId).
		Take(&old).Error; err == nil {
		// 1. pub_time 显式管理：请求未指定时保留原发布时间，避免 Save 把发布时间
		// 重置为编辑时刻（定时发布的未来时间也在此保护之下）。
		if obj.PubTime == 0 {
			obj.PubTime = old.PubTime
		}
		// 2. 保护 post_slug：若请求未传或为空，保留旧 slug；若旧 slug 亦为空，则基于 PostId 重新生成。
		// 显式传入校验过的新 slug 则照写，旧 URL 随之失效（slug 精确匹配不再命中）；
		// 例外：旧 slug 恰是 hashids 形态时仍能经解码解析到本文——hashids 是可逆编码，
		// 这是可接受的预期行为，公共访问路径上还有已发布可见性过滤兜底。
		if obj.PostSlug == "" {
			if old.PostSlug != "" {
				obj.PostSlug = old.PostSlug
			} else {
				hid, _ := hash.New().HashidsEncode([]int{int(obj.PostId)})
				obj.PostSlug = hid
			}
		}
		// 3. 保护发布状态：普通编辑请求通常不携带 published 变更，避免被结构体零值(0)误改回未发布状态
		if obj.IsPublished == 0 && old.IsPublished != 0 {
			obj.IsPublished = old.IsPublished
		}
		// 4. 保护创建时间与阅读量，避免被 0 覆盖
		if obj.CreateTime == 0 {
			obj.CreateTime = old.CreateTime
		}
		if obj.ReadCount == 0 {
			obj.ReadCount = old.ReadCount
		}
		// 5. 若 Author 未传，保留旧 Author
		if obj.Author == "" {
			obj.Author = old.Author
		}
	} else if obj.PostSlug == "" && obj.PostId != 0 {
		hid, _ := hash.New().HashidsEncode([]int{int(obj.PostId)})
		obj.PostSlug = hid
	}

	obj.WordCount = uint32(md.CountWords([]byte(obj.PostContent)))
	// 显式列更新：只覆盖 postUpdateColumns 里的列，未选中的列（阅读量、置顶、
	// 软删除标记、创建时间、正文 HTML 等）保持原值，不再被 Save 全列覆盖
	if err := service.db.Table(model.TPostsTable).
		Where("post_id", obj.PostId).
		Select(postUpdateColumns).
		Updates(&obj).Error; err != nil {
		slog.Errorf("更新文章失败: %s", err.Error())
		return errors.New("更新失败: " + err.Error())
	}
	return nil
}

// PublishArticle 发布/取消发布文章
func (service Service) PublishArticle(obj model.Post) error {
	if err := service.db.Table(model.TPostsTable).
		Where("post_id", obj.PostId).
		Update("is_published", obj.IsPublished).Error; err != nil {
		slog.Errorf("更新发布状态失败: %s", err.Error())
		return errors.New("更新失败: " + err.Error())
	}
	return nil
}

// PublishNow 把文章 pub_time 置为当前时刻。列表页"立即发布"用：定时发布的
// 文章 is_published 已是 1，单纯翻开关改变不了任何东西，必须把 pub_time 拉回
// 现在才能立即对前台可见（发布语义不设翻转任务，查询到点自然匹配）。
func (service Service) PublishNow(postId int64) error {
	if err := service.db.Table(model.TPostsTable).
		Where("post_id", postId).
		Update("pub_time", time.Now().Unix()).Error; err != nil {
		slog.Errorf("立即发布失败: %s", err.Error())
		return errors.New("更新失败: " + err.Error())
	}
	return nil
}

// TopPost 置顶/取消置顶文章
func (service Service) TopPost(postId int64, top uint8) error {
	if err := service.db.Table(model.TPostsTable).
		Where("post_id", postId).
		Update("top", top).Error; err != nil {
		slog.Errorf("更新置顶状态失败: %s", err.Error())
		return errors.New("更新失败: " + err.Error())
	}
	return nil
}

// DeletePost 删除文章（软删除）
func (service Service) DeletePost(postId int) error {
	if err := service.db.Table(model.TPostsTable).
		Where("post_id", postId).
		Update("is_deleted", 1).Error; err != nil {
		return errors.New("删除失败: " + err.Error())
	}
	return nil
}

// UpdatePostCoverImag 更新文章封面
func (service Service) UpdatePostCoverImag(postId int) error {
	if err := service.db.Table(model.TPostsTable).
		Where("post_id", postId).
		Update("cover_image", randomCover()).Error; err != nil {
		slog.Errorf("更新封面失败: %s", err.Error())
		return errors.New("更新封面失败: " + err.Error())
	}
	return nil
}

// UpdatePostAllCoverImag 批量更新所有文章封面
func (service Service) UpdatePostAllCoverImag() error {
	var content []model.Post

	err := NewQueryBuilder(service.db).
		WithPublished().
		WithNotDeleted().
		Find(&content)

	if err != nil {
		return errors.New("查询文章失败: " + err.Error())
	}

	for _, post := range content {
		service.db.Table(model.TPostsTable).
			Where("post_id", post.PostId).
			Update("cover_image", randomCover())
	}

	return nil
}

// GetList 获取文章列表（后台管理）
func (service Service) GetList(req request.PostRequest) (*page.Info, error) {
	var content []model.Post
	var total int64
	pageNum := req.PageNum
	pageSize := req.PageSize

	qb := NewQueryBuilder(service.db).
		Select("post.*, pc.category_name").
		WithNotDeleted().
		WithTitle(req.Title).
		WithPublishedStatus(req.Published).
		WithState(req.State).
		WithCategoryId(req.CategoryId)

	// 关联分类表。必须 LEFT JOIN：自动保存新建的草稿允许 category_id = 0
	// （作者还在打字、尚未选分类），INNER JOIN 会把这些文章从后台列表里
	// 静默藏掉——列表里找不到，作者就永远无法继续编辑它们。分类缺失时
	// category_name 为空，列表照常展示。
	qb.DB = qb.DB.Joins("LEFT JOIN category pc ON post.category_id = pc.category_id")

	if err := qb.Count(&total); err != nil {
		return nil, errors.New("统计文章失败: " + err.Error())
	}
	if err := qb.
		Order("post_id DESC").
		WithPagination(pageNum, pageSize).
		Find(&content); err != nil {
		return nil, errors.New("查询文章失败: " + err.Error())
	}

	// 派生状态与列表筛选同源（VisibleNow）：draft=未发布、scheduled=定时未到点、
	// published=已发布且到点。is_published 只是开关，作者关心的是"现在处于什么状态"。
	now := querybuilder.VisibleNow()
	for i := range content {
		switch {
		case content[i].IsPublished == 0:
			content[i].State = "draft"
		case content[i].PubTime > uint64(now):
			content[i].State = "scheduled"
		default:
			content[i].State = "published"
		}
	}

	return page.PaginationInfo(content, pageNum, pageSize, int(total)), nil
}
