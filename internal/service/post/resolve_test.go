package post

import (
	"testing"
	"time"

	"gitee.com/jieepre/keepblog/internal/model"
	"gitee.com/jieepre/keepblog/internal/testutil"
	"gitee.com/jieepre/keepblog/pkg/hash"
)

// TestResolvePostRef 解析顺序契约：slug 精确匹配优先，其次 hashids 解码，
// 最后正整数兜底。自定义 slug 恰为合法 hashids 串时必须命中 slug 对应的文章。
func TestResolvePostRef(t *testing.T) {
	db := testutil.NewTestDB(t)
	s := NewPostService(db)

	// 种子文章 1 的自定义别名
	if id, ok := s.ResolvePostRef("go-quickstart"); !ok || id != 1 {
		t.Errorf("ResolvePostRef(自定义 slug) = (%d, %v), want (1, true)", id, ok)
	}

	// 自动生成路径：SavePost 不带 slug → hashids 形态别名，可解析回同一篇
	id, err := s.SavePost(model.Post{Title: "hashids 解析测试", PostContent: "内容", CategoryId: 1})
	if err != nil {
		t.Fatalf("SavePost 报错: %v", err)
	}
	var autoRow model.Post
	if err := db.Where("post_id = ?", id).First(&autoRow).Error; err != nil {
		t.Fatalf("查询自动生成 slug 失败: %v", err)
	}
	if got, ok := s.ResolvePostRef(autoRow.PostSlug); !ok || got != int(id) {
		t.Errorf("ResolvePostRef(hashids slug %q) = (%d, %v), want (%d, true)", autoRow.PostSlug, got, ok, id)
	}
	t.Cleanup(func() {
		db.Where("post_id = ?", id).Delete(&model.Post{})
	})

	// 数字 ID 兜底（ Seeds 中不存在 424242 的 slug/行，纯数字直达 ID）
	if got, ok := s.ResolvePostRef("424242"); !ok || got != 424242 {
		t.Errorf("ResolvePostRef(数字) = (%d, %v), want (424242, true)", got, ok)
	}

	// 未知引用：非 slug、非 hashids（含连字符不在 hashids 字母表）、非数字
	if got, ok := s.ResolvePostRef("no-such-slug-xyz"); ok || got != 0 {
		t.Errorf("ResolvePostRef(未知) = (%d, %v), want (0, false)", got, ok)
	}
	if _, ok := s.ResolvePostRef(""); ok {
		t.Error("空引用应返回 false")
	}

	// 自定义 slug 恰为合法 hashids 串：构造一篇 slug = hashids(50) 的文章，
	// 必须按 slug 命中该文章而不是解码出 50（hashids 是可逆编码，slug 优先是硬约束）
	otherHid, _ := hash.New().HashidsEncode([]int{50})
	trap := model.Post{
		PostId: 9100, Title: "slug 优先测试", PostSlug: otherHid,
		PostContent: "内容", IsPublished: 1, IsDeleted: 0, CategoryId: 1,
		CreateTime: uint64(time.Now().Unix()), PubTime: uint64(time.Now().Unix()),
	}
	if err := db.Create(&trap).Error; err != nil {
		t.Fatalf("构造 trap 文章失败: %v", err)
	}
	t.Cleanup(func() {
		db.Where("post_id = ?", trap.PostId).Delete(&model.Post{})
	})
	if got, ok := s.ResolvePostRef(otherHid); !ok || got != int(trap.PostId) {
		t.Errorf("ResolvePostRef(slug 形似 hashids) = (%d, %v), want (%d, true)（slug 必须优先于 hashids 解码）",
			got, ok, trap.PostId)
	}

	// 软删除文章的 slug 仍可解析（状态过滤由调用方负责）
	if got, ok := s.ResolvePostRef("deleted-post"); !ok || got != 91 {
		t.Errorf("ResolvePostRef(已删除 slug) = (%d, %v), want (91, true)", got, ok)
	}
}
