// Package previewtoken 签发/校验前台预览令牌。
//
// 未发布（草稿/定时未到点）的文章在后台编辑时需要在前台主题里预览真实效果，
// 但公网 URL 必须保持不可猜：令牌 = base64url(载荷) + "." + base64url(HMAC-SHA256)，
// 密钥复用 jwt.secret（登录令牌同源泄露面，长度已有启动校验兜底）。
// 校验通过才允许 GetPostDetail 绕过可见性过滤，且响应强制 noindex，
// 避免预览页被搜索引擎收录造成草稿内容泄露。
package previewtoken

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"gitee.com/jieepre/keepblog/config"
)

// payload 令牌载荷。exp 为签发时刻 + TTL 的 Unix 秒。
type payload struct {
	Pid uint64 `json:"pid"`
	Exp int64  `json:"exp"`
}

// clockSkew 校验时容忍的时钟偏移。多机部署或签发/访问之间稍有延迟时，
// 严格相等会把仍然有效的令牌误判为过期；30 秒足够覆盖这类抖动。
const clockSkew = 30 * time.Second

// signingKey 返回 HMAC 密钥（jwt.secret）。空串时签名与校验都必须直接失败，
// 不能退化为"无密钥"——那样任何人都能伪造预览令牌绕过可见性过滤。
func signingKey() string {
	cfg := config.Get()
	if cfg.Jwt == nil {
		return ""
	}
	return cfg.Jwt.Secret
}

// Sign 为文章签发有效期 ttl 的预览令牌。jwt.secret 未配置时返回错误。
func Sign(postId uint64, ttl time.Duration) (string, error) {
	secret := signingKey()
	if secret == "" {
		return "", errors.New("previewtoken: jwt.secret 未配置，无法签发预览令牌")
	}
	raw, err := json.Marshal(payload{Pid: postId, Exp: time.Now().Add(ttl).Unix()})
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(encoded))
	return encoded + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

// Verify 校验预览令牌，返回其指向的文章 ID。签名不符、载荷损坏或已过期
// （含时钟偏移容忍）均返回 ok=false；调用方应把失败当"无令牌"处理，
// 请求回落为普通访问，由可见性过滤决定是否 404。
func Verify(token string) (postId uint64, ok bool) {
	secret := signingKey()
	if secret == "" || token == "" {
		return 0, false
	}
	encoded, sig, found := strings.Cut(token, ".")
	if !found || encoded == "" || sig == "" {
		return 0, false
	}
	// hmac.Equal 恒时比较，避免逐字节比较泄露签名前缀
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(encoded))
	want, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(want, mac.Sum(nil)) {
		return 0, false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return 0, false
	}
	var p payload
	if err := json.Unmarshal(decoded, &p); err != nil {
		return 0, false
	}
	if time.Now().Unix() > p.Exp+int64(clockSkew.Seconds()) {
		return 0, false
	}
	return p.Pid, true
}
