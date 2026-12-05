package post

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"gitee.com/jieepre/keepblog/global"
	"gitee.com/jieepre/keepblog/internal/middleware"
	"gitee.com/jieepre/keepblog/internal/model"
	"github.com/gin-gonic/gin"
)

// setupRevisionRoutes 注册版本历史与恢复路由（写操作带登录态）。
func setupRevisionRoutes(r *gin.Engine, handler *Handler) {
	setupHandlerRoutes(r, handler)
	r.GET("/revisions/:postId", handler.ListRevisions)
	r.GET("/revisions/:postId/:revisionId", handler.GetPostRevision)
	r.POST("/revisions/:postId/:revisionId/restore", func(c *gin.Context) {
		c.Set("username", "admin_user")
		handler.RestorePostRevision(c)
	})
	r.DELETE("/revisions/:postId/:revisionId", handler.DeletePostRevision)
	r.PUT("/draft/:postId", func(c *gin.Context) {
		c.Set("username", "admin_user")
		handler.UpsertDraft(c)
	})
	r.GET("/draft/:postId", handler.GetPostDraft)
}

// createPostForRevisions 走 /save 建一篇测试文章，返回文章 ID。
func createPostForRevisions(t *testing.T, r *gin.Engine, title, content string) uint64 {
	t.Helper()
	w := doJSON(r, http.MethodPost, "/save", map[string]any{
		"title": title, "postContent": content, "categoryId": 1,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("准备文章失败: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var resp struct {
		Payload struct {
			PostId  uint64 `json:"postId"`
			Version uint64 `json:"version"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("解析新建响应失败: %v, body = %s", err, w.Body.String())
	}
	return resp.Payload.PostId
}

// revisionListResponse 版本列表响应（列表条目不含 payload）。
type revisionListResponse struct {
	Payload struct {
		Total int `json:"total"`
		List  []struct {
			RevisionId uint64 `json:"revisionId"`
			Title      string `json:"title"`
			WordCount  uint32 `json:"wordCount"`
			Kind       string `json:"kind"`
			Version    uint64 `json:"version"`
			CreateTime uint64 `json:"createTime"`
			CreateBy   string `json:"createBy"`
		} `json:"list"`
	} `json:"payload"`
}

// TestRevisions_SaveAndDedup 新建 + 两次编辑（其中一次内容完全相同）：
// 恰好 2 条 save 版本，最新在前，version 记录保存后的文章版本；
// 内容未变的重复保存不堆积版本。
func TestRevisions_SaveAndDedup(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	setupRevisionRoutes(r, handler)

	postId := createPostForRevisions(t, r, "版本历史文章", "第一版正文")
	updateBody := func(content string) map[string]any {
		return map[string]any{
			"postId": postId, "title": "版本历史文章", "postContent": content, "categoryId": 1,
		}
	}
	w := doJSON(r, http.MethodPut, "/update", updateBody("第二版正文"))
	if w.Code != http.StatusOK {
		t.Fatalf("第一次更新: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	// 内容完全相同的重复保存：版本继续推进，但不新增版本记录
	w = doJSON(r, http.MethodPut, "/update", updateBody("第二版正文"))
	if w.Code != http.StatusOK {
		t.Fatalf("重复保存: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/revisions/%d", postId), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("版本列表: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var list revisionListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("解析版本列表失败: %v, body = %s", err, w.Body.String())
	}
	if list.Payload.Total != 2 {
		t.Fatalf("版本总数 = %d, want 2（重复保存不堆积）", list.Payload.Total)
	}
	if len(list.Payload.List) != 2 {
		t.Fatalf("列表条数 = %d, want 2", len(list.Payload.List))
	}
	if list.Payload.List[0].Kind != "save" || list.Payload.List[0].Version != 1 {
		t.Errorf("最新版本 kind/version = %s/%d, want save/1", list.Payload.List[0].Kind, list.Payload.List[0].Version)
	}
	if list.Payload.List[1].Version != 0 {
		t.Errorf("最早版本 version = %d, want 0（新建快照从 0 起算）", list.Payload.List[1].Version)
	}
	if list.Payload.List[0].RevisionId <= list.Payload.List[1].RevisionId {
		t.Error("列表应按 revision_id 倒序（最新在前）")
	}

	// 详情：最新版本的正文快照应为第二版
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet,
		fmt.Sprintf("/revisions/%d/%d", postId, list.Payload.List[0].RevisionId), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("版本详情: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var detail struct {
		Payload struct {
			Payload struct {
				PostContent string `json:"postContent"`
			} `json:"payload"`
			Kind string `json:"kind"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &detail); err != nil {
		t.Fatalf("解析版本详情失败: %v, body = %s", err, w.Body.String())
	}
	if detail.Payload.Payload.PostContent != "第二版正文" {
		t.Errorf("快照正文 = %q, want 第二版正文", detail.Payload.Payload.PostContent)
	}
	if detail.Payload.Kind != "save" {
		t.Errorf("详情 kind = %q, want save", detail.Payload.Kind)
	}

	// 用别的文章 ID 访问该版本：400（版本与文章必须一一对应）
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet,
		fmt.Sprintf("/revisions/1/%d", list.Payload.List[0].RevisionId), nil))
	assertSaveFailed(t, w, "跨文章读版本", "版本不存在")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete,
		fmt.Sprintf("/revisions/1/%d", list.Payload.List[0].RevisionId), nil))
	assertSaveFailed(t, w, "跨文章删版本", "版本不存在")
}

