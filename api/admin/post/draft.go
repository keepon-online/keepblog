package post

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"gitee.com/jieepre/keepblog/global"
	"gitee.com/jieepre/keepblog/internal/middleware"
	"gitee.com/jieepre/keepblog/internal/model"
	"gitee.com/jieepre/keepblog/internal/model/request"
	postService "gitee.com/jieepre/keepblog/internal/service/post"
	"gitee.com/jieepre/keepblog/pkg/hash"
	"gitee.com/jieepre/keepblog/pkg/page"
	"gitee.com/jieepre/keepblog/pkg/result"
	"github.com/gin-gonic/gin"
)

// draftTitleFallback 自动保存新建草稿时标题允许为空（作者还在打字），库里
// 与列表展示统一落为该占位标题，避免后台列表出现整块空白。
const draftTitleFallback = "未命名草稿"

// validCustomSlug 按 checkPostSlug 同一套规则判断别名是否可用（长度、格式、
// 保留字、全站唯一）。与 checkPostSlug 的区别在于不写响应：自动保存与版本
// 恢复靠它静默回退到现有别名，绝不让后台自动行为以 400 打断作者。
func validCustomSlug(slug string, selfPostId uint64) bool {
	if slug == "" || len(slug) > 80 || !postSlugRegexp.MatchString(slug) {
		return false
	}
	if _, reserved := reservedPostSlugs[slug]; reserved {
		return false
	}
	dup := global.GORM.Table(model.TPostsTable).
		Where("post_slug = ?", slug)
	if selfPostId != 0 {
		dup = dup.Where("post_id <> ?", selfPostId)
	}
	var count int64
	if err := dup.Count(&count).Error; err != nil {
		return false
	}
	return count == 0
}

// postRefParam 解析路径中的文章引用（数字 ID / hashids / 别名，与详情、删除
// 接口同源），解析失败时写 400 并返回 false 终止处理。
func (h *Handler) postRefParam(c *gin.Context) (uint64, bool) {
	postId, ok := h.Service.PostService.ResolvePostRef(c.Param("postId"))
	if !ok {
		result.Error(c, "文章参数无效")
		return 0, false
	}
	return uint64(postId), true
}

// revisionIdParam 解析路径中的版本 ID（纯数字），非法时写 400。
func revisionIdParam(c *gin.Context) (uint64, bool) {
	revisionId, err := strconv.ParseUint(c.Param("revisionId"), 10, 64)
	if err != nil || revisionId == 0 {
		result.Error(c, "版本参数无效")
		return 0, false
	}
	return revisionId, true
}

// CreateDraft 自动保存新建草稿：直接以草稿形态创建文章行（is_published = 0），
// 让作者在"还没想好标题/分类"的阶段就能安心打字。发布期校验在这里全部让位：
// 标题可空（落为占位标题）、分类可为 0、别名非法时静默回退 hashids 自动别名。
// 自动保存不产生版本历史——第一次显式保存（/save）才留痕。
func (h *Handler) CreateDraft(c *gin.Context) {
	var req request.PostDraftCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		result.Error(c, "参数错误")
		return
	}
	payload := req.Payload
	payload.Title = strings.TrimSpace(payload.Title)
	if payload.Title == "" {
		payload.Title = draftTitleFallback
	}
	payload.PostSlug = strings.TrimSpace(payload.PostSlug)
	if payload.PostSlug != "" && !validCustomSlug(payload.PostSlug, 0) {
		// 非法或已被占用的自定义别名静默丢弃，改用服务层补写的 hashids，
		// 自动保存永远不该弹错误框
		payload.PostSlug = ""
	}
	payload.Tags = normalizeTags(payload.Tags)
	payload.Series = strings.TrimSpace(payload.Series)

	postObj := model.Post{
		Title:       payload.Title,
		PostSlug:    payload.PostSlug,
		PostContent: payload.PostContent,
		Summary:     payload.Summary,
		CoverImage:  payload.CoverImage,
		Series:      payload.Series,
		CategoryId:  payload.CategoryId,
		Type:        payload.Type,
		IsPublished: 0,
	}
	// 作者归属与 /save 同源：请求显式带 author 的场景不存在（自动保存载荷没有
	// 该字段），一律取当前登录用户名，兜底 "佚名"
	if username := c.GetString("username"); strings.TrimSpace(username) != "" {
		postObj.Author = username
	} else {
		postObj.Author = "佚名"
	}

	var id uint64
	err := global.GORM.Transaction(func(tx *gorm.DB) error {
		pid, err := postService.NewPostService(tx).SavePost(postObj)
		if err != nil {
			return err
		}
		id = pid
		// 草稿也带标签关联：编辑器自动保存的载荷里有标签，前台预览与后续
		// 编辑都要能还原
		return replacePostTags(tx, pid, payload.Tags, false)
	})
	if err != nil {
		result.Error(c, err.Error())
		return
	}

	finalSlug := payload.PostSlug
	if finalSlug == "" {
		finalSlug, _ = hash.New().HashidsEncode([]int{int(id)})
	}
	result.Ok(c, gin.H{
		"postId":   id,
		"postSlug": finalSlug,
		"version":  uint64(0),
	})
}

