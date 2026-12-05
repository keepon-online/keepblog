package post

import (
	"net/http"
	"testing"
	"time"

	"gitee.com/jieepre/keepblog/global"
	"gitee.com/jieepre/keepblog/internal/model"
)

// TestPublishPost_PublishNowMakesScheduledVisible 列表页"立即发布"：
// 定时未到点的文章 is_published 本就是 1，publishNow 把 pub_time 拉回当前，
// 前台查询到点自然匹配，立即对访客可见。
func TestPublishPost_PublishNowMakesScheduledVisible(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	r.PUT("/update-publish", handler.PublishPost)
	svc := handler.Service.PostService

	future := uint64(time.Now().Add(1 * time.Hour).Unix())
	now := uint64(time.Now().Unix())
	scheduled := model.Post{
		Title: "定时-立即发布", PostSlug: "publish-now-test", IsPublished: 1,
		PubTime: future, CreateTime: now, CategoryId: 1,
	}
	if err := global.GORM.Create(&scheduled).Error; err != nil {
		t.Fatalf("构造定时文章失败: %v", err)
	}
	t.Cleanup(func() {
		global.GORM.Where("post_id = ?", scheduled.PostId).Delete(&model.Post{})
	})

	// published 未携带 + publishNow：保持 is_published=1，仅把 pub_time 拉回现在
	w := doJSON(r, http.MethodPut, "/update-publish", map[string]any{
		"postId": scheduled.PostId, "publishNow": true,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("立即发布: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var after model.Post
	if err := global.GORM.Where("post_id = ?", scheduled.PostId).First(&after).Error; err != nil {
		t.Fatalf("查询更新结果失败: %v", err)
	}
	if after.IsPublished != 1 {
		t.Errorf("IsPublished = %d, want 1", after.IsPublished)
	}
	if after.PubTime > now {
		t.Errorf("PubTime = %d, want <= %d（pub_time 应被拉回当前时刻）", after.PubTime, now)
	}
	got, err := svc.GetPost(int(scheduled.PostId))
	if err != nil || got.PostId != scheduled.PostId {
		t.Errorf("GetPost(立即发布后) = (%d, %v), want 可见 (%d, nil)", got.PostId, err, scheduled.PostId)
	}

	// 显式下线：published=0，is_published 变 0（历史语义不变）
	w = doJSON(r, http.MethodPut, "/update-publish", map[string]any{
		"postId": scheduled.PostId, "published": 0,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("下线: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	if err := global.GORM.Where("post_id = ?", scheduled.PostId).First(&after).Error; err != nil {
		t.Fatalf("查询下线结果失败: %v", err)
	}
	if after.IsPublished != 0 {
		t.Errorf("下线后 IsPublished = %d, want 0", after.IsPublished)
	}

	// published=0 时 publishNow 不应触发（目标不是"已发布"）
	draft := model.Post{
		Title: "草稿-开关", PostSlug: "publish-draft-test", IsPublished: 0,
		PubTime: now, CreateTime: now, CategoryId: 1,
	}
	if err := global.GORM.Create(&draft).Error; err != nil {
		t.Fatalf("构造草稿失败: %v", err)
	}
	t.Cleanup(func() {
		global.GORM.Where("post_id = ?", draft.PostId).Delete(&model.Post{})
	})
	w = doJSON(r, http.MethodPut, "/update-publish", map[string]any{
		"postId": draft.PostId, "published": 0, "publishNow": true,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("草稿开关: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	// 每次查询都用全新结构体承接：gorm 的 First 会把目标结构体的非零主键
	// 追加为查询条件，复用旧变量会带上上一行的 post_id 导致"查不到"
	var draftAfter model.Post
	if err := global.GORM.Where("post_id = ?", draft.PostId).First(&draftAfter).Error; err != nil {
		t.Fatalf("查询草稿结果失败: %v", err)
	}
	after = draftAfter
	if after.IsPublished != 0 {
		t.Errorf("草稿 IsPublished = %d, want 0（publishNow 不适用于未发布目标）", after.IsPublished)
	}

	// 不存在的文章 → 400
	w = doJSON(r, http.MethodPut, "/update-publish", map[string]any{
		"postId": 99999, "published": 1,
	})
	assertSaveFailed(t, w, "文章不存在", "文章不存在")
}

// TestPublishPost_PublishFlipNotifiesOnlyOnUnpublishedToPublished 通知规则与
// 编辑接口同源：仅"未发布 → 已发布"翻转时触发。通知在未配置 webhook 时是
// 空操作，这里只验证发布状态本身翻转正确。
func TestPublishPost_PublishFlipNotifiesOnlyOnUnpublishedToPublished(t *testing.T) {
	r, handler, cleanup := setupTestRouter(t)
	defer cleanup()
	r.PUT("/update-publish", handler.PublishPost)

	now := uint64(time.Now().Unix())
	draft := model.Post{
		Title: "草稿-翻转发布", PostSlug: "flip-publish-test", IsPublished: 0,
		PubTime: now, CreateTime: now, CategoryId: 1,
	}
	if err := global.GORM.Create(&draft).Error; err != nil {
		t.Fatalf("构造草稿失败: %v", err)
	}
	t.Cleanup(func() {
		global.GORM.Where("post_id = ?", draft.PostId).Delete(&model.Post{})
	})

	w := doJSON(r, http.MethodPut, "/update-publish", map[string]any{
		"postId": draft.PostId, "published": 1,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("翻转发布: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	var after model.Post
	if err := global.GORM.Where("post_id = ?", draft.PostId).First(&after).Error; err != nil {
		t.Fatalf("查询结果失败: %v", err)
	}
	if after.IsPublished != 1 {
		t.Errorf("翻转后 IsPublished = %d, want 1", after.IsPublished)
	}

	// 已发布文章再次 published=1：非翻转，状态保持，pub_time 不得被改动
	before := after.PubTime
	w = doJSON(r, http.MethodPut, "/update-publish", map[string]any{
		"postId": draft.PostId, "published": 1,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("重复发布: HTTP Status = %d, body = %s", w.Code, w.Body.String())
	}
	if err := global.GORM.Where("post_id = ?", draft.PostId).First(&after).Error; err != nil {
		t.Fatalf("查询结果失败: %v", err)
	}
	if after.PubTime != before {
		t.Errorf("重复发布后 PubTime = %d, want 保持 %d（非翻转操作不得改发布时间）", after.PubTime, before)
	}
}
