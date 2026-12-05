package post

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gitee.com/jieepre/keepblog/global"
	"gitee.com/jieepre/keepblog/internal/model"
	"gitee.com/jieepre/keepblog/pkg/hash"
	"github.com/gin-gonic/gin"
)

// draftPayloadEnvelope 成功响应信封（各接口 payload 字段按需内嵌）。
type draftPayloadEnvelope struct {
	Code    int `json:"code"`
	Payload struct {
		PostId      uint64 `json:"postId"`
		PostSlug    string `json:"postSlug"`
		Version     uint64 `json:"version"`
		SavedAt     uint64 `json:"savedAt"`
		BaseVersion uint64 `json:"baseVersion"`
		Payload     any    `json:"payload"`
		UpdateTime  uint64 `json:"updateTime"`
		UpdateBy    string `json:"updateBy"`
		PostVersion uint64 `json:"postVersion"`
	} `json:"payload"`
}

// setupDraftRoutes 注册带登录态的草稿路由与后台列表（列表用例钉住 LEFT JOIN）。
func setupDraftRoutes(r *gin.Engine, handler *Handler) {
	r.POST("/draft", func(c *gin.Context) {
		c.Set("username", "admin_user")
		handler.CreateDraft(c)
	})
	r.PUT("/draft/:postId", func(c *gin.Context) {
		c.Set("username", "admin_user")
		handler.UpsertDraft(c)
	})
	r.GET("/draft/:postId", handler.GetPostDraft)
	r.DELETE("/draft/:postId", handler.DeletePostDraft)
	r.GET("/list", handler.GetList)
}

// decodeDraftEnvelope 解析草稿接口的成功响应。
func decodeDraftEnvelope(t *testing.T, w *httptest.ResponseRecorder) draftPayloadEnvelope {
	t.Helper()
	var resp draftPayloadEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("解析响应失败: %v, body = %s", err, w.Body.String())
	}
	return resp
}

