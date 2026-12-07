/**
 * 服务端草稿与乐观锁的纯逻辑工具：内容序列化对比、空表单判断、
 * 保存通道选择、409 冲突解析、本地草稿记住的服务端草稿身份的读写与去向判定。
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

/**
 * 新增页的本地草稿（IndexedDB 的 PostDraft 记录）随内容一起记下的服务端草稿身份，
 * 表示"这份草稿属于哪篇自动保存建出的文章"。新增页自己从不接回它，只在下次进入
 * 新增页时用它取一次文章详情，决定这份草稿的去向（见 resolveDraftTakeover）
 */
export interface DraftServerInfo {
  /** 服务端草稿文章的数字 id */
  serverPostId: number;
  /** 落盘时的文章版本号：文章在别处被显式保存过就对不上，本地这份即过时 */
  version?: number;
}

/** internal/service/post/draft.go 的 SaveDraft 在文章不存在（含已软删除）时回的文案 */
export const POST_GONE_MESSAGE = "文章不存在";

/** result.Error 统一使用的业务码 ErrInvalidParam：所有 400 都是它，光看码区分不了 */
const POST_GONE_CODE = 3000;

function isServerPostId(value: unknown): value is number {
  return typeof value === "number" && Number.isInteger(value) && value > 0;
}

/**
 * 把编辑器当前记住的服务端草稿身份整理成可以写进本地草稿的形态：
 * 文章 id 无效（还没建号）时返回 undefined，版本号缺失或不合法时不带该字段
 */
export function toDraftServerInfo(
  serverPostId: unknown,
  version?: unknown
): DraftServerInfo | undefined {
  if (!isServerPostId(serverPostId)) return undefined;
  const info: DraftServerInfo = { serverPostId };
  if (
    typeof version === "number" &&
    Number.isInteger(version) &&
    version >= 0
  ) {
    info.version = version;
  }
  return info;
}

/**
 * 从本地草稿记录里读回服务端草稿身份。记录可能是旧版本写的或被改写过：
 * 没有 server 字段、文章 id 不是正整数时一律当作没有，返回 null
 */
export function readDraftServerInfo(server: unknown): DraftServerInfo | null {
  if (!server || typeof server !== "object") return null;
  const { serverPostId, version } = server as DraftServerInfo;
  return toDraftServerInfo(serverPostId, version) ?? null;
}

/**
 * 本地草稿所属文章现在的下落，由取详情接口（GET /post/detail/:id）的结果归一而来。
 * 这个接口对"行不存在"不报错：GetPostDetail 用 GORM 的 Scan 查，查不到就返回零值文章，
 * 即 200 + postId 为 0。后台删除是软删除（is_deleted = 1），详情不过滤已删除，
 * 所以已删除的行照常返回、只是 isDeleted 为 1。HTTP 400「找不到记录」只在查询出错时
 * 才出现，不代表文章不存在，归到 unknown
 */
export type DraftOwnerLookup =
  | { status: "exists"; published?: number; version?: number }
  | { status: "gone" }
  | { status: "unknown" };

/**
 * 把取详情接口的调用结果归一成文章下落。error 是 http 封装抛出的异常（没有则为空），
 * res 是正常返回时的响应体；两者只会有一个
 */
export function toDraftOwnerLookup(
  res: any,
  error?: unknown
): DraftOwnerLookup {
  if (error || !res || res.code !== 200 || !res.payload) {
    return { status: "unknown" };
  }
  const post = res.payload;
  // 零值文章（行不存在），或已被软删除
  if (!isServerPostId(post.postId) || post.isDeleted === 1) {
    return { status: "gone" };
  }
  return { status: "exists", published: post.published, version: post.version };
}

/**
 * 新增页初始化时，一份记着服务端草稿身份的本地草稿该怎么处理：
 * - edit-page：文章还是那篇没保存过的草稿，交给它的编辑页
 * - stale：文章已发布或在别处被显式保存过，本地这份已过时
 * - post-gone：文章已不存在，本地草稿是这份内容仅存的副本
 * - unknown：取不到详情，本次不动它
 */
export type DraftTakeover = "edit-page" | "stale" | "post-gone" | "unknown";

/**
 * 记着服务端草稿身份的本地草稿的去向。身份里的 version 是落盘时的文章版本号；
 * 记录里没有时只看"文章还在且未发布"
 */
export function resolveDraftTakeover(
  info: DraftServerInfo,
  owner: DraftOwnerLookup
): DraftTakeover {
  if (owner.status === "unknown") return "unknown";
  if (owner.status === "gone") return "post-gone";
  if (owner.published === 1) return "stale";
  if (
    typeof info.version === "number" &&
    typeof owner.version === "number" &&
    owner.version !== info.version
  ) {
    return "stale";
  }
  return "edit-page";
}

/**
 * 自动保存工作草稿时，服务端是否明确回了"文章不存在"（文章已在别处被删除）。
 * 失败按后台约定走 HTTP 400 + 业务码 + 中文文案；http 封装把非 2xx 以 axios error
 * 抛出，响应体在 error.response.data。个别网关把错误包进 HTTP 200 时，业务代码拿到的
 * 是响应体本身（没有 response 字段），同样认出来
 */
export function isPostGoneError(error: any): boolean {
  if (!error || typeof error !== "object") return false;
  const { response } = error;
  if (response && response.status !== 400) return false;
  const body = response ? response.data : error;
  return body?.code === POST_GONE_CODE && body?.message === POST_GONE_MESSAGE;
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
