package post

import (
	"errors"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"time"

	"gorm.io/gorm"

	"gitee.com/jieepre/keepblog/global"
	apperrors "gitee.com/jieepre/keepblog/internal/errors"
	"gitee.com/jieepre/keepblog/internal/middleware"
	"gitee.com/jieepre/keepblog/internal/model"
	"gitee.com/jieepre/keepblog/internal/model/request"
	"gitee.com/jieepre/keepblog/internal/pkg/core"
	"gitee.com/jieepre/keepblog/internal/pkg/previewtoken"
	postService "gitee.com/jieepre/keepblog/internal/service/post"
	"gitee.com/jieepre/keepblog/internal/service/tag"
	"gitee.com/jieepre/keepblog/pkg"
	"gitee.com/jieepre/keepblog/pkg/hash"
	"gitee.com/jieepre/keepblog/pkg/notify"
	"gitee.com/jieepre/keepblog/pkg/result"
	"github.com/gin-gonic/gin"
)

// previewTokenTTL 预览令牌有效期。够作者核对一遍排版即可，过短会打断
// 预览节奏，过长则草稿泄露窗口变大。
const previewTokenTTL = 10 * time.Minute

type Handler struct {
	*core.Context
}

// validationMessages 把校验规则翻译成用户能看懂的中文文案，第一个失败字段决定
// 提示内容（键为请求结构体的字段逻辑名）。
var validationMessages = map[string]string{
	"Title":       "标题不能为空且不超过 200 字",
	"PostContent": "正文不能为空",
	"CategoryId":  "请选择有效的文章分类",
	"CoverImage":  "封面地址过长",
	"Summary":     "摘要不超过 500 字",
	"Series":      "系列名不超过 50 字",
	"Tags":        "标签最多 20 个，单个不超过 30 字",
	"Published":   "发布状态无效",
	"PostSlug":    "别名过长",
	"Author":      "作者名过长",
	"Type":        "文章类型无效",
	"PostId":      "缺少文章 ID",
}

// validatorFieldError 与 validator.FieldError 的方法子集同形，只取字段名。
// gin v1.12 起 binding 包不再转发 ValidationErrors 别名，直接 import validator
// 又会把 go.mod 里的间接依赖变成直接依赖（不 tidy 就不一致），故经元素级接口
// 断言取值，校验规则仍只维护在请求结构体的 binding tag 上。
type validatorFieldError interface {
	Field() string
}

// firstInvalidField 取校验错误中第一个失败字段的逻辑名（如 "Title"、"Tags[2]"）。
// validator 的错误是"元素各自实现 Field() 的切片"，切片类型跨包无法直接断言，
// 这里用反射逐元素读取；非切片错误（JSON 语法错误等）返回空串。
func firstInvalidField(err error) string {
	for e := err; e != nil; e = errors.Unwrap(e) {
		errs := reflect.ValueOf(e)
		if errs.Kind() != reflect.Slice {
			continue
		}
		for i := 0; i < errs.Len(); i++ {
			fe, ok := errs.Index(i).Interface().(validatorFieldError)
			if !ok || fe.Field() == "" {
				continue
			}
			// dive 校验的字段名形如 "Tags[3]"，截掉下标回退到字段级文案
			field := fe.Field()
			if idx := strings.IndexByte(field, '['); idx >= 0 {
				field = field[:idx]
			}
			return field
		}
	}
	return ""
}

// bindingErrorMessage 把 ShouldBindJSON 的校验错误翻译成一条中文提示，
// 第一个失败字段决定文案；识别不了的字段回退为"参数错误"。
func bindingErrorMessage(err error) string {
	if field := firstInvalidField(err); field != "" {
		if msg, ok := validationMessages[field]; ok {
			return msg
		}
	}
	return "参数错误"
}

