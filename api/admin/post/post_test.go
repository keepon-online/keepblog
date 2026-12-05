package post

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gitee.com/jieepre/keepblog/global"
	"gitee.com/jieepre/keepblog/internal/middleware"
	"gitee.com/jieepre/keepblog/internal/model"
	"gitee.com/jieepre/keepblog/internal/pkg/core"
	"gitee.com/jieepre/keepblog/internal/service"
	"gitee.com/jieepre/keepblog/internal/testutil"
	"github.com/gin-gonic/gin"
)

func setupTestRouter(t *testing.T) (*gin.Engine, *Handler, func()) {
	gin.SetMode(gin.TestMode)
	db := testutil.NewTestDB(t)
	oldGorm := global.GORM
	global.GORM = db

	ctx := &core.Context{
		Service: service.InitAppService(db),
	}
	handler := &Handler{Context: ctx}

	r := gin.New()
	// 与线上路由一致：result.Error 记录的错误由 ErrorHandler 渲染成 HTTP 400，
	// 断言才能落在真实状态码与 message 上
	r.Use(middleware.ErrorHandler())
	return r, handler, func() {
		global.GORM = oldGorm
	}
}

// setupHandlerRoutes 注册带登录态的保存/更新路由（后台接口需要 username）
func setupHandlerRoutes(r *gin.Engine, handler *Handler) {
	r.POST("/save", func(c *gin.Context) {
		c.Set("username", "admin_user")
		handler.SavePost(c)
	})
	r.PUT("/update", func(c *gin.Context) {
		c.Set("username", "admin_user")
		handler.UpdatePost(c)
	})
}

// doJSON 发送 JSON 请求并返回响应记录器
func doJSON(r *gin.Engine, method, path string, body map[string]any) *httptest.ResponseRecorder {
	data, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// decodeError 解析 ErrorHandler 渲染的错误响应
func decodeError(t *testing.T, w *httptest.ResponseRecorder) middleware.ErrorResponse {
	t.Helper()
	var resp middleware.ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("解析错误响应失败: %v, body = %s", err, w.Body.String())
	}
	return resp
}

// assertSaveFailed 断言响应为 400 且 message 与预期一致
func assertSaveFailed(t *testing.T, w *httptest.ResponseRecorder, name, wantMsg string) {
	t.Helper()
	if w.Code != http.StatusBadRequest {
		t.Errorf("%s: HTTP Status = %d, want 400, body = %s", name, w.Code, w.Body.String())
		return
	}
	if got := decodeError(t, w).Message; got != wantMsg {
		t.Errorf("%s: message = %q, want %q", name, got, wantMsg)
	}
}

