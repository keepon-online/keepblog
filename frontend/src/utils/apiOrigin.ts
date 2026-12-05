/**
 * 接口请求的源地址。
 *
 * 生产构建里控制台嵌在 Go 二进制中、与接口同源，必须用当前页面的源。
 * `.env.production` 的 VITE_BASE_URL 写死的是站点域名，axios 封装已在生产环境
 * 忽略它，但 AI 流式、封面上传、监控 WebSocket 这几处不走 axios 的请求此前
 * 直接引用了它——自托管部署时会全部打到站点域名。开发模式下仍走
 * VITE_BASE_URL（配合 vite 代理）。
 */
export function apiOrigin(): string {
  const devBase = import.meta.env.DEV ? import.meta.env.VITE_BASE_URL : "";
  const origin = devBase || (typeof window !== "undefined" ? window.location.origin : "");
  return origin.replace(/\/$/, "");
}
