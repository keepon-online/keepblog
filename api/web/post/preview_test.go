package post

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gitee.com/jieepre/keepblog/config"
	"gitee.com/jieepre/keepblog/global"
	"gitee.com/jieepre/keepblog/internal/model"
	"gitee.com/jieepre/keepblog/internal/pkg/core"
	"gitee.com/jieepre/keepblog/internal/pkg/previewtoken"
	"gitee.com/jieepre/keepblog/internal/service"
	"gitee.com/jieepre/keepblog/internal/testutil"
	webTemplates "gitee.com/jieepre/keepblog/internal/web"
	"github.com/gin-gonic/gin"
)

// setupPreviewRouter 以应用启动同款方式装配前台文章路由与模板，
// 使预览断言落在真实渲染的 HTML 上。
func setupPreviewRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := testutil.NewTestDB(t)
	oldGorm := global.GORM
	global.GORM = db
	t.Cleanup(func() { global.GORM = oldGorm })

	// 预览令牌依赖 jwt.secret；artalk 需为非 nil 指针（模板会取其字段）
	if err := config.StoreForTest(map[string]any{
		"jwt":    map[string]any{"secret": "web-preview-test-secret-0123456789abcdef"},
		"artalk": map[string]any{"enable": false, "server": "", "site": ""},
	}); err != nil {
		t.Fatalf("写入测试配置失败: %v", err)
	}

	ctx := &core.Context{Service: service.InitAppService(db)}
	handler := &Handler{Context: ctx}

	tpl := template.Must(template.New("").Funcs(core.TemplateFunc()).ParseFS(webTemplates.Fs, "**/*.html"))
	r := gin.New()
	r.SetHTMLTemplate(tpl)
	r.GET("/post/:hashids", handler.Post)
	return r
}

// TestPost_PreviewTokenRendersDraft 预览令牌校验通过且指向本文时：
// 草稿以 200 渲染出真实内容，响应带 X-Robots-Tag，head 含 noindex meta，
// 且不增加阅读数；令牌缺失或与 URL 指向不一致时回落为普通访问（草稿 404）。
func TestPost_PreviewTokenRendersDraft(t *testing.T) {
	r := setupPreviewRouter(t)

	// 种子草稿 P90（未发布草稿，slug = draft-post）
	token, err := previewtoken.Sign(90, 10*time.Minute)
	if err != nil {
		t.Fatalf("签发预览令牌失败: %v", err)
	}

	readCount := func() uint32 {
		t.Helper()
		var p model.Post
		if err := global.GORM.Where("post_id = ?", 90).First(&p).Error; err != nil {
			t.Fatalf("读取草稿失败: %v", err)
		}
		return p.ReadCount
	}

	before := readCount()
	req := httptest.NewRequest(http.MethodGet, "/post/draft-post?preview_token="+token, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("预览草稿: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	if !strings.Contains(body, "未发布草稿") {
		t.Error("预览页应渲染出草稿标题")
	}
	if got := w.Header().Get("X-Robots-Tag"); got != "noindex, nofollow" {
		t.Errorf("X-Robots-Tag = %q, want noindex, nofollow", got)
	}
	if !strings.Contains(body, `name="robots"`) || !strings.Contains(body, "noindex") {
		t.Error("页面 head 应包含 robots noindex meta")
	}
	if after := readCount(); after != before {
		t.Errorf("预览后阅读数 = %d, want 保持 %d（预览不得计入阅读量）", after, before)
	}

	// 无令牌：普通访问，草稿 404（软 404 防线保持）
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/post/draft-post", nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("无令牌访问草稿: HTTP Status = %d, want 404", w.Code)
	}
	if got := w.Header().Get("X-Robots-Tag"); got != "" {
		t.Errorf("404 响应不应带 X-Robots-Tag, got %q", got)
	}

	// 令牌指向另一篇文章（post 1）：与 URL 不一致，按普通访问处理 → 404
	otherToken, _ := previewtoken.Sign(1, 10*time.Minute)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/post/draft-post?preview_token="+otherToken, nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("令牌与 URL 不一致: HTTP Status = %d, want 404", w.Code)
	}

	// 篡改令牌：与无令牌等效 → 404
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/post/draft-post?preview_token="+token+"x", nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("篡改令牌: HTTP Status = %d, want 404", w.Code)
	}
}

// TestPost_PreviewTokenOnPublishedPost 已发布文章带合法预览令牌同样走
// GetPostDetail（任意状态语义），内容正常渲染且标记 noindex。
func TestPost_PreviewTokenOnPublishedPost(t *testing.T) {
	r := setupPreviewRouter(t)

	token, err := previewtoken.Sign(1, 10*time.Minute)
	if err != nil {
		t.Fatalf("签发预览令牌失败: %v", err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/post/go-quickstart?preview_token="+token, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("预览已发布文章: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("X-Robots-Tag"); got != "noindex, nofollow" {
		t.Errorf("X-Robots-Tag = %q, want noindex, nofollow", got)
	}
}

// TestPost_PreviewTokenRejectsDeleted 令牌签发后文章被删除：令牌还在有效期内，
// 预览也不能把已删除的文章渲染出来。
func TestPost_PreviewTokenRejectsDeleted(t *testing.T) {
	r := setupPreviewRouter(t)

	token, err := previewtoken.Sign(90, 10*time.Minute)
	if err != nil {
		t.Fatalf("签发预览令牌失败: %v", err)
	}
	// 种子草稿 P90 在本用例里软删除，结束后恢复，不影响其它用例
	if err := global.GORM.Model(&model.Post{}).Where("post_id = ?", 90).Update("is_deleted", 1).Error; err != nil {
		t.Fatalf("软删除失败: %v", err)
	}
	t.Cleanup(func() {
		_ = global.GORM.Model(&model.Post{}).Where("post_id = ?", 90).Update("is_deleted", 0).Error
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/post/draft-post?preview_token="+token, nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("已删除文章带有效令牌预览: HTTP = %d, want 404", w.Code)
	}
}
