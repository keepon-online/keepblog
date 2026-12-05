/**
 * 服务端草稿与乐观锁的纯逻辑工具：内容序列化对比、空表单判断、
 * 保存通道选择、409 冲突解析。
 *
 * 不依赖 Vue / DOM / 网络封装，保证 node --test 可以直接单测这些判断。
 */

/** 服务端草稿 / 版本接口使用的九个内容字段，键与编辑器表单一致 */
export interface ContentPayload {
  title?: string;
  postContent?: string;
  summary?: string;
  tags?: string[];
  categoryId?: number;
  coverImage?: string;
  series?: string;
  type?: number;
  postSlug?: string;
}

/**
 * 从任意表单对象提取九个内容字段并补默认值。
 * postId、published、pubTime 等落库专用字段不属于内容，不参与脏判断与草稿保存
 */
export function toContentPayload(source: any): ContentPayload {
  return {
    title: source?.title ?? "",
    postContent: source?.postContent ?? "",
    summary: source?.summary ?? "",
    tags: Array.isArray(source?.tags) ? source.tags.map((t: any) => String(t)) : [],
    categoryId: typeof source?.categoryId === "number" ? source.categoryId : undefined,
    coverImage: source?.coverImage ?? "",
    series: source?.series ?? "",
    type: typeof source?.type === "number" ? source.type : undefined,
    postSlug: source?.postSlug ?? ""
  };
}

/**
 * 内容 payload 的标准序列化：键序固定、标签排序。
 * 作为"服务端已承认内容"的对比基准，避免键序差异造成假脏
 */
export function serializePayload(payload: ContentPayload | any): string {
  const p = toContentPayload(payload);
  return JSON.stringify([
    p.title,
    p.postContent,
    p.summary,
    [...p.tags].sort(),
    p.categoryId ?? null,
    p.coverImage,
    p.series,
    p.type ?? null,
    p.postSlug
  ]);
}

/**
 * 当前内容相对基准（上次显式保存或上次自动保存）是否有改动。
 * 基准可以直接传 serializePayload 的结果字符串，省一次重复序列化
 */
export function isPayloadDirty(
  current: ContentPayload | any,
  acknowledged: string | ContentPayload | any
): boolean {
  const baseline =
    typeof acknowledged === "string" ? acknowledged : serializePayload(acknowledged);
  return serializePayload(current) !== baseline;
}

/** 空表单：没有标题且正文不足 10 个字符，不值得为它建服务端草稿 */
export function isPayloadEmpty(payload: ContentPayload | any): boolean {
  const p = toContentPayload(payload);
  return !p.title && (!p.postContent || p.postContent.trim().length < 10);
}

export type SaveChannel = "create" | "update";

/**
 * 保存通道选择：服务端草稿已建号（新文章就地升级为编辑）或路由带 id 走更新，
 * 否则走新建。editor.vue 的 requestSave 与 isEdit 推导共用这一判断
 */
export function resolveSaveChannel(opts: {
  serverPostId?: number | null;
  routePostId?: string | number | null;
}): SaveChannel {
  if (opts.serverPostId != null) return "update";
  if (opts.routePostId != null && opts.routePostId !== "") return "update";
  return "create";
}

/** 是否为版本冲突：HTTP 409，或业务码 409（个别接口以 200 包 409 返回） */
export function isConflictError(error: any): boolean {
  if (!error || typeof error !== "object") return false;
  if (error.response?.status === 409) return true;
  return error.response?.data?.code === 409 || error.code === 409;
}

/** 从冲突响应中取服务端当前版本号；非冲突或缺失时返回 null */
export function parseConflictVersion(error: any): number | null {
  if (!isConflictError(error)) return null;
  // 服务端的错误信封把扩展信息放在 metadata 里（信封没有 payload 字段）；
  // 兼容读取 payload 是为了不依赖某一种网关的包装方式
  const body = error.response?.data;
  const current = body?.metadata?.currentVersion ?? body?.payload?.currentVersion;
  return typeof current === "number" ? current : null;
}
