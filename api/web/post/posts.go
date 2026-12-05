package post

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"gitee.com/jieepre/keepblog/config"
	"gitee.com/jieepre/keepblog/internal/model"
	"gitee.com/jieepre/keepblog/internal/model/system"
	inpkg "gitee.com/jieepre/keepblog/internal/pkg"
	"gitee.com/jieepre/keepblog/internal/pkg/core"
	"gitee.com/jieepre/keepblog/internal/pkg/previewtoken"
	"gitee.com/jieepre/keepblog/pkg/md"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	*core.Context
}

// renderNotFound 输出真正的 404（此前用 200 渲染 404 页构成软 404，会被
// 搜索引擎当作有效页面收录）。站点信息尽力获取，仅用于补齐页面标题。
func (h *Handler) renderNotFound(c *gin.Context) {
	site, _ := h.Service.WebSiteService.GetWebSite()
	if site == nil {
		site = &system.WebSite{}
	}
	c.HTML(http.StatusNotFound, "404.html", gin.H{"site": site})
}

func (h *Handler) Post(c *gin.Context) {
	ref := c.Param("hashids")
	targetPostId, ok := h.Service.PostService.ResolvePostRef(ref)
	if !ok {
		h.renderNotFound(c)
		return
	}
	// 预览模式：携带合法预览令牌且令牌指向本文时，绕过可见性过滤加载任意状态
	// 的文章且不增加阅读数。令牌缺失/过期/被篡改/与 URL 指向不一致一律按普通
	// 访问处理（草稿等不可见内容自然走到 404），不向匿名访客泄露任何信息。
	noindex := false
	if token := c.Query("preview_token"); token != "" {
		if pid, valid := previewtoken.Verify(token); valid && pid == uint64(targetPostId) {
			noindex = true
		}
	}
	var posts *model.Post
	if noindex {
		posts, _ = h.Service.PostService.GetPostDetail(targetPostId)
	} else {
		posts, _ = h.Service.PostService.GetPost(targetPostId)
	}
	// GetPost 对不存在/草稿/未到点定时文章返回零值结构体而非 nil，
	// 只判 nil 会把空白文章页以 200 渲染出去（软 404）。
	// 预览路径加载的是任意状态，已删除的文章要在这里单独拦下（令牌签发后文章
	// 仍可能被删除，令牌在有效期内还没过期）。
	if posts == nil || posts.PostId == 0 || posts.IsDeleted == 1 {
		h.renderNotFound(c)
		return
	}
	// 预览要呈现的是作者"此刻看到的编辑器"，不是上次保存的结果：文章有工作
	// 草稿时以草稿载荷覆盖渲染副本。只改内存副本，文章行与分类归属（categoryId
	// 决定分类页收录，作者尚未定稿的选择不生效）都不受影响；slug 也不覆盖，
	// canonical 仍指向文章自身的正式地址。
	if noindex {
		if draft, _, draftErr := h.Service.PostService.GetDraft(posts.PostId); draftErr == nil && draft != nil && draft.Payload != "" {
			var payload model.PostPayload
			if err := json.Unmarshal([]byte(draft.Payload), &payload); err == nil {
				draftView := *posts
				if strings.TrimSpace(payload.Title) == "" {
					draftView.Title = "未命名草稿"
				} else {
					draftView.Title = payload.Title
				}
				draftView.PostContent = payload.PostContent
				draftView.Summary = payload.Summary
				draftView.CoverImage = payload.CoverImage
				draftView.Series = payload.Series
				draftView.Type = payload.Type
				draftView.Tags = payload.Tags
				posts = &draftView
			}
		}
	}
	if noindex {
		// 预览页是带访问凭证的私有视图，明确要求搜索引擎不收录、不沿链爬取
		c.Header("X-Robots-Tag", "noindex, nofollow")
	}
	// 摘要为空时以正文纯文本兜底：meta description / og / JSON-LD / RSS
	// 都依赖它，空摘要等于把搜索摘要完全交给搜索引擎自行截取。
	if posts.Summary == "" {
		posts.Summary = md.Excerpt([]byte(posts.PostContent), 120)
	}
	site, err := h.Service.WebSiteService.GetWebSite()
	if err != nil {
		c.HTML(http.StatusInternalServerError, "error.html", nil)
		return
	}
	sidebarInfo := h.Service.SidebarService.Sidebar()
	rendered := md.Render([]byte(posts.PostContent))
	// og:image 兜底：无封面文章分享到社交平台时没有卡片图，取正文第一张
	// 插图顶上；正文也无图则保持为空，模板按 summary 卡片渲染。
	// 只改内存值，封面字段落库仍以用户在后台设置的为准。
	if posts.CoverImage == "" {
		posts.CoverImage = firstImageSrc(rendered.HTML)
	}
	// 上一篇/下一篇/相关文章：查询失败不中断渲染，传 nil 时模板用 {{if}} 跳过。
	prevPost, nextPost, _ := h.Service.PostService.GetAdjacentPosts(posts.PostId, posts.PubTime)
	relatedPosts, _ := h.Service.PostService.GetRelatedPosts(posts.PostId, posts.Tags, 6)
	// 系列导航：同系列文章按发布时间升序列出，查询失败不中断渲染。
	var seriesPosts []model.SeriesPost
	if posts.Series != "" {
		seriesPosts, _ = h.Service.PostService.GetSeriesPosts(posts.Series)
	}
	c.HTML(http.StatusOK, "post.html", gin.H{
		"posts":   posts,
		"content": rendered.HTML,
		"toc":     rendered.TOC,
		"stats":   rendered.Stats,
		// 正文用到公式 / 图表时提前预加载对应库，见 pkg/md/assets.go
		"preloadScripts":  rendered.PreloadScripts(),
		"artalk":          config.Get().Artalk,
		"site":            site,
		"canonical":       inpkg.CanonicalURL(site.URL, "/post/"+posts.PostSlug),
		"tags":            sidebarInfo.Tag,
		"categories":      sidebarInfo.Category,
		"latestPosts":     sidebarInfo.LatestPosts,
		"cardInfo":        sidebarInfo.CardInfo,
		"sidebarArchives": sidebarInfo.SidebarArchives,
		"webInfo":         sidebarInfo.WebInfo,
		"prevPost":        prevPost,
		"nextPost":        nextPost,
		"relatedPosts":    relatedPosts,
		"seriesPosts":     seriesPosts,
		// 预览访问为 true：head.html 据此输出 robots noindex meta
		"noindex": noindex,
	})
}

// imgSrcRegexp 提取渲染后 HTML 中第一张 <img> 的 src。goldmark 渲染的属性
// 顺序固定（src 最前），这里只做兜底取图，容错优先于严格解析。
var imgSrcRegexp = regexp.MustCompile(`<img\s[^>]*src="([^"]+)"`)

// firstImageSrc 返回 HTML 中第一张图片的 src，无图返回空串。
func firstImageSrc(html string) string {
	m := imgSrcRegexp.FindStringSubmatch(html)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}
