package pkg

import (
	"testing"

	"gitee.com/jieepre/keepblog/config"
)

// TestGetPixabayImage_EmptyWithoutKey 未配置 Pixabay key 时不发起请求，
// GetPixabayImage 返回空串，由调用方回退到内置壁纸源。
// 显式写入空 key 而不是依赖"测试进程不加载配置"的偶然状态，
// 覆盖"加载了配置但 key 留空"的部署形态；key 曾硬编码在源码里，
// 该测试同时钉住"空 key 不打网络"这一行为（此前 TestName 会真实联网）。
func TestGetPixabayImage_EmptyWithoutKey(t *testing.T) {
	if err := config.StoreForTest(map[string]any{
		"pixabay": map[string]any{"key": ""},
	}); err != nil {
		t.Fatalf("写入测试配置失败: %v", err)
	}
	if got := GetPixabayImage(); got != "" {
		t.Errorf("未配置 key 时 GetPixabayImage() = %q, want 空串且不发起网络请求", got)
	}
}