// UpsertDraft 落库编辑器自动保存的工作草稿（每篇最多一条，重复保存即覆盖）。
// 只写 post_draft：已发布文章在作者编辑期间对外仍呈现已保存的内容，未发布
// 文章的正式内容也不被自动保存污染——只有显式保存才写文章行。
func (h *Handler) UpsertDraft(c *gin.Context) {
	postId, ok := h.postRefParam(c)
	if !ok {
		return
	}
	var req request.PostDraftSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		result.Error(c, "参数错误")
		return
	}
	// 载荷按编辑器原样存储（标题为空也照存：那是编辑器的瞬时真实状态），
	// 仅标签做规整去重，避免自动保存把垃圾数据灌进标签关联
	payload := req.Payload
	payload.Tags = normalizeTags(payload.Tags)
	savedAt, base, err := h.Service.PostService.SaveDraft(postId, payload, req.BaseVersion, c.GetString("username"))
	if err != nil {
		result.Error(c, err.Error())
		return
	}
	result.Ok(c, gin.H{
		"savedAt":     savedAt,
		"baseVersion": base,
	})
}

// GetPostDraft 读取工作草稿。没有草稿时 payload 为 null，postVersion 仍然
// 回传——编辑器据此判断文章是否在草稿开始编辑后被别处保存过（草稿的
// baseVersion 与 postVersion 不再一致即为过期）。
func (h *Handler) GetPostDraft(c *gin.Context) {
	postId, ok := h.postRefParam(c)
	if !ok {
		return
	}
	draft, postVersion, err := h.Service.PostService.GetDraft(postId)
	if err != nil {
		result.Error(c, err.Error())
		return
	}
	if draft == nil {
		result.Ok(c, gin.H{
			"payload":     nil,
			"postVersion": postVersion,
		})
		return
	}
	var payload model.PostPayload
	if err := json.Unmarshal([]byte(draft.Payload), &payload); err != nil {
		result.Error(c, "草稿数据损坏")
		return
	}
	result.Ok(c, gin.H{
		"payload":     payload,
		"baseVersion": draft.BaseVersion,
		"updateTime":  draft.UpdateTime,
		"updateBy":    draft.UpdateBy,
		"postVersion": postVersion,
	})
}

// DeletePostDraft 丢弃工作草稿。幂等：草稿本就不存在（例如刚显式保存完被
// 清掉）同样返回成功，前端不必先查再删。
func (h *Handler) DeletePostDraft(c *gin.Context) {
	postId, ok := h.postRefParam(c)
	if !ok {
		return
	}
	if err := h.Service.PostService.DeleteDraft(postId); err != nil {
		result.Error(c, err.Error())
		return
	}
	result.Ok(c, nil)
}

// ListRevisions 分页列出文章版本历史（不含正文快照），最新在前。
func (h *Handler) ListRevisions(c *gin.Context) {
	postId, ok := h.postRefParam(c)
	if !ok {
		return
	}
	var postCount int64
	if err := global.GORM.Table(model.TPostsTable).
		Where("post_id", postId).
		Count(&postCount).Error; err != nil || postCount == 0 {
		result.Error(c, "文章不存在")
		return
	}
	var req request.PageRequest
	if err := c.ShouldBind(&req); err != nil {
		result.Error(c, "参数错误")
		return
	}
	// 自动保存场景下前端可能传很大的 pageSize 一次拉全，服务端封顶 100
	if req.PageNum <= 0 {
		req.PageNum = 1
	}
	if req.PageSize <= 0 {
		req.PageSize = 20
	}
	if req.PageSize > 100 {
		req.PageSize = 100
	}
	revisions, total, err := h.Service.PostService.ListRevisions(postId, req.PageNum, req.PageSize)
	if err != nil {
		result.Error(c, err.Error())
		return
	}
	result.Ok(c, page.PaginationInfo(revisions, req.PageNum, req.PageSize, int(total)))
}

