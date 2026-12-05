package post

import (
	"errors"
	"net/url"
	"reflect"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"gitee.com/jieepre/keepblog/global"
	"gitee.com/jieepre/keepblog/internal/middleware"
	"gitee.com/jieepre/keepblog/internal/model"
	"gitee.com/jieepre/keepblog/internal/model/request"
	"gitee.com/jieepre/keepblog/internal/pkg/core"
	postService "gitee.com/jieepre/keepblog/internal/service/post"
	"gitee.com/jieepre/keepblog/internal/service/tag"
	"gitee.com/jieepre/keepblog/pkg"
	"gitee.com/jieepre/keepblog/pkg/hash"
	"gitee.com/jieepre/keepblog/pkg/notify"
	"gitee.com/jieepre/keepblog/pkg/result"
	"github.com/gin-gonic/gin"
)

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
		return replacePostTags(tx, pid, normalizeTags(req.Tags), false)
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

	hid, _ := hash.New().HashidsEncode([]int{int(id)})
	result.Ok(c, gin.H{
		"postId":   id,
		"postSlug": hid,
	})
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

	// 请求没带的字段保留库中原值（显式传空串才是清空）
	req.FillOmitted(&postObj, old)

	err := global.GORM.Transaction(func(tx *gorm.DB) error {
		if err := postService.NewPostService(tx).UpdatePost(postObj); err != nil {
			return err
		}
		// 服务层 UpdatePost 会把 0 的发布状态还原为旧值（直调服务层的调用方
		// 依赖该保护），显式要求取消发布时在同一事务内补一次定向更新
		if req.Published != nil && *req.Published == 0 && old.IsPublished != 0 {
			if err := postService.NewPostService(tx).PublishArticle(model.Post{
				PostId:      req.PostId,
				IsPublished: 0,
			}); err != nil {
				return err
			}
		}
		// Tags 为 nil 表示请求没带标签：保留原有标签关联
		if req.Tags == nil {
			return nil
		}
		return replacePostTags(tx, req.PostId, normalizeTags(req.Tags), true)
	})
	if err != nil {
		result.Error(c, err.Error())
		return
	}

	// 发布通知仅在"未发布 → 已发布"翻转时触发，普通编辑不重复打扰
	if postObj.IsPublished == 1 && old.IsPublished == 0 {
		h.notifyPublished(postObj)
	}
	middleware.ClearPageCache()

	result.Ok(c, gin.H{
		"postId":   postObj.PostId,
		"postSlug": postObj.PostSlug,
	})
}

func (h *Handler) PublishPost(c *gin.Context) {
	var postObj model.Post
	err := c.ShouldBindJSON(&postObj)
	if err != nil {
		result.Error(c, "参数错误")
		return
	}
	err = h.Service.PostService.PublishArticle(postObj)
	if err != nil {
		result.Error(c, err.Error())
		return
	}
	// 列表页"发布"开关翻到已发布时通知
	if postObj.IsPublished == 1 {
		h.notifyPublished(postObj)
	}
	middleware.ClearPageCache()
	result.Ok(c, nil)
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

func parsePostID(param string) (int, error) {
	if ids, err := hash.New().HashidsDecode(param); err == nil && len(ids) > 0 {
		return ids[0], nil
	}
	if id, err := strconv.Atoi(param); err == nil && id > 0 {
		return id, nil
	}
	return 0, errors.New("无效的文章参数")
}

func (h *Handler) DetailPost(c *gin.Context) {
	param := c.Param("postId")
	postId, err := parsePostID(param)
	if err != nil {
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
	postId, err := parsePostID(param)
	if err != nil {
		result.Error(c, "参数错误")
		return
	}
	err = h.Service.PostService.DeletePost(postId)
	if err != nil {
		result.Error(c, "删除失败")
		return
	}
	middleware.ClearPageCache()
	result.Ok(c, "ok")
}

func (h *Handler) UpdatePostCoverImag(c *gin.Context) {
	param := c.Param("postId")
	postId, err := parsePostID(param)
	if err != nil {
		result.Error(c, "参数错误")
		return
	}
	err = h.Service.PostService.UpdatePostCoverImag(postId)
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
