package middleware

import (
	"bytes"
	"crypto/md5"
	"fmt"
	"net/http"
	"strings"
	"time"

	"gitee.com/jieepre/keepblog/internal/cache"

	"github.com/gin-gonic/gin"
	"github.com/gookit/slog"
)

// CacheMiddleware 缓存中间件
func CacheMiddleware(duration time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 只缓存GET请求
		if c.Request.Method != http.MethodGet {
			c.Next()
			return
		}

		// 生成缓存键；被排除的路径返回空键，此时不读缓存也不写缓存
		// （此前空键被照常读写，不同 URL 会共享 "" 键互相串响应）
		cacheKey := generateCacheKey(c)
		if cacheKey == "" {
			c.Next()
			return
		}

		// 尝试从缓存获取
		var cachedResponse CachedResponse
		if cache.Exists(cacheKey) {
			if err := cache.Get(cacheKey, &cachedResponse); err == nil {
				// 设置响应头
				for key, value := range cachedResponse.Headers {
					c.Header(key, value)
				}
				c.Data(cachedResponse.StatusCode, cachedResponse.ContentType, cachedResponse.Body)
				c.Abort()
				return
			}
		}

		// 创建响应写入器
		writer := &responseWriter{
			ResponseWriter: c.Writer,
			body:           &bytes.Buffer{},
		}
		c.Writer = writer

		c.Next()

		// 缓存响应
		if writer.status >= 200 && writer.status < 300 {
			headers := make(map[string]string)
			for key, values := range writer.Header() {
				if len(values) > 0 {
					headers[key] = values[0]
				}
			}

			cachedResp := CachedResponse{
				StatusCode:  writer.status,
				Headers:     headers,
				Body:        writer.body.Bytes(),
				ContentType: writer.Header().Get("Content-Type"),
			}

			_ = cache.Set(cacheKey, cachedResp, duration)
		}
	}
}

// CachedResponse 缓存的响应
type CachedResponse struct {
	StatusCode  int               `json:"status_code"`
	Headers     map[string]string `json:"headers"`
	Body        []byte            `json:"body"`
	ContentType string            `json:"content_type"`
}

// responseWriter 自定义响应写入器
type responseWriter struct {
	gin.ResponseWriter
	body   *bytes.Buffer
	status int
}

func (w *responseWriter) Write(data []byte) (int, error) {
	w.body.Write(data)
	return w.ResponseWriter.Write(data)
}

func (w *responseWriter) WriteHeader(statusCode int) {
	w.status = statusCode
	w.ResponseWriter.WriteHeader(statusCode)
}

// generateCacheKey 生成缓存键
func generateCacheKey(c *gin.Context) string {
	// 使用请求路径和查询参数生成缓存键
	path := c.Request.URL.Path
	query := c.Request.URL.RawQuery

	// 排除一些不需要缓存的路径
	excludePaths := []string{"/api/", "/admin/"}
	for _, excludePath := range excludePaths {
		if strings.Contains(path, excludePath) {
			return ""
		}
	}

	// 预览请求永不读写缓存：预览页是绕过可见性过滤的私有视图，若按含
	// preview_token 的完整 URL 建键，一则草稿内容会滞留共享缓存（Redis 里
	// 可被其他键空间操作读到），二则令牌过期后同一 URL 仍会命中旧缓存页，
	// 语义完全错乱。返回空键让中间件直接透传。
	if strings.Contains(query, "preview_token") {
		return ""
	}

	key := fmt.Sprintf("cache:%s", path)
	if query != "" {
		key = fmt.Sprintf("%s?%s", key, query)
	}

	// 使用MD5哈希来缩短键名
	hash := md5.Sum([]byte(key))
	return fmt.Sprintf("page:%x", hash)
}

// ClearCacheByPattern 清除匹配模式的缓存
func ClearCacheByPattern(pattern string) error {
	return cache.DeletePattern(pattern)
}

// ClearPageCache 清空全部页面缓存（page:* 前缀）。首页/归档/标签/分类/RSS/sitemap
// 都依赖文章数据，按路径精确失效不现实，文章任何写操作后整类失效；TTL 最长 1 小时，
// 代价很小。Redis 未启用时 DeletePattern 是空操作。
func ClearPageCache() {
	if err := ClearCacheByPattern("page:*"); err != nil {
		slog.Warnf("清空页面缓存失败: %s", err.Error())
	}
}