// TestRevisions_Pruning 版本历史最多保留 50 条：52 次留痕后只留最新 50 条。
func TestRevisions_Pruning(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	setupRevisionRoutes(r, handler)

	postId := createPostForRevisions(t, r, "版本修剪文章", "第 0 版正文")
	for i := 1; i <= 51; i++ {
		w := doJSON(r, http.MethodPut, "/update", map[string]any{
			"postId": postId, "title": "版本修剪文章", "categoryId": 1,
			"postContent": fmt.Sprintf("第 %d 版正文", i),
		})
		if w.Code != http.StatusOK {
			t.Fatalf("第 %d 次更新失败: HTTP Status = %d, body = %s", i, w.Code, w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/revisions/%d?pageNum=1&pageSize=100", postId), nil))
	var list revisionListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("解析版本列表失败: %v, body = %s", err, w.Body.String())
	}
	if list.Payload.Total != 50 {
		t.Errorf("修剪后版本总数 = %d, want 50", list.Payload.Total)
	}
	if len(list.Payload.List) != 50 {
		t.Errorf("列表条数 = %d, want 50", len(list.Payload.List))
	}
	if got := list.Payload.List[0].Version; got != 51 {
		t.Errorf("最新版本号 = %d, want 51", got)
	}
	// 最老的两条（新建 v0 与第一次更新 v1）应被剪掉
	if got := list.Payload.List[len(list.Payload.List)-1].Version; got != 2 {
		t.Errorf("最老保留版本号 = %d, want 2", got)
	}
}

// TestRevisions_Restore 恢复历史版本：内容与标签写回、别名按更新同款规则
// 处理、发布履历（is_published/pub_time/top/read_count/create_time/author）
// 不动、新增 restore 版本、版本推进、工作草稿被清理。
func TestRevisions_Restore(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	setupRevisionRoutes(r, handler)

	// 建一篇已发布文章（自定义别名），随后改标题与正文
	w := doJSON(r, http.MethodPost, "/save", map[string]any{
		"title": "恢复原文", "postContent": "恢复原文的正文", "categoryId": 1,
		"postSlug": "restore-origin-slug", "published": 1, "tags": []string{"go"},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("准备文章失败: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var created struct {
		Payload struct {
			PostId uint64 `json:"postId"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("解析新建响应失败: %v, body = %s", err, w.Body.String())
	}
	postId := created.Payload.PostId
	w = doJSON(r, http.MethodPut, "/update", map[string]any{
		"postId": postId, "title": "恢复改后", "postContent": "改后的正文", "categoryId": 1,
		"postSlug": "restore-edited-slug",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("修改文章失败: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}

	// 布置发布履历：阅读量、置顶（恢复不得触碰）
	if err := global.GORM.Model(&model.Post{}).Where("post_id", postId).
		UpdateColumns(map[string]any{"read_count": 42, "top": 1}).Error; err != nil {
		t.Fatalf("布置阅读量/置顶失败: %v", err)
	}
	var before model.Post
	if err := global.GORM.Where("post_id = ?", postId).First(&before).Error; err != nil {
		t.Fatalf("读取文章失败: %v", err)
	}

	// 找到第一版（新建）快照并挂一份工作草稿
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/revisions/%d", postId), nil))
	var list revisionListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("解析版本列表失败: %v, body = %s", err, w.Body.String())
	}
	firstRevision := list.Payload.List[len(list.Payload.List)-1]
	w = doJSON(r, http.MethodPut, fmt.Sprintf("/draft/%d", postId), map[string]any{
		"payload": map[string]any{"title": "未保存的草稿标题", "postContent": "未保存的草稿正文"},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("布置工作草稿失败: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}

	// 恢复第一版：快照别名为当前已被自己占用的自定义别名 → 唯一性排除自身后可用
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost,
		fmt.Sprintf("/revisions/%d/%d/restore", postId, firstRevision.RevisionId), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("恢复: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var restoreResp struct {
		Payload struct {
			Version    uint64 `json:"version"`
			RevisionId uint64 `json:"revisionId"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &restoreResp); err != nil {
		t.Fatalf("解析恢复响应失败: %v, body = %s", err, w.Body.String())
	}
	if restoreResp.Payload.RevisionId != firstRevision.RevisionId {
		t.Errorf("revisionId = %d, want %d", restoreResp.Payload.RevisionId, firstRevision.RevisionId)
	}
	if restoreResp.Payload.Version != before.Version+1 {
		t.Errorf("恢复后 version = %d, want %d（恢复总是推进版本）", restoreResp.Payload.Version, before.Version+1)
	}

	var after model.Post
	if err := global.GORM.Where("post_id = ?", postId).First(&after).Error; err != nil {
		t.Fatalf("读取恢复结果失败: %v", err)
	}
	if after.Title != "恢复原文" || after.PostContent != "恢复原文的正文" {
		t.Errorf("内容未恢复: Title = %q, Content = %q", after.Title, after.PostContent)
	}
	if after.PostSlug != "restore-origin-slug" {
		t.Errorf("PostSlug = %q, want 恢复为快照别名 restore-origin-slug", after.PostSlug)
	}
	// 发布履历不动
	if after.IsPublished != before.IsPublished || after.PubTime != before.PubTime ||
		after.Top != before.Top || after.ReadCount != 42 ||
		after.CreateTime != before.CreateTime || after.Author != before.Author {
		t.Errorf("恢复改动了发布履历: published=%d/%d pubTime=%d/%d top=%d/%d readCount=%d createTime=%d/%d author=%q/%q",
			after.IsPublished, before.IsPublished, after.PubTime, before.PubTime,
			after.Top, before.Top, after.ReadCount,
			after.CreateTime, before.CreateTime, after.Author, before.Author)
	}
	// 标签随快照写回：第二版更新未带 tags（保留 go），恢复第一版后仍是 go
	var tagCount int64
	if err := global.GORM.Table(model.TPostTagTable).Where("post_id", postId).Count(&tagCount).Error; err != nil {
		t.Fatalf("统计标签失败: %v", err)
	}
	if tagCount != 1 {
		t.Errorf("恢复后标签关联数 = %d, want 1", tagCount)
	}

	// 工作草稿被清理
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/draft/%d", postId), nil))
	var draftResp draftPayloadEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &draftResp); err != nil {
		t.Fatalf("解析草稿响应失败: %v, body = %s", err, w.Body.String())
	}
	if draftResp.Payload.Payload != nil {
		t.Errorf("恢复后工作草稿应被删除, got %v", draftResp.Payload.Payload)
	}

	// 新增一条 restore 版本且版本号为恢复后的文章版本
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/revisions/%d", postId), nil))
	list = revisionListResponse{}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("解析版本列表失败: %v, body = %s", err, w.Body.String())
	}
	if list.Payload.Total != 3 {
		t.Fatalf("恢复后版本总数 = %d, want 3（save×2 + restore×1）", list.Payload.Total)
	}
	if list.Payload.List[0].Kind != "restore" || list.Payload.List[0].Version != restoreResp.Payload.Version {
		t.Errorf("最新版本 kind/version = %s/%d, want restore/%d",
			list.Payload.List[0].Kind, list.Payload.List[0].Version, restoreResp.Payload.Version)
	}

	// 删除单条版本：成功后该版本不可再读
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete,
		fmt.Sprintf("/revisions/%d/%d", postId, list.Payload.List[1].RevisionId), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("删除版本: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet,
		fmt.Sprintf("/revisions/%d/%d", postId, list.Payload.List[1].RevisionId), nil))
	assertSaveFailed(t, w, "读已删除版本", "版本不存在")

	// 恢复不存在/他人的版本 → 400
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost,
		fmt.Sprintf("/revisions/%d/999999/restore", postId), nil))
	assertSaveFailed(t, w, "恢复不存在的版本", "版本不存在")
}