// isHTTPURL 判断是否为合法的 http(s) 链接。封面字段用它拒绝编辑器误传的
// data: 内联图片（单条动辄数 MB，存库与列表渲染都吃不消）。
func isHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// normalizeTags 规整标签列表：去首尾空白、丢弃空串、按精确匹配去重且保持顺序。
func normalizeTags(tags []string) []string {
	normalized := make([]string, 0, len(tags))
	seen := make(map[string]struct{}, len(tags))
	for _, tagName := range tags {
		tagName = strings.TrimSpace(tagName)
		if tagName == "" {
			continue
		}
		if _, dup := seen[tagName]; dup {
			continue
		}
		seen[tagName] = struct{}{}
		normalized = append(normalized, tagName)
	}
	return normalized
}

// replacePostTags 在事务内重建文章的标签关联。标签按名幂等创建；任一步失败整体回滚，
// 不再像以前那样用 `_ =` 吞掉错误。
func replacePostTags(tx *gorm.DB, postId uint64, tags []string, deleteOld bool) error {
	if deleteOld {
		if err := tx.Table(model.TPostTagTable).
			Where("post_id", postId).
			Delete(&model.PostTag{}).Error; err != nil {
			return errors.New("清理旧标签关联失败: " + err.Error())
		}
	}
	// 标签服务读写都走自己持有的 db 字段，必须用事务 tx 构造，
	// 否则幂等创建会绕开事务，失败时留下孤儿标签
	tagService := tag.NewTagService(tx)
	for _, tagName := range tags {
		tagId, err := tagService.Save(model.Tag{TagName: tagName})
		if err != nil {
			return errors.New("保存标签失败: " + err.Error())
		}
		postTag := model.PostTag{
			TagId:  tagId,
			PostId: postId,
		}
		if err := tx.Table(model.TPostTagTable).Create(&postTag).Error; err != nil {
			return errors.New("写入标签关联失败: " + err.Error())
		}
	}
	return nil
}

// bindPostSaveRequest 绑定并校验保存/更新文章的请求体。校验失败时把第一个
// 不合法字段翻译成一条中文提示直接写响应，返回 false 表示终止处理。
func (h *Handler) bindPostSaveRequest(c *gin.Context) (request.PostSaveRequest, bool) {
	var req request.PostSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		result.Error(c, bindingErrorMessage(err))
		return req, false
	}
	// 纯空白标题能通过 min=1（按长度计），trim 后落库会变成空串，一并拦下
	if strings.TrimSpace(req.Title) == "" {
		result.Error(c, validationMessages["Title"])
		return req, false
	}
	return req, true
}

// checkCover 校验封面：允许留空（前台以星空流星效果兜底），非空必须是 http(s) 链接。
func checkCover(c *gin.Context, raw string) bool {
	if raw == "" || isHTTPURL(raw) {
		return true
	}
	result.Error(c, "封面地址必须是 http(s) 链接")
	return false
}

// checkCategory 校验分类必须真实存在。此前 categoryId 不校验，存进去的是悬空
// 引用，这篇文章永远不会出现在任何分类页里。
func (h *Handler) checkCategory(c *gin.Context, categoryId uint32) bool {
	if _, err := h.Service.CategoryService.GetCategory(categoryId); err != nil {
		result.Error(c, validationMessages["CategoryId"])
		return false
	}
	return true
}

// notifyPublished 发布通知。站点 URL 获取失败时用空串，通知侧自行拼接。
func (h *Handler) notifyPublished(post model.Post) {
	baseURL := ""
	if site, err := h.Service.WebSiteService.GetWebSite(); err == nil && site != nil {
		baseURL = site.URL
	}
	notify.PostPublished(post, baseURL)
}

