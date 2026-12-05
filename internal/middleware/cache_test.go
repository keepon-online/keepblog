package middleware

import (
	"crypto/md5"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// newCacheContext 构造带指定 URL 请求的测试上下文
func newCacheContext(url string) *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, url, nil)
	return c
}

// TestGenerateCacheKey_PreviewTokenNeverCached 查询串含 preview_token 时必须
// 返回空键（不读也不写缓存）：预览页是绕过可见性过滤的私有视图，进共享缓存
// 既泄露草稿内容，又会在令牌过期后继续以旧缓存应答同一 URL。
func TestGenerateCacheKey_PreviewTokenNeverCached(t *testing.T) {
	cases := []string{
		"/post/draft-post?preview_token=abc",
		"/post/draft-post?preview_token=abc.def",
		"/post/draft-post?page=2&preview_token=abc",
	}
	for _, url := range cases {
		if got := generateCacheKey(newCacheContext(url)); got != "" {
			t.Errorf("generateCacheKey(%q) = %q, want 空串", url, got)
		}
	}
}

// TestGenerateCacheKey_NormalPathsUnchanged 预览排除不得影响普通路径的键生成。
func TestGenerateCacheKey_NormalPathsUnchanged(t *testing.T) {
	want := fmt.Sprintf("page:%x", md5.Sum([]byte("cache:/post/go-quickstart")))
	if got := generateCacheKey(newCacheContext("/post/go-quickstart")); got != want {
		t.Errorf("generateCacheKey(无查询) = %q, want %q", got, want)
	}

	wantQuery := fmt.Sprintf("page:%x", md5.Sum([]byte("cache:/post/go-quickstart?page=2")))
	if got := generateCacheKey(newCacheContext("/post/go-quickstart?page=2")); got != wantQuery {
		t.Errorf("generateCacheKey(普通查询) = %q, want %q", got, wantQuery)
	}

	// 管理路径排除逻辑保持原样
	if got := generateCacheKey(newCacheContext("/api/v1/site/post/list")); got != "" {
		t.Errorf("generateCacheKey(/api/...) = %q, want 空串", got)
	}
}
