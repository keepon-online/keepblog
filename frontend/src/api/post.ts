import { http } from "@/utils/http";
import { apiOrigin } from "@/utils/apiOrigin";

type Result<P = any> = {
  code: number;
  message: string;
  payload?: P;
};

/** 文章在列表里的派生状态：后端按 is_published + pub_time 推导 */
export type PostState = "draft" | "scheduled" | "published";

/** 服务端草稿 / 版本接口的内容字段，键与编辑器表单一致 */
export interface PostPayload {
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

/** 保存 / 更新 / 详情返回的文章标识与版本字段：乐观锁以 version 推进 */
export interface PostVersionFields {
  postId?: number;
  id?: number;
  postSlug?: string;
  /** 落库后的文章版本号，下次保存以此作为基线 */
  version?: number;
}

export interface PostListItem extends PostVersionFields {
  title?: string;
  /** 列表行字段较多，保留索引签名方便直接取用后端新增字段 */
  [key: string]: any;
}

export interface PostPageResult {
  list?: PostListItem[];
  total?: number;
  pageNum?: number;
  pageSize?: number;
}

export interface PostDetailResult extends PostListItem {
  summary?: string;
  tags?: any[];
  categoryId?: number;
  coverImage?: string;
  series?: string;
  type?: number;
  postContent?: string;
  postContentHtml?: string;
  published?: 0 | 1;
  /** 发布时间（unix 秒） */
  pubTime?: number;
  /** 最后修改时间（unix 秒），本地草稿过期判断用 */
  lastModifiedTime?: number;
}

/** 服务端工作草稿（GET /post/draft 的 payload） */
export interface ServerDraftInfo {
  payload: PostPayload;
  /** 建草稿时的文章版本号 */
  baseVersion?: number;
  /** 草稿最后保存时间（unix 秒） */
  updateTime?: number;
  updateBy?: string;
  /** 拉取草稿时文章的当前版本号 */
  postVersion?: number;
}

/** 发布版本（修订）列表项 */
export interface PostRevisionMeta {
  revisionId: number;
  title: string;
  wordCount: number;
  /** save 常规保存 / restore 恢复记录 */
  kind: "save" | "restore";
  version: number;
  /** 创建时间（unix 秒） */
  createTime: number;
  createBy?: string;
}

/** 单个发布版本的内容详情 */
export interface PostRevisionDetail {
  payload?: PostPayload;
  title?: string;
  wordCount?: number;
  kind?: "save" | "restore";
  version?: number;
  createTime?: number;
  createBy?: string;
}

export interface PostListParams {
  pageNum?: number;
  pageSize?: number;
  title?: string;
  categoryId?: number | string;
  /** 传空/缺省表示不过滤 */
  state?: PostState | "";
}

export interface UpdatePostPublishData {
  postId: number | string;
  published?: 0 | 1;
  /** 发布的同时把 pub_time 重置为现在，定时文章立即上线 */
  publishNow?: boolean;
}

/** 获取文章管理列表 */
export const getPostList = (params?: PostListParams) => {
  return http.request<Result<PostPageResult>>("get", "/api/v1/site/post/list", {
    params
  });
};

/** 保存 */
export const savePost = (data?: object) => {
  return http.request<Result<PostVersionFields>>("post", "/api/v1/site/post/save", {
    data
  });
};
/** 更新 */
export const updatePost = (data?: object) => {
  return http.request<Result<PostVersionFields>>("put", "/api/v1/site/post/update", {
    data
  });
};
/** 更新发布状态 */
export const updatePostPublish = (data: UpdatePostPublishData) => {
  return http.request<Result>("put", "/api/v1/site/post/update-publish", {
    data
  });
};

/** 创建公开预览令牌，返回 { token, expiresIn }（秒） */
export const createPreviewToken = (postId: number | string) => {
  return http.request<Result>("post", "/api/v1/site/post/preview-token", {
    data: { postId }
  });
};

/** 拼公开预览链接：控制台与前台同源，/post/:slug?preview_token=xxx */
export const buildPreviewUrl = (slug: string, token: string) => {
  return `${apiOrigin()}/post/${slug}?preview_token=${token}`;
};
export const updatePostTop = (data?: object) => {
  return http.request<Result>("put", "/api/v1/site/post/update-top", {
    data
  });
};
/** 删除**/
export const deletePost = (postId?: string) => {
  return http.request<Result>("delete", "/api/v1/site/post/delete/" + postId);
};
export const updateCover = (postId?: string) => {
  return http.request<Result>(
    "put",
    "/api/v1/site/post/update-cover/" + postId
  );
};

export const updateAllCover = () => {
  return http.request<Result>("put", "/api/v1/site/post/update-cover");
};

/** 获取文章 */
export const getPost = (postId?: number | string | string[]) => {
  return http.request<Result<PostDetailResult>>(
    "get",
    "/api/v1/site/post/detail/" + postId
  );
};

/** 获取随机封面（Pixabay / 默认壁纸） */
export const getRandomCover = () => {
  return http.request<Result>("get", "/api/v1/site/post/random-cover");
};

/**
 * 从部分自动保存内容创建服务端草稿文章：
 * 不要求标题/分类，别名非法或缺失时由服务端自动生成，返回文章 id 与版本号
 */
export const createDraft = (payload: PostPayload) => {
  return http.request<Result<{ postId: number; postSlug?: string; version?: number }>>(
    "post",
    "/api/v1/site/post/draft",
    { data: { payload } }
  );
};

/** 读取服务端工作草稿：payload 为 null 表示没有未发布的修改 */
export const getServerDraft = (postId: number | string) => {
  return http.request<Result<ServerDraftInfo | null>>(
    "get",
    `/api/v1/site/post/draft/${postId}`
  );
};

/** 更新服务端工作草稿（不触碰文章行，上线文章同样适用）；baseVersion 为编辑基线版本 */
export const saveServerDraft = (
  postId: number | string,
  payload: PostPayload,
  baseVersion?: number
) => {
  return http.request<Result<{ savedAt?: number; baseVersion?: number }>>(
    "put",
    `/api/v1/site/post/draft/${postId}`,
    { data: { payload, baseVersion } }
  );
};

/** 丢弃服务端工作草稿（幂等） */
export const discardServerDraft = (postId: number | string) => {
  return http.request<Result>("delete", `/api/v1/site/post/draft/${postId}`);
};

/** 发布版本列表，按时间倒序分页 */
export const getRevisions = (
  postId: number | string,
  pageNum = 1,
  pageSize = 20
) => {
  return http.request<
    Result<{
      list?: PostRevisionMeta[];
      total?: number;
      pageNum?: number;
      pageSize?: number;
    }>
  >("get", `/api/v1/site/post/revisions/${postId}`, {
    params: { pageNum, pageSize }
  });
};

/** 单个发布版本的内容详情 */
export const getRevision = (postId: number | string, revisionId: number | string) => {
  return http.request<Result<PostRevisionDetail>>(
    "get",
    `/api/v1/site/post/revisions/${postId}/${revisionId}`
  );
};

/** 恢复发布版本：把该版本内容写回文章（发布字段不动）并留下恢复记录，返回新版本号 */
export const restoreRevision = (
  postId: number | string,
  revisionId: number | string
) => {
  return http.request<Result<{ version?: number; revisionId?: number }>>(
    "post",
    `/api/v1/site/post/revisions/${postId}/${revisionId}/restore`
  );
};

/** 删除发布版本记录 */
export const deleteRevision = (
  postId: number | string,
  revisionId: number | string
) => {
  return http.request<Result>(
    "delete",
    `/api/v1/site/post/revisions/${postId}/${revisionId}`
  );
};