func (h *Handler) SavePost(c *gin.Context) {
	req, ok := h.bindPostSaveRequest(c)
	if !ok {
		return
	}
	if req.PostId != 0 {
		result.Error(c, "新建文章不应携带文章 ID")
		return
	}
	if req.CoverImage != nil && !checkCover(c, *req.CoverImage) {
		return
	}
	if !h.checkCategory(c, req.CategoryId) {
		return
	}
	if !h.checkPostSlug(c, strings.TrimSpace(req.PostSlug), 0, "") {
		return
	}

	postObj := req.ToPost()
	// 优先保留请求中的 Author，若为空则取当前登录用户名，最后兜底为 "佚名"
	if strings.TrimSpace(postObj.Author) == "" {
		if username := c.GetString("username"); strings.TrimSpace(username) != "" {
			postObj.Author = username
		} else {
			postObj.Author = "佚名"
		}
	}
	// 封面图：直接保留用户传入的值（含明确留空以便前台展示星空流星效果），不再无条件覆盖 Pixabay

	var id uint64
	err := global.GORM.Transaction(func(tx *gorm.DB) error {
		pid, err := postService.NewPostService(tx).SavePost(postObj)
		if err != nil {
			return err
		}
		id = pid
		// 文章与标签关联要么同时落库、要么都不落库
		if err := replacePostTags(tx, pid, normalizeTags(req.Tags), false); err != nil {
			return err
		}
		// 新建也是一次显式保存，同样留下版本快照（请求的 version 字段在新建时被忽略，
		// 版本从 0 起算）。快照的生效别名 = 显式别名或服务层补写的 hashids。
		slug := postObj.PostSlug
		if slug == "" {
			slug, _ = hash.New().HashidsEncode([]int{int(pid)})
		}
		return postService.NewPostService(tx).RecordRevision(pid, revisionPayload(postObj, slug, normalizeTags(req.Tags)),
			model.RevisionKindSave, 0, c.GetString("username"), true)
	})
	if err != nil {
		result.Error(c, err.Error())
		return
	}

	// 新建即发布（含定时发布）时发通知
	if postObj.IsPublished == 1 {
		postObj.PostId = id
		h.notifyPublished(postObj)
	}
	middleware.ClearPageCache()

	// 回传最终生效的别名：显式指定时即请求值，留空时为服务层补写的 hashids
	finalSlug := postObj.PostSlug
	if finalSlug == "" {
		finalSlug, _ = hash.New().HashidsEncode([]int{int(id)})
	}
	result.Ok(c, gin.H{
		"postId":   id,
		"postSlug": finalSlug,
		"version":  uint64(0),
	})
}

// revisionPayload 汇总一次保存后的生效可编辑字段，作为版本快照的载荷。
// 指针字段在调用前已由 FillOmitted 展开为库中原值，这里只做字段搬运。
func revisionPayload(post model.Post, slug string, tags []string) model.PostPayload {
	return model.PostPayload{
		Title:       post.Title,
		PostContent: post.PostContent,
		Summary:     post.Summary,
		Tags:        tags,
		CategoryId:  post.CategoryId,
		CoverImage:  post.CoverImage,
		Series:      post.Series,
		Type:        post.Type,
		PostSlug:    slug,
	}
}

