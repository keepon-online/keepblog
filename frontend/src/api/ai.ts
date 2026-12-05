import { http } from "@/utils/http";
import { getToken, formatToken } from "@/utils/auth";
import { createAIStreamDispatcher, readSSE } from "@/utils/sse";
import type { AIStreamHandlers } from "@/utils/sse";

export type { AIStreamHandlers };

type Result = {
  code: number;
  message?: string;
  payload?: any;
};

export type AIModelOption = {
  name: string;
  model: string;
};

export type AIStatus = {
  enabled: boolean;
  model: string;
  todayUsed: number;
  dailyQuota: number;
  defaultModel?: string;
  models?: AIModelOption[];
};

export type AITemplateItem = {
  key: string;
  defaultContent: string;
  content: string;
};

export type AIEditRequest = {
  /** 多模型切换：ai.models 里的 name，空用默认 */
  model?: string;
  task:
    | "polish"
    | "continue"
    | "title"
    | "summary"
    | "refine"
    | "tags"
    | "proofread"
    | "outline";
  mode?:
    | "polish"
    | "expand"
    | "shorten"
    | "translate"
    | "code_comment"
    | "code_bug"
    | "code_optimize"
    | "code_test"
    | "code_convert"
    | "code_explain"
    | "mermaid";
  selection?: string;
  before?: string;
  after?: string;
  title?: string;
  series?: string;
  digest?: string;
  /** refine 任务：上一版结果 */
  previous?: string;
  /** refine 任务：追加修饰要求 */
  instruction?: string;
};

/** 探测 AI 是否可用（未配置 apiKey 时前端隐藏所有 AI 入口） */
export const getAIStatus = () => {
  return http.request<Result>("get", "/api/v1/ai/status");
};

const resolveBaseURL = () => {
  const base =
    (import.meta.env.VITE_BASE_URL as string) ||
    (typeof window !== "undefined" ? window.location.origin : "");
  return base.replace(/\/$/, "");
};

/**
 * 取可用 accessToken：过期时先经 /api/refreshToken 无感续期（与 axios
 * 拦截器同款语义）。原生 fetch 不走拦截器，token 过期会以 401 失败，
 * 这里在发流式请求前对齐一次。
 */
async function ensureAccessToken(): Promise<string> {
  const data: any = getToken();
  if (!data?.accessToken) return "";
  const expired = parseInt(data.expires) - Date.now() <= 0;
  if (!expired) return data.accessToken;
  // 裸 fetch 刷新：不走 axios 拦截器——后者在刷新失败（401）时会触发
  // 全局 logOut() 把用户踢回登录页，对"点一下 AI 按钮"来说副作用过重。
  // 这里失败就静默返回旧 token，由后续请求自行暴露真实错误。
  try {
    const resp = await fetch(resolveBaseURL() + "/api/refreshToken", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ refreshToken: data.refreshToken })
    });
    if (resp.ok) {
      const res: any = await resp.json();
      if (res?.code === 200 && res?.payload?.accessToken) {
        return res.payload.accessToken;
      }
    }
    return getToken()?.accessToken ?? data.accessToken;
  } catch {
    return data.accessToken;
  }
}

/**
 * SSE 流式 AI 编辑。
 *
 * 不走 axios 封装：纯 http 客户端会缓冲整个响应体，流式语义必须用原生
 * fetch + ReadableStream 手工解析 `data:` 行。鉴权头与 axios 侧保持一致。
 *
 * @returns abort：中止生成（同时中断上游请求）
 */
export const streamAIEdit = (
  body: AIEditRequest,
  handlers: AIStreamHandlers
): (() => void) => {
  const controller = new AbortController();
  const base = resolveBaseURL();
  // 终态回调只触发一次：done/error 之后停止读取，流意外结束按完成处理
  const dispatcher = createAIStreamDispatcher(handlers);

  (async () => {
    try {
      const accessToken = await ensureAccessToken();
      const resp = await fetch(base + "/api/v1/ai/edit", {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          ...(accessToken
            ? { Authorization: formatToken(accessToken) }
            : {})
        },
        body: JSON.stringify(body),
        signal: controller.signal
      });

      if (!resp.ok || !resp.body) {
        // 非流式错误信封（参数错/未配置/超配额），读完整体再回调
        const text = await resp.text();
        let message = `请求失败（${resp.status}）`;
        try {
          const data = JSON.parse(text);
          message = data.message || message;
        } catch {
          /* 非 JSON 保持默认消息 */
        }
        dispatcher.fail(message);
        return;
      }

      await readSSE(resp.body, dispatcher.onEvent);
      // 服务端正常结束但没有显式 done 事件
      dispatcher.end();
    } catch (e: any) {
      if (e?.name === "AbortError") return; // 主动停止不算错误
      const detail = e?.message ? `${e.message}` : "网络错误（无法连接服务）";
      dispatcher.fail(detail);
    }
  })();

  return () => controller.abort();
};

/** 模板列表：内置默认 + 用户覆盖 */
export const getAITemplates = () => {
  return http.request<Result>("get", "/api/v1/ai/templates");
};

/** 保存模板覆盖（content 为空即恢复默认） */
export const saveAITemplate = (key: string, content: string) => {
  return http.request<Result>("put", "/api/v1/ai/templates", {
    data: { key, content }
  });
};

export type AIModelEntry = {
  name: string;
  model: string;
  baseURL?: string;
  apiKey?: string;
  maxTokens?: number;
};

export type AIConfigInfo = {
  baseURL: string;
  apiKeySet: boolean;
  apiKeyMasked: string;
  model: string;
  maxTokens: number;
  dailyQuota: number;
  styleHint: string;
  timeout: number;
  models: AIModelEntry[];
  fromDB: Record<string, boolean>;
};

export type AISaveConfigRequest = {
  baseURL?: string;
  apiKey?: string;
  clearApiKey?: boolean;
  model?: string;
  maxTokens?: number;
  dailyQuota?: number;
  styleHint?: string;
  timeout?: number;
  models?: AIModelEntry[];
};

/** 读当前生效 AI 配置（apiKey 仅掩码） */
export const getAIConfig = () => {
  return http.request<Result>("get", "/api/v1/ai/config");
};

/** 保存配置覆盖层：字段留空回落 config.yaml 基线 */
export const updateAIConfig = (data: AISaveConfigRequest) => {
  return http.request<Result>("put", "/api/v1/ai/config", { data });
};
