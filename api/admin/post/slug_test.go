package post

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"gitee.com/jieepre/keepblog/global"
	"gitee.com/jieepre/keepblog/internal/model"
	postService "gitee.com/jieepre/keepblog/internal/service/post"
)

// savePayload 保存/更新接口的成功响应体
type savePayload struct {
	Code    int `json:"code"`
	Payload struct {
		PostId   uint64 `json:"postId"`
		PostSlug string `json:"postSlug"`
	} `json:"payload"`
}

// TestSavePost_SlugValidation 别名格式/保留字/唯一性（含软删除文章）校验，
// 失败返回 400 与对应中文提示。
func TestSavePost_SlugValidation(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	setupHandlerRoutes(r, handler)

	cases := []struct {
		name string
		slug string
		want string
	}{
		{"大写与下划线", "Bad_Slug", "别名只能包含小写字母、数字和连字符，且不能用连字符开头或结尾"},
		{"连字符开头", "-lead", "别名只能包含小写字母、数字和连字符，且不能用连字符开头或结尾"},
		{"连字符结尾", "trail-", "别名只能包含小写字母、数字和连字符，且不能用连字符开头或结尾"},
		{"保留字", "list", "该别名为保留字，请换一个"},
		{"占用他人别名", "go-quickstart", "该别名已被占用"},
		// 已软删除文章的旧别名不释放，防止复用后被搜索引擎当作同一页面
		{"占用已删除文章别名", "deleted-post", "该别名已被占用"},
	}
	for _, tc := range cases {
		w := doJSON(r, http.MethodPost, "/save", map[string]any{
			"title": "别名校验-" + tc.name, "postContent": "正文", "categoryId": 1,
			"postSlug": tc.slug,
		})
		assertSaveFailed(t, w, tc.name, tc.want)
	}
}