func (h *Handler) UpdatePost(c *gin.Context) {
	req, ok := h.bindPostSaveRequest(c)
	if !ok {
		return
	}
	if req.PostId == 0 {
		result.Error(c, validationMessages["PostId"])
		return
	}
	if req.CoverImage != nil && !checkCover(c, *req.CoverImage) {
		return
	}
	if !h.checkCategory(c, req.CategoryId) {
		return
	}

	postObj := req.ToPost()
	// 若 Author 为空，补充当前登录用户
	if strings.TrimSpace(postObj.Author) == "" {
		if username := c.GetString("username"); strings.TrimSpace(username) != "" {
			postObj.Author = username
		}
	}

	// 加载存量行：不存在或已软删除的文章不再被更新"复活"
	var old model.Post
	if err := global.GORM.Table(model.TPostsTable).
		Where("post_id", req.PostId).
		Take(&old).Error; err != nil || old.IsDeleted == 1 {
		result.Error(c, "文章不存在")
		return
	}

	// 别名校验要在读到存量行之后做：编辑器原样回传当前别名属于"没有改动"，直接放行。
	// 系统自动生成的别名是 hashids（含大写字母），不满足自定义别名的格式规则——
	// 不豁免的话，所有自动别名的存量文章点一次"更新"都会被 400 拒绝。
	// 真正改了别名才按规则校验，唯一性排除本文自身。
	if !h.checkPostSlug(c, strings.TrimSpace(req.PostSlug), req.PostId, old.PostSlug) {
		return
	}

	// 请求没带的字段保留库中原值（显式传空串才是清空）
	req.FillOmitted(&postObj, old)

	// 乐观锁基准：请求携带 version 时以其为准，未携带则以当前库中版本推进
	// （旧客户端与其他调用方不受校验约束）。check-and-set 在事务内原子执行，
	// 版本已被他人推进时整个事务回滚并以 409 冲突响应。
	expectedVersion := old.Version
	if req.Version != nil {
		expectedVersion = *req.Version
	}
	username := c.GetString("username")

	err := global.GORM.Transaction(func(tx *gorm.DB) error {
		svc := postService.NewPostService(tx)
		// 先原子推进版本再写内容列：冲突时内容尚未写入，回滚即干净退出
		if err := svc.BumpVersionWithCheck(req.PostId, expectedVersion); err != nil {
			return err
		}
		if err := svc.UpdatePost(postObj); err != nil {
			return err
		}
		// 服务层 UpdatePost 会把 0 的发布状态还原为旧值（直调服务层的调用方
		// 依赖该保护），显式要求取消发布时在同一事务内补一次定向更新
		if req.Published != nil && *req.Published == 0 && old.IsPublished != 0 {
			if err := svc.PublishArticle(model.Post{
				PostId:      req.PostId,
				IsPublished: 0,
			}); err != nil {
				return err
			}
		}
		// Tags 为 nil 表示请求没带标签：保留原有标签关联
		if req.Tags != nil {
			if err := replacePostTags(tx, req.PostId, normalizeTags(req.Tags), true); err != nil {
				return err
			}
		}
		// 版本快照记录本次保存的生效内容：请求展开值 + 未携带字段保留的库中原值。
		// Tags 传 nil 让服务层按文章当前标签补齐（请求未携带时关联未被改动）。
		// CAS 刚把版本从 expectedVersion 推进到 expectedVersion+1，快照记录新版本。
		var revTags []string
		if req.Tags != nil {
			revTags = normalizeTags(req.Tags)
		}
		effectiveSlug := postObj.PostSlug
		if effectiveSlug == "" {
			effectiveSlug = old.PostSlug
		}
		if err := svc.RecordRevision(req.PostId, revisionPayload(postObj, effectiveSlug, revTags),
			model.RevisionKindSave, expectedVersion+1, username, true); err != nil {
			return err
		}
		// 显式保存后工作草稿即告作废：它承载的是"尚未保存的修改"，这次保存已经把
		// 内容落库，再留着会让下次进入编辑器误提示"有未发布的修改"
		return svc.DeleteDraft(req.PostId)
	})
	if err != nil {
		var conflict *postService.VersionConflictError
		if errors.As(err, &conflict) {
			// 409 冲突：metadata 带回库中当前版本，前端据此 reload
			result.Fail(c, apperrors.Conflict(conflict.Error()).WithMetadata("currentVersion", conflict.CurrentVersion))
			return
		}
		result.Error(c, err.Error())
		return
	}

	// 发布通知仅在"未发布 → 已发布"翻转时触发，普通编辑不重复打扰
	if postObj.IsPublished == 1 && old.IsPublished == 0 {
		h.notifyPublished(postObj)
	}
	middleware.ClearPageCache()

	// postSlug 回传最终生效值：请求未携带时为服务层保留的库中原值
	finalSlug := postObj.PostSlug
	if finalSlug == "" {
		finalSlug = old.PostSlug
	}
	result.Ok(c, gin.H{
		"postId":   postObj.PostId,
		"postSlug": finalSlug,
		"version":  expectedVersion + 1,
	})
}

