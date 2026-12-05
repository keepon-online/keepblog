package post

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gitee.com/jieepre/keepblog/global"
	"gitee.com/jieepre/keepblog/internal/model"
	"gitee.com/jieepre/keepblog/internal/pkg/previewtoken"
)

// TestPost_PreviewRendersWorkingDraft 预览带工作草稿的文章：渲染的是草稿的
// 标题与正文（作者"此刻看到的编辑器"），canonical 仍指向文章正式别名；
// 草稿删除后回落为已保存内容；无草稿的行为与以往完全一致。
func TestPost_PreviewRendersWorkingDraft(t *testing.T) {
	r := setupPreviewRouter(t)

	token, err := previewtoken.Sign(1, 10*time.Minute)
	if err != nil {
		t.Fatalf("签发预览令牌失败: %v", err)
	}

	// 种子文章 1（go-quickstart）挂一份工作草稿：改标题与正文，slug 保持原文
	draft := model.PostDraft{
		PostId:      1,
		Payload:     `{"title":"预览草稿标题","postContent":"这是工作草稿里的正文。","summary":"草稿摘要","tags":["go"],"categoryId":1,"coverImage":"","series":"","type":1,"postSlug":"go-quickstart"}`,
		BaseVersion: 0,
		UpdateBy:    "admin",
	}
	if err := global.GORM.Create(&draft).Error; err != nil {
		t.Fatalf("布置工作草稿失败: %v", err)
	}
	t.Cleanup(func() {
		_ = global.GORM.Where("post_id = ?", 1).Delete(&model.PostDraft{}).Error
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/post/go-quickstart?preview_token="+token, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("预览带草稿文章: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	if !strings.Contains(body, "预览草稿标题") {
		t.Error("预览页应渲染草稿标题而非已保存标题")
	}
	if !strings.Contains(body, "这是工作草稿里的正文。") {
		t.Error("预览页应渲染草稿正文而非已保存正文")
	}
	if !strings.Contains(body, "/post/go-quickstart") {
		t.Error("canonical 应仍指向文章自身的正式别名")
	}

	// 草稿删除后：预览回落为已保存内容
	if err := global.GORM.Where("post_id = ?", 1).Delete(&model.PostDraft{}).Error; err != nil {
		t.Fatalf("删除草稿失败: %v", err)
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/post/go-quickstart?preview_token="+token, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("无草稿预览: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	body = w.Body.String()
	if !strings.Contains(body, "Go 快速入门") {
		t.Error("无草稿时预览页应渲染已保存标题")
	}
	if strings.Contains(body, "预览草稿标题") {
		t.Error("草稿删除后不应再渲染草稿标题")
	}

	// 无令牌的普通访问完全不感知草稿（可见性过滤兜底不变）
	draft.PostId = 90 // 种子草稿文章 P90（未发布），挂工作草稿不影响已发布文章
	draft.Payload = `{"title":"P90 的工作草稿","postContent":"P90 草稿正文。","tags":null,"categoryId":1,"type":1}`
	if err := global.GORM.Create(&draft).Error; err != nil {
		t.Fatalf("布置 P90 工作草稿失败: %v", err)
	}
	t.Cleanup(func() {
		_ = global.GORM.Where("post_id = ?", 90).Delete(&model.PostDraft{}).Error
	})
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/post/draft-post", nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("未发布文章普通访问: HTTP Status = %d, want 404", w.Code)
	}
}
