package request

import (
	"strings"

	"gitee.com/jieepre/keepblog/internal/model"
)

// PostSaveRequest 新建/更新文章的请求体。此前直接把 JSON 绑到 model.Post，任何字段
// 都照单全收；这里收口为"编辑器可编辑字段"白名单 + 校验规则，其余列（阅读量、置顶、
// 软删除标记、创建时间等）不再由保存接口写入。置顶属于列表页独立操作，走 update-top
// 接口，故意不在本结构体内。
type PostSaveRequest struct {
	PostId      uint64 `json:"postId"`
	Title       string `json:"title" binding:"required,min=1,max=200"`
	PostSlug    string `json:"postSlug" binding:"omitempty,max=80"`
	Author      string `json:"author" binding:"max=100"`
	PostContent string `json:"postContent" binding:"required,min=1"`
	CategoryId  uint32 `json:"categoryId" binding:"required"`

	// 指针字段区分"未携带"（nil：更新时保留库中原值）与"显式传值"（含空串 / 0）。
	// 清空封面是编辑器的既有功能——留空即前台星空流星效果，不能被当成未携带；
	// published 指向 0 才是明确要求取消发布。
	CoverImage *string `json:"coverImage" binding:"omitempty,max=500"`
	Summary    *string `json:"summary" binding:"omitempty,max=500"`
	Series     *string `json:"series" binding:"omitempty,max=50"`
	Type       *uint8  `json:"type" binding:"omitempty,oneof=0 1"`
	Published  *uint8  `json:"published" binding:"omitempty,oneof=0 1"`
	PubTime    *uint64 `json:"pubTime"`
	// Tags 为 nil 表示未携带（更新时保留原有标签关联），空切片表示清空标签
	Tags []string `json:"tags" binding:"max=20,dive,max=30"`
	// Version 乐观锁基准版本：携带且与库中 post.version 不一致时更新返回 409
	// 冲突（附库中当前版本），未携带则跳过校验（旧客户端不受影响）；
	// 新建文章时该字段被忽略。
	Version *uint64 `json:"version"`
}

// ToPost 把请求体映射为 model.Post，只填充编辑器可编辑字段；指针字段非 nil 才展开。
func (r *PostSaveRequest) ToPost() model.Post {
	post := model.Post{
		PostId:      r.PostId,
		Title:       strings.TrimSpace(r.Title),
		PostSlug:    strings.TrimSpace(r.PostSlug),
		Author:      r.Author,
		PostContent: r.PostContent,
		CategoryId:  r.CategoryId,
	}
	if r.CoverImage != nil {
		post.CoverImage = *r.CoverImage
	}
	if r.Summary != nil {
		post.Summary = *r.Summary
	}
	if r.Series != nil {
		post.Series = strings.TrimSpace(*r.Series)
	}
	if r.Type != nil {
		post.Type = *r.Type
	}
	if r.Published != nil {
		post.IsPublished = *r.Published
	}
	if r.PubTime != nil {
		post.PubTime = *r.PubTime
	}
	return post
}

// FillOmitted 用库中原值补上请求未携带的可清空字段。服务层按显式列更新、零值会
// 写库，所以"没带"必须在写库前还原；显式传空串则是作者要清空，原样保留。
func (r *PostSaveRequest) FillOmitted(post *model.Post, old model.Post) {
	if r.CoverImage == nil {
		post.CoverImage = old.CoverImage
	}
	if r.Summary == nil {
		post.Summary = old.Summary
	}
	if r.Series == nil {
		post.Series = old.Series
	}
	if r.Type == nil {
		post.Type = old.Type
	}
	if r.Published == nil {
		post.IsPublished = old.IsPublished
	}
}

type PageRequest struct {
	PageNum  int `form:"pageNum" json:"pageNum"`
	PageSize int `form:"pageSize" json:"pageSize" binding:"max=100"`
}

type PostRequest struct {
	PageRequest
	Title      string  `form:"title" json:"title" binding:"max=200"`
	CategoryId *uint32 `form:"categoryId" json:"categoryId"`
	Published  *uint8  `form:"published" json:"published"`
	// State 按派生状态筛选：draft/scheduled/published，其他值不过滤。
	// 与 Published（is_published 原始开关）可叠加，互不替代。
	State string `form:"state" json:"state"`
}

// PostPublishRequest 列表页"发布开关"请求体。published 指针区分"未携带"
// （保持原状态，publishNow 单独生效）与显式 0/1；publishNow 表示把 pub_time
// 拉回当前时刻，让定时未到点的文章立即对前台可见。
type PostPublishRequest struct {
	PostId     int64  `json:"postId" binding:"required"`
	Published  *uint8 `json:"published" binding:"omitempty,oneof=0 1"`
	PublishNow bool   `json:"publishNow"`
}

// PostPreviewTokenRequest 前台预览令牌签发请求体。只收数字文章 ID，
// 不做 hashids/slug 引用解析（后台内部接口，前端列表里本就有 postId）。
type PostPreviewTokenRequest struct {
	PostId int64 `json:"postId" binding:"required"`
}

// PostDraftCreateRequest 自动保存新建草稿的请求体。自动保存发生在作者还在
// 打字的过程中，不套发布期校验：标题可为空、分类可为 0、别名非法时静默
// 回退 hashids，绝不让自动保存弹错误框。
type PostDraftCreateRequest struct {
	Payload model.PostPayload `json:"payload"`
}

// PostDraftSaveRequest 工作草稿落库（PUT /draft/:postId）的请求体。
// baseVersion 为 nil 时由服务层取文章当前版本。
type PostDraftSaveRequest struct {
	Payload     model.PostPayload `json:"payload"`
	BaseVersion *uint64           `json:"baseVersion"`
}

type TopRequest struct {
	PostId int64 `form:"postId" json:"postId" binding:"required"`
	Top    uint8 `form:"top" json:"top"`
}

type LoginRequest struct {
	Username string `json:"username" binding:"required,min=2,max=50"`
	Password string `json:"password" binding:"required,min=6,max=128"`
}

type LoginLogQuery struct {
	PageRequest
	Success *uint8 `form:"success"`
}
type AccessLogQuery struct {
	PageRequest
	IP     string `form:"ip" binding:"max=45"`
	Status *int   `form:"status"`
	Start  string `form:"start"`
	End    string `form:"end"`
}

type ChangePasswordRequest struct {
	OldPassword string `form:"oldPassword" json:"oldPassword" binding:"required,min=6,max=128"`
	NewPassword string `form:"newPassword" json:"newPassword" binding:"required,min=6,max=128"`
	Username    string `json:"-"`
}

// UpdateProfileRequest 更新用户资料请求
type UpdateProfileRequest struct {
	NickName    string `json:"nickName" binding:"max=50"`
	Email       string `json:"email" binding:"omitempty,email,max=100"`
	Phonenumber string `json:"phonenumber" binding:"max=20"`
	Sex         *uint8 `json:"sex" binding:"omitempty,max=2"`
	Avatar      string `json:"avatar" binding:"max=500"`
}