// TestCreateDraft_PartialPayload 部分载荷的自动保存新建：空标题落为占位标题、
// 分类可为 0、非法别名静默回退自动别名；文章为未发布草稿且出现在后台列表
// （分类缺失不得被 INNER JOIN 藏掉），不产生版本历史，版本为 0。
func TestCreateDraft_PartialPayload(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	setupDraftRoutes(r, handler)

	w := doJSON(r, http.MethodPost, "/draft", map[string]any{
		"payload": map[string]any{
			"title":       "",
			"postContent": "自动保存的草稿正文",
			"categoryId":  0,
			"postSlug":    "Bad_Slug",
			"tags":        []string{"go"},
		},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	resp := decodeDraftEnvelope(t, w)
	if resp.Payload.Version != 0 {
		t.Errorf("version = %d, want 0（新建草稿版本从 0 起算）", resp.Payload.Version)
	}
	if resp.Payload.PostSlug == "" || resp.Payload.PostSlug == "Bad_Slug" {
		t.Errorf("postSlug = %q, want 非法别名被静默替换为自动别名", resp.Payload.PostSlug)
	}

	var saved model.Post
	if err := global.GORM.Where("post_id = ?", resp.Payload.PostId).First(&saved).Error; err != nil {
		t.Fatalf("查询草稿文章失败: %v", err)
	}
	if saved.Title != "未命名草稿" {
		t.Errorf("Title = %q, want 未命名草稿", saved.Title)
	}
	if saved.CategoryId != 0 {
		t.Errorf("CategoryId = %d, want 0（自动保存不校验分类）", saved.CategoryId)
	}
	if saved.IsPublished != 0 {
		t.Errorf("IsPublished = %d, want 0（自动保存创建的必为草稿）", saved.IsPublished)
	}
	if saved.PostSlug != resp.Payload.PostSlug {
		t.Errorf("库中 postSlug = %q, want 与响应一致 %q", saved.PostSlug, resp.Payload.PostSlug)
	}

	// 自动保存不留版本历史：第一次显式保存才留痕
	var revCount int64
	if err := global.GORM.Table(model.TPostRevisionTable).
		Where("post_id", resp.Payload.PostId).Count(&revCount).Error; err != nil {
		t.Fatalf("统计版本历史失败: %v", err)
	}
	if revCount != 0 {
		t.Errorf("自动保存产生版本记录 %d 条, want 0", revCount)
	}

	// 后台列表必须能看到 category_id = 0 的草稿（LEFT JOIN 钉住），分类名为空
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/list?pageNum=1&pageSize=100", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("后台列表: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var listResp struct {
		Payload struct {
			Total int `json:"total"`
			List  []struct {
				PostId       uint64 `json:"postId"`
				Title        string `json:"title"`
				CategoryId   uint32 `json:"categoryId"`
				CategoryName string `json:"categoryName"`
				State        string `json:"state"`
			} `json:"list"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("解析列表响应失败: %v, body = %s", err, w.Body.String())
	}
	found := false
	for _, item := range listResp.Payload.List {
		if item.PostId == resp.Payload.PostId {
			found = true
			if item.Title != "未命名草稿" {
				t.Errorf("列表标题 = %q, want 未命名草稿", item.Title)
			}
			if item.CategoryName != "" {
				t.Errorf("列表分类名 = %q, want 空（分类缺失）", item.CategoryName)
			}
			if item.State != "draft" {
				t.Errorf("列表状态 = %q, want draft", item.State)
			}
		}
	}
	if !found {
		t.Error("category_id = 0 的自动保存草稿未出现在后台列表（LEFT JOIN 未生效）")
	}
}

// TestUpsertDraft_RoundTripAndIsolation 工作草稿 upsert / 读取 / 删除的全链路：
// 只写 post_draft、已发布文章行纹丝不动；重复保存只保留一条；删除幂等；
// 文章不存在（含软删除）返回 400。
func TestUpsertDraft_RoundTripAndIsolation(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	setupDraftRoutes(r, handler)

	// 种子文章 1 已发布；记录基线，自动保存后逐项比对
	var before model.Post
	if err := global.GORM.Where("post_id = ?", 1).First(&before).Error; err != nil {
		t.Fatalf("读取种子文章失败: %v", err)
	}

	// 带 baseVersion 的自动保存：原样落库
	w := doJSON(r, http.MethodPut, "/draft/1", map[string]any{
		"payload": map[string]any{
			"title":       "草稿里的新标题",
			"postContent": "草稿里的新正文",
			"categoryId":  2,
		},
		"baseVersion": 3,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	resp := decodeDraftEnvelope(t, w)
	if resp.Payload.BaseVersion != 3 {
		t.Errorf("baseVersion = %d, want 3（请求携带时原样保存）", resp.Payload.BaseVersion)
	}
	if resp.Payload.SavedAt == 0 {
		t.Error("savedAt 不应为 0")
	}

	// 文章行纹丝不动：自动保存只写 post_draft
	var after model.Post
	if err := global.GORM.Where("post_id = ?", 1).First(&after).Error; err != nil {
		t.Fatalf("读取文章失败: %v", err)
	}
	if after.Title != before.Title || after.PostContent != before.PostContent ||
		after.IsPublished != before.IsPublished || after.PubTime != before.PubTime {
		t.Errorf("自动保存改动了文章行: title=%q/%q content=%q/%q published=%d/%d pubTime=%d/%d",
			after.Title, before.Title, after.PostContent, before.PostContent,
			after.IsPublished, before.IsPublished, after.PubTime, before.PubTime)
	}

	// GET 回环：读到的载荷与保存的一致，postVersion 为文章当前版本
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/draft/1", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET 草稿: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	getResp := decodeDraftEnvelope(t, w)
	if getResp.Payload.PostVersion != before.Version {
		t.Errorf("postVersion = %d, want %d", getResp.Payload.PostVersion, before.Version)
	}
	if getResp.Payload.UpdateBy != "admin_user" {
		t.Errorf("updateBy = %q, want admin_user", getResp.Payload.UpdateBy)
	}
	payload, ok := getResp.Payload.Payload.(map[string]any)
	if !ok {
		t.Fatalf("payload 应为对象, got %T, body = %s", getResp.Payload.Payload, w.Body.String())
	}
	if payload["title"] != "草稿里的新标题" {
		t.Errorf("payload.title = %v, want 草稿里的新标题", payload["title"])
	}
	if payload["postContent"] != "草稿里的新正文" {
		t.Errorf("payload.postContent = %v, want 草稿里的新正文", payload["postContent"])
	}

	// 再存一次不同的载荷：仍然只有一条工作草稿，内容为最新
	w = doJSON(r, http.MethodPut, "/draft/1", map[string]any{
		"payload": map[string]any{"title": "第二次保存", "postContent": "第二份正文"},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("再次保存: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var draftCount int64
	if err := global.GORM.Table(model.TPostDraftTable).
		Where("post_id", 1).Count(&draftCount).Error; err != nil {
		t.Fatalf("统计草稿失败: %v", err)
	}
	if draftCount != 1 {
		t.Errorf("post_draft 行数 = %d, want 1（upsert 覆盖而非追加）", draftCount)
	}

	// baseVersion 未携带时取文章当前版本
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/draft/1", nil))
	getResp = decodeDraftEnvelope(t, w)
	if getResp.Payload.BaseVersion != before.Version {
		t.Errorf("baseVersion = %d, want %d（未携带时取文章当前版本）", getResp.Payload.BaseVersion, before.Version)
	}

	// 删除草稿 + 幂等删除
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodDelete, "/draft/1", nil))
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/draft/1", nil))
	getResp = decodeDraftEnvelope(t, w)
	if getResp.Payload.Payload != nil {
		t.Errorf("删除后 payload = %v, want null", getResp.Payload.Payload)
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/draft/1", nil))
	if w.Code != http.StatusOK {
		t.Errorf("重复删除草稿: HTTP Status = %d, want 200（幂等）, body = %s", w.Code, w.Body.String())
	}

	// 文章不存在的场景：数字 ID 不存在与软删除（种子 91）都返回 400
	w = doJSON(r, http.MethodPut, "/draft/99999", map[string]any{
		"payload": map[string]any{"title": "x", "postContent": "y"},
	})
	assertSaveFailed(t, w, "草稿挂到不存在的文章", "文章不存在")
	w = doJSON(r, http.MethodPut, "/draft/91", map[string]any{
		"payload": map[string]any{"title": "x", "postContent": "y"},
	})
	assertSaveFailed(t, w, "草稿挂到已删除文章", "文章不存在")
}

// TestDraftSlugFallbackRules 自动保存别名的静默规则：合法且未被占用的自定义
// 别名原样保留；保留字与已占用别名静默回退 hashids 自动别名。
func TestDraftSlugFallbackRules(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	setupDraftRoutes(r, handler)

	// 合法自定义别名保留
	w := doJSON(r, http.MethodPost, "/draft", map[string]any{
		"payload": map[string]any{"postContent": "正文", "postSlug": "autosave-custom-slug"},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	resp := decodeDraftEnvelope(t, w)
	if resp.Payload.PostSlug != "autosave-custom-slug" {
		t.Errorf("postSlug = %q, want autosave-custom-slug（合法自定义别名保留）", resp.Payload.PostSlug)
	}

	// 保留字与已占用别名回退 hashids
	for _, tc := range []struct{ name, slug string }{
		{"保留字", "list"},
		{"已占用", "go-quickstart"},
	} {
		w = doJSON(r, http.MethodPost, "/draft", map[string]any{
			"payload": map[string]any{"postContent": "正文", "postSlug": tc.slug},
		})
		if w.Code != http.StatusOK {
			t.Fatalf("%s: HTTP Status = %d, body = %s", tc.name, w.Code, w.Body.String())
		}
		fallback := decodeDraftEnvelope(t, w)
		if fallback.Payload.PostSlug == tc.slug || fallback.Payload.PostSlug == "" {
			t.Errorf("%s: postSlug = %q, want 静默回退自动别名", tc.name, fallback.Payload.PostSlug)
		}
		// 回退别名应能经 hashids 解码回文章 ID（与 /save 的自动别名同源）
		ids, err := hash.New().HashidsDecode(fallback.Payload.PostSlug)
		if err != nil || len(ids) == 0 || uint64(ids[0]) != fallback.Payload.PostId {
			t.Errorf("%s: 回退别名 %q 不能解码回文章 ID %d: %v", tc.name, fallback.Payload.PostSlug, fallback.Payload.PostId, err)
		}
	}
}

// TestUpdatePost_ClearsWorkingDraft 显式保存后工作草稿作废：它承载的是"尚未保存的
// 修改"，内容落库后再留着会让下次进入编辑器误提示"有未发布的修改"。
func TestUpdatePost_ClearsWorkingDraft(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	setupDraftRoutes(r, handler)
	setupHandlerRoutes(r, handler)

	var before model.Post
	if err := global.GORM.Where("post_id = ?", 1).First(&before).Error; err != nil {
		t.Fatalf("读取种子文章失败: %v", err)
	}

	w := doJSON(r, http.MethodPut, "/draft/1", map[string]any{
		"payload": map[string]any{
			"title":       "尚未保存的标题",
			"postContent": "尚未保存的正文",
			"categoryId":  1,
		},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("自动保存: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	draftPayload := func() any {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/draft/1", nil))
		var resp struct {
			Payload map[string]any `json:"payload"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("解析草稿响应失败: %v, body = %s", err, w.Body.String())
		}
		return resp.Payload["payload"]
	}
	if draftPayload() == nil {
		t.Fatal("自动保存后应能读到工作草稿")
	}

	// 显式更新文章（不带版本号：不触发冲突检查）
	w = doJSON(r, http.MethodPut, "/update", map[string]any{
		"postId": 1, "title": before.Title, "postContent": before.PostContent, "categoryId": 1,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("显式更新: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	if got := draftPayload(); got != nil {
		t.Errorf("显式保存后工作草稿应被清掉, got %v", got)
	}
}
