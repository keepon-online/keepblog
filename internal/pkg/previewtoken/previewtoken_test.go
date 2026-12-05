package previewtoken

import (
	"strings"
	"testing"
	"time"

	"gitee.com/jieepre/keepblog/config"
)

// setupSecret 写入固定的测试密钥（jwt.secret 同时是预览令牌的 HMAC 密钥）。
// 每个测试包是独立进程，这里改配置不影响其他包的测试。
func setupSecret(t *testing.T, secret string) {
	t.Helper()
	if err := config.StoreForTest(map[string]any{
		"jwt": map[string]any{"secret": secret},
	}); err != nil {
		t.Fatalf("写入测试配置失败: %v", err)
	}
}

const testSecret = "previewtoken-unit-test-secret-0123456789abcdef"

// TestSignVerifyRoundTrip 正常签发的令牌可校验回正确的文章 ID。
func TestSignVerifyRoundTrip(t *testing.T) {
	setupSecret(t, testSecret)
	token, err := Sign(42, 5*time.Minute)
	if err != nil {
		t.Fatalf("Sign 报错: %v", err)
	}
	if !strings.Contains(token, ".") {
		t.Fatalf("令牌形态应为 payload.signature, got %q", token)
	}
	pid, ok := Verify(token)
	if !ok || pid != 42 {
		t.Errorf("Verify = (%d, %v), want (42, true)", pid, ok)
	}
}

// TestVerify_Expired 过期令牌返回 false（30 秒时钟偏移容忍内的过期依然拒绝
// 超过容忍窗口的令牌）。
func TestVerify_Expired(t *testing.T) {
	setupSecret(t, testSecret)
	// 过期 1 小时，远超 30 秒容忍
	token, err := Sign(42, -time.Hour)
	if err != nil {
		t.Fatalf("Sign 报错: %v", err)
	}
	if pid, ok := Verify(token); ok {
		t.Errorf("过期令牌 Verify = (%d, true), want false", pid)
	}
}

// TestVerify_Tampered 载荷或签名任一部分被篡改都必须校验失败。
func TestVerify_Tampered(t *testing.T) {
	setupSecret(t, testSecret)
	token, err := Sign(42, 5*time.Minute)
	if err != nil {
		t.Fatalf("Sign 报错: %v", err)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		t.Fatalf("令牌形态异常: %q", token)
	}

	// 篡改载荷
	badPayload := parts[0]
	if strings.HasSuffix(badPayload, "A") {
		badPayload += "B"
	} else {
		badPayload += "A"
	}
	if _, ok := Verify(badPayload + "." + parts[1]); ok {
		t.Error("篡改载荷后 Verify 应返回 false")
	}

	// 篡改签名
	badSig := parts[1]
	if badSig[0] == 'A' {
		badSig = "B" + badSig[1:]
	} else {
		badSig = "A" + badSig[1:]
	}
	if _, ok := Verify(parts[0] + "." + badSig); ok {
		t.Error("篡改签名后 Verify 应返回 false")
	}

	// 换一把密钥签出的令牌（模拟伪造）
	setupSecret(t, testSecret+"-other")
	forged, _ := Sign(42, 5*time.Minute)
	setupSecret(t, testSecret)
	if _, ok := Verify(forged); ok {
		t.Error("异密钥签发的令牌 Verify 应返回 false")
	}

	// 结构残缺的令牌
	for _, broken := range []string{"", "no-dot", ".abc", "abc."} {
		if _, ok := Verify(broken); ok {
			t.Errorf("残缺令牌 %q Verify 应返回 false", broken)
		}
	}
}

// TestSign_EmptySecret jwt.secret 未配置时必须拒绝签发/校验，
// 不能退化为可伪造的无密钥模式。
func TestSign_EmptySecret(t *testing.T) {
	setupSecret(t, "")
	if _, err := Sign(42, time.Minute); err == nil {
		t.Error("空密钥时 Sign 应返回错误")
	}
	if _, ok := Verify("any.token"); ok {
		t.Error("空密钥时 Verify 应返回 false")
	}
}
