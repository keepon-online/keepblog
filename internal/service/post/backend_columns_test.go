package post

import (
	"testing"

	"gitee.com/jieepre/keepblog/internal/model"
	"gitee.com/jieepre/keepblog/internal/testutil"
)

// TestUpdatePost_WritesExplicitColumnsOnly 钉住 UpdatePost 的显式列更新契约：
// 只覆盖 postUpdateColumns 中的列，read_count/top/is_deleted/create_time/
// post_content_html/status 永不被触碰。可编辑列以传入结构体的值为准（含零值），
// 因此"请求未携带字段保留原值"由 api/admin/post 处理器在调用前从存量行回填，
// 直调服务层的调用方需要自己带上想保留的字段。
func TestUpdatePost_WritesExplicitColumnsOnly(t *testing.T) {
	db := testutil.NewTestDB(t)
	s := NewPostService(db)

	p := model.Post{
		PostId: 8100, Title: "列范围测试", PostSlug: "col-test", Author: "原作者",
		CoverImage: "https://cdn.example.com/old.jpg", PostContent: "原正文",
		PostContentHtml: "<p>原正文</p>", Summary: "原摘要", Type: 1, Top: 2,
		ReadCount: 33, IsPublished: 1, IsDeleted: 0, Status: 2, CategoryId: 1,
		Series: "原系列", CreateTime: 1700000000, PubTime: 1700000000,
	}
	if err := db.Create(&p).Error; err != nil {
		t.Fatalf("构造存量文章报错: %v", err)
	}
	t.Cleanup(func() {
		db.Where("post_id = ?", p.PostId).Delete(&model.Post{})
	})

	// 模拟"只改标题和正文"的编辑请求
	if err := s.UpdatePost(model.Post{PostId: p.PostId, Title: "新标题", PostContent: "新正文"}); err != nil {
		t.Fatalf("UpdatePost 报错: %v", err)
	}

	var got model.Post
	if err := db.Where("post_id = ?", p.PostId).First(&got).Error; err != nil {
		t.Fatalf("查询更新结果报错: %v", err)
	}

	// 不在 postUpdateColumns 里的列必须原样保留
	if got.ReadCount != 33 {
		t.Errorf("ReadCount = %d, want 33（编辑不得重置阅读量）", got.ReadCount)
	}
	if got.Top != 2 {
		t.Errorf("Top = %d, want 2（置顶状态不得被编辑触碰）", got.Top)
	}
	if got.IsDeleted != 0 {
		t.Errorf("IsDeleted = %d, want 0（编辑不得改动软删除标记）", got.IsDeleted)
	}
	if got.CreateTime != 1700000000 {
		t.Errorf("CreateTime = %d, want 1700000000（编辑不得改动创建时间）", got.CreateTime)
	}
	if got.PostContentHtml != "<p>原正文</p>" {
		t.Errorf("PostContentHtml = %q, want 保持原值", got.PostContentHtml)
	}
	if got.Status != 2 {
		t.Errorf("Status = %d, want 2", got.Status)
	}

	// 服务层保护逻辑仍然生效：发布状态/slug/作者/发布时间在传入零值时保留旧值
	if got.IsPublished != 1 {
		t.Errorf("IsPublished = %d, want 1（零值应被保护逻辑还原）", got.IsPublished)
	}
	if got.PostSlug != "col-test" {
		t.Errorf("PostSlug = %q, want col-test", got.PostSlug)
	}
	if got.Author != "原作者" {
		t.Errorf("Author = %q, want 原作者", got.Author)
	}
	if got.PubTime != 1700000000 {
		t.Errorf("PubTime = %d, want 1700000000", got.PubTime)
	}
	if got.Title != "新标题" {
		t.Errorf("Title = %q, want 新标题", got.Title)
	}
	if got.WordCount == 0 {
		t.Error("WordCount 应按新正文重算，不应为 0")
	}

	// 显式列更新的另一面：可编辑列按传入值写入（含零值）
	if got.Summary != "" {
		t.Errorf("Summary = %q, want 空串（显式列更新按传入值写，处理器负责回填省略字段）", got.Summary)
	}
	if got.CoverImage != "" {
		t.Errorf("CoverImage = %q, want 空串（显式列更新按传入值写，处理器负责回填省略字段）", got.CoverImage)
	}
	if got.CategoryId != 0 {
		t.Errorf("CategoryId = %d, want 0（显式列更新按传入值写）", got.CategoryId)
	}
}