// GetPostRevision 取单条版本详情（含正文快照），恢复预览用。
func (h *Handler) GetPostRevision(c *gin.Context) {
	postId, ok := h.postRefParam(c)
	if !ok {
		return
	}
	revisionId, ok := revisionIdParam(c)
	if !ok {
		return
	}
	revision, err := h.Service.PostService.GetRevision(postId, revisionId)
	if err != nil {
		result.Error(c, err.Error())
		return
	}
	var payload model.PostPayload
	if err := json.Unmarshal([]byte(revision.Payload), &payload); err != nil {
		result.Error(c, "版本快照损坏")
		return
	}
	result.Ok(c, gin.H{
		"payload":    payload,
		"title":      revision.Title,
		"wordCount":  revision.WordCount,
		"kind":       revision.Kind,
		"version":    revision.Version,
		"createTime": revision.CreateTime,
		"createBy":   revision.CreateBy,
	})
}

// RestorePostRevision 把历史版本的内容写回文章行。恢复的是"内容"：发布状态、
// 发布时间、置顶、阅读量、创建时间、作者一概不动。一个事务内完成内容回写、
// 版本推进、恢复留痕与工作草稿清理，任一步失败全部回滚。
func (h *Handler) RestorePostRevision(c *gin.Context) {
	postId, ok := h.postRefParam(c)
	if !ok {
		return
	}
	revisionId, ok := revisionIdParam(c)
	if !ok {
		return
	}
	revision, err := h.Service.PostService.GetRevision(postId, revisionId)
	if err != nil {
		result.Error(c, err.Error())
		return
	}
	var payload model.PostPayload
	if err := json.Unmarshal([]byte(revision.Payload), &payload); err != nil {
		result.Error(c, "版本快照损坏，无法恢复")
		return
	}
	// 加载存量行：文章不存在或已软删除则不可恢复（不把删除的文章写"活"）
	var old model.Post
	if err := global.GORM.Table(model.TPostsTable).
		Where("post_id", postId).
		Take(&old).Error; err != nil || old.IsDeleted == 1 {
		result.Error(c, "文章不存在")
		return
	}
	// 生效 slug 与编辑更新同一套规则：快照别名为空、非法或如今已被别的文章
	// 占用时，保留文章当前别名（别名改动会让旧 URL 失效，能不改就不改）
	slug := strings.TrimSpace(payload.PostSlug)
	if slug == "" || !validCustomSlug(slug, postId) {
		slug = old.PostSlug
	}
	payload.Tags = normalizeTags(payload.Tags)
	username := c.GetString("username")

	var newVersion uint64
	err = global.GORM.Transaction(func(tx *gorm.DB) error {
		svc := postService.NewPostService(tx)
		if err := svc.RestorePostContent(postId, payload, slug); err != nil {
			return err
		}
		// 恢复不与基准版本比较（restore always wins），推进后的真实版本回读为准
		if err := tx.Table(model.TPostsTable).
			Select("version").
			Where("post_id", postId).
			Scan(&newVersion).Error; err != nil {
			return errors.New("读取文章版本失败: " + err.Error())
		}
		// 恢复同样留一条 restore 版本，历史不被覆盖，作者随时可以恢复回来
		if err := svc.RecordRevision(postId, payload, model.RevisionKindRestore, newVersion, username, false); err != nil {
			return err
		}
		// 标签关联按快照重建
		if err := replacePostTags(tx, postId, payload.Tags, true); err != nil {
			return err
		}
		// 草稿基于的是旧内容，恢复后立即失效
		return svc.DeleteDraft(postId)
	})
	if err != nil {
		result.Error(c, err.Error())
		return
	}
	middleware.ClearPageCache()
	result.Ok(c, gin.H{
		"version":    newVersion,
		"revisionId": revisionId,
	})
}

// DeletePostRevision 删除单条版本。版本不属于该文章（或不存在）返回 400。
func (h *Handler) DeletePostRevision(c *gin.Context) {
	postId, ok := h.postRefParam(c)
	if !ok {
		return
	}
	revisionId, ok := revisionIdParam(c)
	if !ok {
		return
	}
	if err := h.Service.PostService.DeleteRevision(postId, revisionId); err != nil {
		result.Error(c, err.Error())
		return
	}
	result.Ok(c, nil)
}