// TestSavePost_CustomSlugKept 显式自定义别名原样落库并回传；未传别名保持
// hashids 自动生成的历史行为。
func TestSavePost_CustomSlugKept(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	setupHandlerRoutes(r, handler)

	w := doJSON(r, http.MethodPost, "/save", map[string]any{
		"title": "自定义别名文章", "postContent": "正文", "categoryId": 1,
		"postSlug": "my-custom-slug",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("自定义别名保存: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var resp savePayload
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if resp.Payload.PostSlug != "my-custom-slug" {
		t.Errorf("响应 postSlug = %q, want my-custom-slug", resp.Payload.PostSlug)
	}
	var saved model.Post
	if err := global.GORM.Where("post_id = ?", resp.Payload.PostId).First(&saved).Error; err != nil {
		t.Fatalf("查询保存结果失败: %v", err)
	}
	if saved.PostSlug != "my-custom-slug" {
		t.Errorf("落库 PostSlug = %q, want my-custom-slug（不得被 hashids 覆盖）", saved.PostSlug)
	}
	t.Cleanup(func() {
		global.GORM.Where("post_id = ?", resp.Payload.PostId).Delete(&model.Post{})
	})

	// 不带 postSlug：hashids 自动生成（历史行为不变）
	w = doJSON(r, http.MethodPost, "/save", map[string]any{
		"title": "自动别名文章", "postContent": "正文", "categoryId": 1,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("自动别名保存: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var resp2 savePayload
	if err := json.Unmarshal(w.Body.Bytes(), &resp2); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if resp2.Payload.PostSlug == "" {
		t.Error("响应 postSlug 不应为空（hashids 自动生成）")
	}
	var saved2 model.Post
	if err := global.GORM.Where("post_id = ?", resp2.Payload.PostId).First(&saved2).Error; err != nil {
		t.Fatalf("查询保存结果失败: %v", err)
	}
	if saved2.PostSlug != resp2.Payload.PostSlug {
		t.Errorf("落库 PostSlug = %q, want 与响应一致 %q", saved2.PostSlug, resp2.Payload.PostSlug)
	}
	t.Cleanup(func() {
		global.GORM.Where("post_id = ?", resp2.Payload.PostId).Delete(&model.Post{})
	})
}

// TestUpdatePost_SlugChangeAndSelfAllowed 改名生效且旧自定义别名不再解析；
// 唯一性校验排除自身（原样重存不误判）；旧 hashids 形态别名仍能解码命中
// （可逆编码的预期例外）。
func TestUpdatePost_SlugChangeAndSelfAllowed(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	setupHandlerRoutes(r, handler)

	resolve := func(ref string) (int, bool) {
		return postService.NewPostService(global.GORM).ResolvePostRef(ref)
	}

	// 准备一篇带自定义别名的文章
	w := doJSON(r, http.MethodPost, "/save", map[string]any{
		"title": "改名测试文章", "postContent": "正文", "categoryId": 1,
		"postSlug": "old-custom-slug",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("准备文章: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var resp savePayload
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	postId := resp.Payload.PostId
	t.Cleanup(func() {
		global.GORM.Where("post_id = ?", postId).Delete(&model.Post{})
	})

	// 改成新别名
	w = doJSON(r, http.MethodPut, "/update", map[string]any{
		"postId": postId, "title": "改名测试文章", "postContent": "正文", "categoryId": 1,
		"postSlug": "new-custom-slug",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("改名更新: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var after model.Post
	if err := global.GORM.Where("post_id = ?", postId).First(&after).Error; err != nil {
		t.Fatalf("查询更新结果失败: %v", err)
	}
	if after.PostSlug != "new-custom-slug" {
		t.Errorf("改名后 PostSlug = %q, want new-custom-slug", after.PostSlug)
	}
	if id, ok := resolve("new-custom-slug"); !ok || id != int(postId) {
		t.Errorf("新别名解析 = (%d, %v), want (%d, true)", id, ok, postId)
	}
	if _, ok := resolve("old-custom-slug"); ok {
		t.Error("旧自定义别名不应再解析到任何文章")
	}

	// 原样重存同一别名：唯一性校验必须排除自身
	w = doJSON(r, http.MethodPut, "/update", map[string]any{
		"postId": postId, "title": "改名测试文章", "postContent": "正文", "categoryId": 1,
		"postSlug": "new-custom-slug",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("原样重存: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}

	// 旧别名曾是 hashids 形态的例外：自动生成文章改自定义名后，
	// 旧 hashids 仍可解码命中同一篇（可逆编码，可接受的预期行为）
	w = doJSON(r, http.MethodPost, "/save", map[string]any{
		"title": "hashids 例外文章", "postContent": "正文", "categoryId": 1,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("准备 hashids 文章: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var resp2 savePayload
	if err := json.Unmarshal(w.Body.Bytes(), &resp2); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	t.Cleanup(func() {
		global.GORM.Where("post_id = ?", resp2.Payload.PostId).Delete(&model.Post{})
	})
	oldHid := resp2.Payload.PostSlug
	w = doJSON(r, http.MethodPut, "/update", map[string]any{
		"postId": resp2.Payload.PostId, "title": "hashids 例外文章", "postContent": "正文", "categoryId": 1,
		"postSlug": "hashids-exception",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("hashids 改名: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	if id, ok := resolve(oldHid); !ok || id != int(resp2.Payload.PostId) {
		t.Errorf("旧 hashids 解析 = (%d, %v), want (%d, true)（可逆编码例外）",
			id, ok, resp2.Payload.PostId)
	}
	if _, ok := resolve("hashids-exception"); !ok {
		t.Error("新别名应可解析")
	}
}

// TestUpdatePost_UnchangedAutoSlugAccepted 编辑器原样回传当前别名属于"没有改动"：
// 系统自动生成的别名是含大写字母的 hashids，不满足自定义别名的格式规则，不豁免的话
// 所有自动别名的存量文章点一次"更新"都会被拒绝。
func TestUpdatePost_UnchangedAutoSlugAccepted(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	setupHandlerRoutes(r, handler)

	// 不带别名新建：服务端按 hashids 生成（大小写混合）
	w := doJSON(r, http.MethodPost, "/save", map[string]any{
		"title": "自动别名文章", "postContent": "原文", "categoryId": 1,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("新建: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var created savePayload
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("解析新建响应失败: %v", err)
	}
	auto := created.Payload.PostSlug
	if !strings.ContainsAny(auto, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
		t.Fatalf("自动别名应是大写小写混合的 hashids 才能覆盖本场景, got %q", auto)
	}

	// 原样回传当前别名：必须成功
	w = doJSON(r, http.MethodPut, "/update", map[string]any{
		"postId": created.Payload.PostId, "title": "自动别名文章", "postContent": "原文（改）",
		"categoryId": 1, "postSlug": auto,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("原样回传当前别名被拒: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}

	// 带空格等非法字符的"新"别名照样拒绝
	w = doJSON(r, http.MethodPut, "/update", map[string]any{
		"postId": created.Payload.PostId, "title": "自动别名文章", "postContent": "原文",
		"categoryId": 1, "postSlug": "Bad Slug",
	})
	assertSaveFailed(t, w, "非法新别名", "别名只能包含小写字母、数字和连字符，且不能用连字符开头或结尾")
}