// PublishPost 列表页"发布开关"。请求见 request.PostPublishRequest：
//   - published 携带时按其值设置 is_published（0 下线 / 1 发布）；
//   - published 未携带时保持原状态，此时 publishNow 仍可让已发布的定时文章立即可见；
//   - publishNow 为 true 且文章"当下处于已发布"（published 显式为 1，或未携带但库里
//     已是已发布）时，同时把 pub_time 置为当前时刻。
func (h *Handler) PublishPost(c *gin.Context) {
	var req request.PostPublishRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		result.Error(c, "参数错误")
		return
	}
	// 先读存量行：既校验文章存在，也为通知规则与 publishNow 的
	// "是否本就处于已发布"判断提供基准
	var old model.Post
	if err := global.GORM.Table(model.TPostsTable).
		Where("post_id", req.PostId).
		Take(&old).Error; err != nil || old.IsDeleted == 1 {
		result.Error(c, "文章不存在")
		return
	}
	target := old.IsPublished
	if req.Published != nil {
		target = *req.Published
	}
	if req.Published != nil && target != old.IsPublished {
		if err := h.Service.PostService.PublishArticle(model.Post{
			PostId:      uint64(req.PostId),
			IsPublished: target,
		}); err != nil {
			result.Error(c, err.Error())
			return
		}
	}
	if target == 1 && req.PublishNow {
		if err := h.Service.PostService.PublishNow(req.PostId); err != nil {
			result.Error(c, err.Error())
			return
		}
	}
	// 通知规则与编辑接口同源：仅在"未发布 → 已发布"翻转时触发
	if target == 1 && old.IsPublished == 0 {
		h.notifyPublished(model.Post{PostId: uint64(req.PostId), Title: old.Title, PostSlug: old.PostSlug})
	}
	middleware.ClearPageCache()
	result.Ok(c, nil)
}

// PreviewToken 为文章签发前台预览令牌（未发布内容在前台主题中的预览入口）。
// 文章可处于任意状态，但必须存在且未软删除；令牌 TTL 固定 10 分钟。
func (h *Handler) PreviewToken(c *gin.Context) {
	var req request.PostPreviewTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		result.Error(c, "参数错误")
		return
	}
	var count int64
	if err := global.GORM.Table(model.TPostsTable).
		Where("post_id = ? AND is_deleted = 0", req.PostId).
		Count(&count).Error; err != nil || count == 0 {
		result.Error(c, "文章不存在")
		return
	}
	token, err := previewtoken.Sign(uint64(req.PostId), previewTokenTTL)
	if err != nil {
		result.Error(c, "签发预览令牌失败")
		return
	}
	result.Ok(c, gin.H{
		"token":     token,
		"expiresIn": int(previewTokenTTL.Seconds()),
	})
}

func (h *Handler) TopPost(c *gin.Context) {
	var postObj request.TopRequest
	err := c.ShouldBindJSON(&postObj)
	if err != nil {
		result.Error(c, "参数错误")
		return
	}
	err = h.Service.PostService.TopPost(postObj.PostId, postObj.Top)
	if err != nil {
		result.Error(c, err.Error())
		return
	}
	middleware.ClearPageCache()
	result.Ok(c, nil)
}

func (h *Handler) GetList(c *gin.Context) {
	var req request.PostRequest
	err := c.ShouldBind(&req)
	if err != nil {
		result.Error(c, "参数错误")
		return
	}
	posts, err := h.Service.PostService.GetList(req)
	if err != nil {
		result.Error(c, err.Error())
		return
	}
	result.Ok(c, posts)
}

// checkPostSlug 校验文章别名（编辑器显式传入非空 postSlug 时）：
// 格式为小写字母/数字/连字符且不以连字符开头结尾、长度 ≤ 80、不得占用后台
// API 路径字面量（公共 /post/<slug> 与后台路由混淆会造成路由黑洞）、且在全站
// 唯一（含软删除文章——已删除文章的旧别名不释放，避免复用后搜索引擎把
// 新文章当作旧页面的替补收录）。失败时写 400 中文提示，返回 false 终止处理。
//
// currentSlug 是文章当前的别名：请求原样回传它表示没有改动，不做任何校验
// （自动生成的 hashids 别名本就不符合自定义别名的格式规则）。
func (h *Handler) checkPostSlug(c *gin.Context, slug string, selfPostId uint64, currentSlug string) bool {
	if slug == "" || slug == currentSlug {
		return true
	}
	if len(slug) > 80 || !postSlugRegexp.MatchString(slug) {
		result.Error(c, "别名只能包含小写字母、数字和连字符，且不能用连字符开头或结尾")
		return false
	}
	if _, reserved := reservedPostSlugs[slug]; reserved {
		result.Error(c, "该别名为保留字，请换一个")
		return false
	}
	dup := global.GORM.Table(model.TPostsTable).
		Where("post_slug = ?", slug)
	if selfPostId != 0 {
		dup = dup.Where("post_id <> ?", selfPostId)
	}
	var count int64
	if err := dup.Count(&count).Error; err != nil {
		result.Error(c, "校验别名失败: "+err.Error())
		return false
	}
	if count > 0 {
		result.Error(c, "该别名已被占用")
		return false
	}
	return true
}