// TestUpdatePost_OptimisticLock 乐观锁：携带正确版本 → 200 且响应返回新版本；
// 携带过期版本 → 409 + 库中当前版本（metadata.currentVersion）；
// 未携带版本 → 不校验；同版本并发提交恰好一个成功。
func TestUpdatePost_OptimisticLock(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	setupRevisionRoutes(r, handler)

	postId := createPostForRevisions(t, r, "乐观锁文章", "初始正文")
	update := func(version *uint64, content string) *httptest.ResponseRecorder {
		t.Helper()
		body := map[string]any{
			"postId": postId, "title": "乐观锁文章", "postContent": content, "categoryId": 1,
		}
		if version != nil {
			body["version"] = *version
		}
		return doJSON(r, http.MethodPut, "/update", body)
	}
	base := uint64(0)

	// 携带正确版本 0 → 200，响应 version = 1
	w := update(&base, "乐观锁正文第一版")
	if w.Code != http.StatusOK {
		t.Fatalf("正确版本更新: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var okResp struct {
		Payload struct {
			Version uint64 `json:"version"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &okResp); err != nil {
		t.Fatalf("解析更新响应失败: %v, body = %s", err, w.Body.String())
	}
	if okResp.Payload.Version != 1 {
		t.Errorf("响应 version = %d, want 1", okResp.Payload.Version)
	}

	// 携带过期版本 0 → 409 + metadata.currentVersion = 1
	w = update(&base, "过期版本提交的正文")
	if w.Code != http.StatusConflict {
		t.Fatalf("过期版本更新: HTTP Status = %d, want 409, body = %s", w.Code, w.Body.String())
	}
	var conflictResp middleware.ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &conflictResp); err != nil {
		t.Fatalf("解析冲突响应失败: %v, body = %s", err, w.Body.String())
	}
	if conflictResp.Message != "文章已在别处被修改，请重新加载后再保存" {
		t.Errorf("冲突 message = %q", conflictResp.Message)
	}
	if got, ok := conflictResp.Metadata["currentVersion"].(float64); !ok || uint64(got) != 1 {
		t.Errorf("metadata.currentVersion = %v, want 1", conflictResp.Metadata["currentVersion"])
	}

	// 未携带版本 → 不校验，正常推进到 2
	w = update(nil, "无版本提交的正文")
	if w.Code != http.StatusOK {
		t.Fatalf("无版本更新: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	okResp = struct {
		Payload struct {
			Version uint64 `json:"version"`
		} `json:"payload"`
	}{}
	if err := json.Unmarshal(w.Body.Bytes(), &okResp); err != nil {
		t.Fatalf("解析更新响应失败: %v", err)
	}
	if okResp.Payload.Version != 2 {
		t.Errorf("无版本更新后 version = %d, want 2", okResp.Payload.Version)
	}

	// 并发模拟：两个请求都基于版本 2，恰好一个成功（另一个 409）
	stale := uint64(2)
	w1 := update(&stale, "并发提交 A 的正文")
	w2 := update(&stale, "并发提交 B 的正文")
	successes := 0
	conflicts := 0
	for _, wr := range []*httptest.ResponseRecorder{w1, w2} {
		switch wr.Code {
		case http.StatusOK:
			successes++
		case http.StatusConflict:
			conflicts++
		default:
			t.Errorf("并发更新: HTTP Status = %d, body = %s", wr.Code, wr.Body.String())
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Errorf("同版本并发提交: 成功 %d 次 / 冲突 %d 次, want 1/1", successes, conflicts)
	}
}
