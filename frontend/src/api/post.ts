import { http } from "@/utils/http";
import { apiOrigin } from "@/utils/apiOrigin";

type Result = {
  code: number;
  message: string;
  payload?: any;
};

/** 文章在列表里的派生状态：后端按 is_published + pub_time 推导 */
export type PostState = "draft" | "scheduled" | "published";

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
  return http.request<Result>("get", "/api/v1/site/post/list", {
    params
  });
};

/** 保存 */
export const savePost = (data?: object) => {
  return http.request<Result>("post", "/api/v1/site/post/save", {
    data
  });
};
/** 更新 */
export const updatePost = (data?: object) => {
  return http.request<Result>("put", "/api/v1/site/post/update", {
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
export const getPost = (postId?: string | string[]) => {
  return http.request<Result>("get", "/api/v1/site/post/detail/" + postId);
};

/** 获取随机封面（Pixabay / 默认壁纸） */
export const getRandomCover = () => {
  return http.request<Result>("get", "/api/v1/site/post/random-cover");
};