// postSlugRegexp 合法别名形态：小写字母/数字组成、可用单个连字符分段。
var postSlugRegexp = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// reservedPostSlugs 保留字：后台 /api/v1/site/post 下的固定路由段。公共
// /post/<slug> 虽是独立前缀，但别名一旦与这些字面量相同，后台按引用跳转
// （/api/v1/site/post/<ref> 形态的调用方）或未来的路由收敛都会踩到路由冲突，
// 直接禁止最省心。与 internal/router/admin.go 的 postRouter 保持同步。
var reservedPostSlugs = map[string]struct{}{
	"list": {}, "save": {}, "update": {}, "delete": {}, "detail": {},
	"new": {}, "edit": {}, "preview": {}, "preview-token": {},
	"random-cover": {}, "update-publish": {}, "update-top": {}, "update-cover": {},
	// 第四阶段新增的路由段：自动保存草稿与版本历史（与 postRouter 保持同步）
	"draft": {}, "revisions": {},
}

func (h *Handler) DetailPost(c *gin.Context) {
	param := c.Param("postId")
	postId, ok := h.Service.PostService.ResolvePostRef(param)
	if !ok {
		result.Error(c, "文章参数无效")
		return
	}
	post, err := h.Service.PostService.GetPostDetail(postId)
	if err != nil {
		result.Error(c, err.Error())
		return
	}
	// 兜底补齐：若库中 postSlug 为空，补齐并回写
	if post != nil && post.PostSlug == "" && post.PostId != 0 {
		hid, _ := hash.New().HashidsEncode([]int{int(post.PostId)})
		post.PostSlug = hid
		_ = h.Service.PostService.UpdatePostHashids(hid, post.PostId)
	}
	result.Ok(c, post)
}

func (h *Handler) DeletePost(c *gin.Context) {
	param := c.Param("postId")
	postId, ok := h.Service.PostService.ResolvePostRef(param)
	if !ok {
		result.Error(c, "参数错误")
		return
	}
	err := h.Service.PostService.DeletePost(postId)
	if err != nil {
		result.Error(c, "删除失败")
		return
	}
	middleware.ClearPageCache()
	result.Ok(c, "ok")
}

func (h *Handler) UpdatePostCoverImag(c *gin.Context) {
	param := c.Param("postId")
	postId, ok := h.Service.PostService.ResolvePostRef(param)
	if !ok {
		result.Error(c, "参数错误")
		return
	}
	err := h.Service.PostService.UpdatePostCoverImag(postId)
	if err != nil {
		result.Error(c, "更新失败,请稍后重试")
		return
	}
	middleware.ClearPageCache()
	result.Ok(c, "ok")
}

func (h *Handler) UpdatePostAllCoverImag(c *gin.Context) {
	err := h.Service.PostService.UpdatePostAllCoverImag()
	if err != nil {
		result.Error(c, "更新失败,请稍后重试")
		return
	}
	middleware.ClearPageCache()
	result.Ok(c, "ok")
}

// GetRandomCover 获取随机封面图（优先 Pixabay 高清图，异常时兜底默认美图壁纸）
func (h *Handler) GetRandomCover(c *gin.Context) {
	img := pkg.GetPixabayImage()
	if img == "" {
		img = pkg.CoverImage()
	}
	result.Ok(c, img)
}