func TestSavePost_PreservesAuthorAndCover(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	setupHandlerRoutes(r, handler)

	// Case 1: Custom author and custom cover image provided
	body := map[string]any{
		"title":       "测试文章1",
		"author":      "custom_author",
		"coverImage":  "https://example.com/cover1.jpg",
		"postContent": "正文内容1",
		"categoryId":  1,
		"tags":        []string{"Go", "Vue"},
	}
	w := doJSON(r, http.MethodPost, "/save", body)
	if w.Code != http.StatusOK {
		t.Fatalf("HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}

	var saved model.Post
	if err := global.GORM.Where("title = ?", "测试文章1").First(&saved).Error; err != nil {
		t.Fatalf("查询数据库失败: %v", err)
	}

	if saved.Author != "custom_author" {
		t.Errorf("Author = %s, want custom_author", saved.Author)
	}
	if saved.CoverImage != "https://example.com/cover1.jpg" {
		t.Errorf("CoverImage = %s, want https://example.com/cover1.jpg", saved.CoverImage)
	}

	// Case 2: Empty author and empty cover image (for starry night mode)
	body2 := map[string]any{
		"title":       "测试文章2",
		"author":      "",
		"coverImage":  "",
		"postContent": "正文内容2",
		"categoryId":  1,
		"tags":        []string{"Gin"},
	}
	w2 := doJSON(r, http.MethodPost, "/save", body2)
	if w2.Code != http.StatusOK {
		t.Fatalf("HTTP Status = %d, body = %s", w2.Code, w2.Body.String())
	}

	var saved2 model.Post
	if err := global.GORM.Where("title = ?", "测试文章2").First(&saved2).Error; err != nil {
		t.Fatalf("查询数据库失败: %v", err)
	}

	// Should fallback to username from gin context ("admin_user")
	if saved2.Author != "admin_user" {
		t.Errorf("Author = %s, want admin_user", saved2.Author)
	}
	// CoverImage should remain empty ("") for starry night fallback!
	if saved2.CoverImage != "" {
		t.Errorf("CoverImage = %s, want empty string for starry night mode", saved2.CoverImage)
	}
}

// TestSavePost_MissingTitleOrCategory 校验失败返回 400 与对应中文提示
func TestSavePost_MissingTitleOrCategory(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	setupHandlerRoutes(r, handler)

	cases := []struct {
		name string
		body map[string]any
		want string
	}{
		{"缺标题", map[string]any{"postContent": "正文", "categoryId": 1}, "标题不能为空且不超过 200 字"},
		{"空白标题", map[string]any{"title": "   ", "postContent": "正文", "categoryId": 1}, "标题不能为空且不超过 200 字"},
		{"缺分类", map[string]any{"title": "有标题", "postContent": "正文"}, "请选择有效的文章分类"},
		{"新建携带文章ID", map[string]any{"postId": 1, "title": "有标题", "postContent": "正文", "categoryId": 1}, "新建文章不应携带文章 ID"},
	}
	for _, tc := range cases {
		w := doJSON(r, http.MethodPost, "/save", tc.body)
		assertSaveFailed(t, w, tc.name, tc.want)
	}
}

// TestSavePost_CoverURLValidation 封面必须留空或为 http(s) 链接，
// 拒绝编辑器曾整段塞进来的 data: base64 内联图
func TestSavePost_CoverURLValidation(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	setupHandlerRoutes(r, handler)

	w := doJSON(r, http.MethodPost, "/save", map[string]any{
		"title":       "data URI 封面",
		"postContent": "正文",
		"categoryId":  1,
		"coverImage":  "data:image/png;base64,AAAA",
	})
	assertSaveFailed(t, w, "data URI 封面", "封面地址必须是 http(s) 链接")

	w = doJSON(r, http.MethodPost, "/save", map[string]any{
		"title":       "https 封面",
		"postContent": "正文",
		"categoryId":  1,
		"coverImage":  "https://example.com/a.jpg",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("https 封面: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var saved model.Post
	if err := global.GORM.Where("title = ?", "https 封面").First(&saved).Error; err != nil {
		t.Fatalf("查询数据库失败: %v", err)
	}
	if saved.CoverImage != "https://example.com/a.jpg" {
		t.Errorf("CoverImage = %q, want https://example.com/a.jpg", saved.CoverImage)
	}
}

// TestSavePost_TagRulesAndDedup 标签数量/长度超限返回 400；
// 重复与空白标签被规整去重，落库的关联只有一条
func TestSavePost_TagRulesAndDedup(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	setupHandlerRoutes(r, handler)

	tooManyTags := make([]string, 21)
	for i := range tooManyTags {
		tooManyTags[i] = "标签" + strings.Repeat("x", i%10)
	}
	w := doJSON(r, http.MethodPost, "/save", map[string]any{
		"title": "标签超量", "postContent": "正文", "categoryId": 1, "tags": tooManyTags,
	})
	assertSaveFailed(t, w, "超过 20 个标签", "标签最多 20 个，单个不超过 30 字")

	w = doJSON(r, http.MethodPost, "/save", map[string]any{
		"title": "单个标签过长", "postContent": "正文", "categoryId": 1,
		"tags": []string{strings.Repeat("长", 31)},
	})
	assertSaveFailed(t, w, "单个标签超长", "标签最多 20 个，单个不超过 30 字")

	// 重复 + 空白标签：trim、去空、按精确匹配去重后只剩 "go"
	w = doJSON(r, http.MethodPost, "/save", map[string]any{
		"title": "标签去重文章", "postContent": "正文", "categoryId": 1,
		"tags": []string{"go", " go ", "", "go"},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("去重保存: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var saved model.Post
	if err := global.GORM.Where("title = ?", "标签去重文章").First(&saved).Error; err != nil {
		t.Fatalf("查询数据库失败: %v", err)
	}
	var linkCount int64
	if err := global.GORM.Table(model.TPostTagTable).
		Where("post_id", saved.PostId).Count(&linkCount).Error; err != nil {
		t.Fatalf("统计 post_tag 失败: %v", err)
	}
	if linkCount != 1 {
		t.Errorf("post_tag 关联数 = %d, want 1（重复与空白标签应被去重）", linkCount)
	}
}

// TestUpdatePost_PreservesUntouchedColumns 更新请求省略 summary/coverImage 时
// 不得清空它们；read_count/top/is_deleted/create_time/post_slug 均不受编辑影响
func TestUpdatePost_PreservesUntouchedColumns(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	setupHandlerRoutes(r, handler)

	// 种子文章 1 已发布且置顶；把阅读量抬到非零，便于发现被零值覆盖
	if err := global.GORM.Model(&model.Post{}).
		Where("post_id", 1).UpdateColumn("read_count", 42).Error; err != nil {
		t.Fatalf("准备阅读量失败: %v", err)
	}
	var before model.Post
	if err := global.GORM.Where("post_id = ?", 1).First(&before).Error; err != nil {
		t.Fatalf("读取种子文章失败: %v", err)
	}

	w := doJSON(r, http.MethodPut, "/update", map[string]any{
		"postId":      1,
		"title":       "Go 快速入门（改）",
		"postContent": "更新后的正文",
		"categoryId":  1,
		// 故意不带 summary/coverImage/published/postSlug
	})
	if w.Code != http.StatusOK {
		t.Fatalf("HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}

	var after model.Post
	if err := global.GORM.Where("post_id = ?", 1).First(&after).Error; err != nil {
		t.Fatalf("查询更新结果失败: %v", err)
	}
	if after.Title != "Go 快速入门（改）" {
		t.Errorf("Title = %q, want 更新生效", after.Title)
	}
	if after.Summary != before.Summary {
		t.Errorf("Summary = %q, want 保持 %q（省略不得清空）", after.Summary, before.Summary)
	}
	if after.CoverImage != before.CoverImage {
		t.Errorf("CoverImage = %q, want 保持 %q（省略不得清空）", after.CoverImage, before.CoverImage)
	}
	if after.ReadCount != 42 {
		t.Errorf("ReadCount = %d, want 42（编辑不得重置阅读量）", after.ReadCount)
	}
	if after.Top != before.Top {
		t.Errorf("Top = %d, want %d（置顶不受编辑影响）", after.Top, before.Top)
	}
	if after.IsDeleted != before.IsDeleted {
		t.Errorf("IsDeleted = %d, want %d（编辑不得改动软删除标记）", after.IsDeleted, before.IsDeleted)
	}
	if after.CreateTime != before.CreateTime {
		t.Errorf("CreateTime = %d, want %d（编辑不得改动创建时间）", after.CreateTime, before.CreateTime)
	}
	if after.PostSlug != before.PostSlug {
		t.Errorf("PostSlug = %q, want 保持 %q", after.PostSlug, before.PostSlug)
	}
}

// TestUpdatePost_PublishFlagHandling 未携带 published 保持原发布状态；
// 显式传 0 才真正把已发布文章下线
func TestUpdatePost_PublishFlagHandling(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	setupHandlerRoutes(r, handler)

	// 种子文章 3 已发布：编辑不带 published，状态应保持
	w := doJSON(r, http.MethodPut, "/update", map[string]any{
		"postId": 3, "title": "Go 并发模式（改）", "postContent": "新正文", "categoryId": 1,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var after model.Post
	if err := global.GORM.Where("post_id = ?", 3).First(&after).Error; err != nil {
		t.Fatalf("查询更新结果失败: %v", err)
	}
	if after.IsPublished != 1 {
		t.Errorf("不带 published 更新后 IsPublished = %d, want 1（应保持已发布）", after.IsPublished)
	}

	// 显式 published: 0 → 下线
	w = doJSON(r, http.MethodPut, "/update", map[string]any{
		"postId": 3, "title": "Go 并发模式（改）", "postContent": "新正文", "categoryId": 1,
		"published": 0,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	if err := global.GORM.Where("post_id = ?", 3).First(&after).Error; err != nil {
		t.Fatalf("查询更新结果失败: %v", err)
	}
	if after.IsPublished != 0 {
		t.Errorf("显式 published=0 更新后 IsPublished = %d, want 0", after.IsPublished)
	}
}

// TestUpdatePost_SoftDeletedRejected 已软删除的文章不可被更新复活
func TestUpdatePost_SoftDeletedRejected(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	setupHandlerRoutes(r, handler)

	// 种子文章 91 为已删除状态
	w := doJSON(r, http.MethodPut, "/update", map[string]any{
		"postId": 91, "title": "复活尝试", "postContent": "内容", "categoryId": 1,
	})
	assertSaveFailed(t, w, "更新已删除文章", "文章不存在")

	var after model.Post
	if err := global.GORM.Where("post_id = ?", 91).First(&after).Error; err != nil {
		t.Fatalf("查询文章失败: %v", err)
	}
	if after.IsDeleted != 1 || after.Title != "已删除文章" {
		t.Errorf("已删除文章被改动: IsDeleted = %d, Title = %q, want 1/已删除文章", after.IsDeleted, after.Title)
	}
}

// TestUpdatePost_TagFailureRollsBack 标签关联写入失败时，同事务里的文章更新
// 必须一并回滚。通过把 post_tag.tag_id 改名制造必然失败的写入，
// 测试结束时改回，不影响其他用例。
func TestUpdatePost_TagFailureRollsBack(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	db := testutil.NewTestDB(t)
	setupHandlerRoutes(r, handler)

	if err := db.Migrator().RenameColumn(&model.PostTag{}, "tag_id", "tag_id_broken"); err != nil {
		t.Fatalf("破坏 post_tag 表失败: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Migrator().RenameColumn(&model.PostTag{}, "tag_id_broken", "tag_id"); err != nil {
			t.Fatalf("恢复 post_tag 表失败: %v", err)
		}
	})

	var before model.Post
	if err := db.Where("post_id = ?", 2).First(&before).Error; err != nil {
		t.Fatalf("读取种子文章失败: %v", err)
	}

	w := doJSON(r, http.MethodPut, "/update", map[string]any{
		"postId": 2, "title": "回滚测试标题", "postContent": "新正文", "categoryId": 2,
		"tags": []string{"mysql"},
	})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	if msg := decodeError(t, w).Message; !strings.Contains(msg, "标签") {
		t.Errorf("message = %q, want 包含标签关联失败信息", msg)
	}

	var after model.Post
	if err := db.Where("post_id = ?", 2).First(&after).Error; err != nil {
		t.Fatalf("查询文章失败: %v", err)
	}
	if after.Title != before.Title {
		t.Errorf("Title = %q, want 保持 %q（事务应整体回滚）", after.Title, before.Title)
	}
	var linkCount int64
	if err := db.Table(model.TPostTagTable).Where("post_id", 2).Count(&linkCount).Error; err != nil {
		t.Fatalf("统计 post_tag 失败: %v", err)
	}
	if linkCount != 1 {
		t.Errorf("post_tag 关联数 = %d, want 1（旧关联应随回滚恢复）", linkCount)
	}
}

// TestUpdatePost_ExplicitEmptyClears 显式传空串才是清空：编辑器里删掉封面、清空
// 摘要与系列后保存，库里的值必须跟着清掉（留空封面 = 前台星空流星效果）。
// 不带 tags 保留原有标签关联，带空数组才是清空标签。
func TestUpdatePost_ExplicitEmptyClears(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	setupHandlerRoutes(r, handler)

	w := doJSON(r, http.MethodPost, "/save", map[string]any{
		"title": "清空字段测试", "postContent": "正文", "categoryId": 1,
		"coverImage": "https://example.com/c.jpg", "summary": "旧摘要", "series": "旧系列",
		"tags": []string{"go"},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("准备文章: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var created struct {
		Payload struct {
			PostId uint64 `json:"postId"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.Payload.PostId == 0 {
		t.Fatalf("解析新建结果失败: %v, body = %s", err, w.Body.String())
	}
	postId := created.Payload.PostId

	w = doJSON(r, http.MethodPut, "/update", map[string]any{
		"postId": postId, "title": "清空字段测试", "postContent": "正文", "categoryId": 1,
		"coverImage": "", "summary": "", "series": "",
		// 不带 tags：保留原有标签
	})
	if w.Code != http.StatusOK {
		t.Fatalf("清空更新: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var after model.Post
	if err := global.GORM.Where("post_id = ?", postId).First(&after).Error; err != nil {
		t.Fatalf("查询更新结果失败: %v", err)
	}
	if after.CoverImage != "" || after.Summary != "" || after.Series != "" {
		t.Errorf("显式清空未生效: CoverImage = %q, Summary = %q, Series = %q, want 均为空",
			after.CoverImage, after.Summary, after.Series)
	}
	var linkCount int64
	if err := global.GORM.Table(model.TPostTagTable).Where("post_id", postId).Count(&linkCount).Error; err != nil {
		t.Fatalf("统计 post_tag 失败: %v", err)
	}
	if linkCount != 1 {
		t.Errorf("不带 tags 更新后 post_tag 关联数 = %d, want 1（保留原有标签）", linkCount)
	}

	w = doJSON(r, http.MethodPut, "/update", map[string]any{
		"postId": postId, "title": "清空字段测试", "postContent": "正文", "categoryId": 1,
		"tags": []string{},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("清空标签: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	if err := global.GORM.Table(model.TPostTagTable).Where("post_id", postId).Count(&linkCount).Error; err != nil {
		t.Fatalf("统计 post_tag 失败: %v", err)
	}
	if linkCount != 0 {
		t.Errorf("传空标签数组后 post_tag 关联数 = %d, want 0（清空标签）", linkCount)
	}
}

func TestGetRandomCover(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()

	r.GET("/random-cover", handler.GetRandomCover)

	req := httptest.NewRequest(http.MethodGet, "/random-cover", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}

	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Payload string `json:"payload"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("反序列化响应失败: %v", err)
	}
	if resp.Code != 200 {
		t.Fatalf("resp.Code = %d, want 200", resp.Code)
	}
	if resp.Payload == "" {
		t.Error("resp.Payload 不应为空，应有随机图片 URL 或兜底壁纸")
	}
}
