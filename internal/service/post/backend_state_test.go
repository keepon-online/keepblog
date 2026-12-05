package post

import (
	"testing"
	"time"

	"gitee.com/jieepre/keepblog/internal/model"
	"gitee.com/jieepre/keepblog/internal/model/request"
	"gitee.com/jieepre/keepblog/internal/testutil"
)

// TestGetList_DerivesState 后台列表按 is_published/pub_time 派生三态，
// 与 VisibleWhere 的前台可见性语义同源。
func TestGetList_DerivesState(t *testing.T) {
	db := testutil.NewTestDB(t)
	s := NewPostService(db)

	future := uint64(time.Now().Add(1 * time.Hour).Unix())
	now := uint64(time.Now().Unix())
	created := []model.Post{
		{Title: "状态-草稿", IsPublished: 0, PubTime: now, CategoryId: 1, CreateTime: now},
		{Title: "状态-定时", IsPublished: 1, PubTime: future, CategoryId: 1, CreateTime: now},
	}
	for i := range created {
		if err := db.Create(&created[i]).Error; err != nil {
			t.Fatalf("构造状态测试文章失败: %v", err)
		}
	}
	t.Cleanup(func() {
		db.Where("title IN ?", []string{"状态-草稿", "状态-定时"}).Delete(&model.Post{})
	})
	draft, scheduled := &created[0], &created[1]

	got, err := s.GetList(request.PostRequest{PageRequest: request.PageRequest{PageNum: 1, PageSize: 100}})
	if err != nil {
		t.Fatalf("GetList 报错: %v", err)
	}
	if got.Total < 14 {
		t.Fatalf("Total = %d, want >= 14（种子 13 篇未删除 + 2 篇新构造）", got.Total)
	}

	states := map[uint64]string{}
	for _, item := range got.List.([]model.Post) {
		states[item.PostId] = item.State
		if item.State != "draft" && item.State != "scheduled" && item.State != "published" {
			t.Errorf("PostId %d 派生状态 = %q, want draft/scheduled/published 之一", item.PostId, item.State)
		}
	}
	if states[90] != "draft" {
		t.Errorf("种子草稿 P90 State = %q, want draft", states[90])
	}
	if states[1] != "published" {
		t.Errorf("种子已发布 P1 State = %q, want published", states[1])
	}
	if states[scheduled.PostId] != "scheduled" {
		t.Errorf("定时文章 State = %q, want scheduled", states[scheduled.PostId])
	}
	if states[draft.PostId] != "draft" {
		t.Errorf("草稿文章 State = %q, want draft", states[draft.PostId])
	}
}

// TestGetList_StateFilters 每种 state 筛选只返回匹配行，且与 published
// 开关、标题筛选可叠加；未知 state 值不过滤。
func TestGetList_StateFilters(t *testing.T) {
	db := testutil.NewTestDB(t)
	s := NewPostService(db)

	future := uint64(time.Now().Add(2 * time.Hour).Unix())
	now := uint64(time.Now().Unix())
	created := []model.Post{
		{Title: "筛选-草稿", IsPublished: 0, PubTime: now, CategoryId: 1, CreateTime: now},
		{Title: "筛选-定时", IsPublished: 1, PubTime: future, CategoryId: 1, CreateTime: now},
	}
	for i := range created {
		if err := db.Create(&created[i]).Error; err != nil {
			t.Fatalf("构造筛选测试文章失败: %v", err)
		}
	}
	t.Cleanup(func() {
		db.Where("title IN ?", []string{"筛选-草稿", "筛选-定时"}).Delete(&model.Post{})
	})
	draft, scheduled := &created[0], &created[1]

	collectIDs := func(req request.PostRequest) map[uint64]bool {
		t.Helper()
		info, err := s.GetList(req)
		if err != nil {
			t.Fatalf("GetList(%+v) 报错: %v", req, err)
		}
		ids := map[uint64]bool{}
		for _, item := range info.List.([]model.Post) {
			ids[item.PostId] = true
		}
		return ids
	}

	// draft：只含种子 P90 与新草稿，不含已发布文章
	draftIDs := collectIDs(request.PostRequest{
		PageRequest: request.PageRequest{PageNum: 1, PageSize: 100}, State: "draft"})
	if !draftIDs[90] || !draftIDs[draft.PostId] {
		t.Errorf("draft 筛选应含 P90 与新草稿, got %v", draftIDs)
	}
	if draftIDs[1] || draftIDs[scheduled.PostId] {
		t.Errorf("draft 筛选混入了已发布/定时文章: %v", draftIDs)
	}

	// scheduled：只有定时文章
	schedIDs := collectIDs(request.PostRequest{
		PageRequest: request.PageRequest{PageNum: 1, PageSize: 100}, State: "scheduled"})
	if len(schedIDs) != 1 || !schedIDs[scheduled.PostId] {
		t.Errorf("scheduled 筛选应只含新定时文章, got %v", schedIDs)
	}

	// published：不含草稿与定时
	pubIDs := collectIDs(request.PostRequest{
		PageRequest: request.PageRequest{PageNum: 1, PageSize: 100}, State: "published"})
	if pubIDs[90] || pubIDs[draft.PostId] || pubIDs[scheduled.PostId] {
		t.Errorf("published 筛选泄露了草稿/定时文章: %v", pubIDs)
	}
	if !pubIDs[1] {
		t.Errorf("published 筛选应含种子已发布文章 P1")
	}

	// 叠加 published=0 原始开关：published 状态（is_published=1 且到点）必为空
	both := collectIDs(request.PostRequest{
		PageRequest: request.PageRequest{PageNum: 1, PageSize: 100}, State: "published", Published: ptrUint8(0)})
	if len(both) != 0 {
		t.Errorf("state=published + published=0 应为空, got %v", both)
	}

	// 未知 state 不过滤（等价于全量：种子 13 篇未删除 + 2 篇新构造）
	all := collectIDs(request.PostRequest{
		PageRequest: request.PageRequest{PageNum: 1, PageSize: 100}, State: "anything"})
	if len(all) != 15 {
		t.Errorf("未知 state 应不过滤, got %d 篇, want 15", len(all))
	}

	// 与标题筛选叠加
	byTitle := collectIDs(request.PostRequest{
		PageRequest: request.PageRequest{PageNum: 1, PageSize: 100}, State: "scheduled", Title: "筛选-定时"})
	if len(byTitle) != 1 || !byTitle[scheduled.PostId] {
		t.Errorf("state+title 叠加筛选应只命中定时文章, got %v", byTitle)
	}
}

func ptrUint8(v uint8) *uint8 {
	return &v
}
