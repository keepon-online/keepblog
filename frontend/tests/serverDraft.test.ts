import { test } from "node:test";
import assert from "node:assert/strict";
import {
  serializePayload,
  isPayloadDirty,
  isPayloadEmpty,
  toContentPayload,
  resolveSaveChannel,
  isConflictError,
  parseConflictVersion,
  isPostGoneError,
  readDraftServerInfo,
  resolveDraftTakeover,
  toDraftOwnerLookup,
  toDraftServerInfo
} from "../src/utils/serverDraft.ts";

test("toContentPayload: 只保留九个内容字段，落库专用字段被剔除", () => {
  const p = toContentPayload({
    postId: 1,
    published: 1,
    pubTime: 123,
    status: 0,
    title: "标题",
    postContent: "正文",
    summary: "摘要",
    tags: ["go"],
    categoryId: 2,
    coverImage: "https://cdn/x.png",
    series: "系列",
    type: 1,
    postSlug: "hello"
  });
  assert.deepEqual(p, {
    title: "标题",
    postContent: "正文",
    summary: "摘要",
    tags: ["go"],
    categoryId: 2,
    coverImage: "https://cdn/x.png",
    series: "系列",
    type: 1,
    postSlug: "hello"
  });
});

test("toContentPayload: 缺失字段补默认值，非数字分类/类型不带脏数据", () => {
  const p = toContentPayload(undefined);
  assert.equal(p.title, "");
  assert.equal(p.postContent, "");
  assert.deepEqual(p.tags, []);
  assert.equal(p.categoryId, undefined);
  assert.equal(p.type, undefined);
});

test("serializePayload: 键序与多余字段不影响结果", () => {
  const a = serializePayload({ title: "t", postContent: "c", postId: 1 });
  const b = serializePayload({ postContent: "c", title: "t", published: 1 });
  assert.equal(a, b);
});

test("serializePayload: 标签顺序不敏感", () => {
  const a = serializePayload({ tags: ["go", "vue"] });
  const b = serializePayload({ tags: ["vue", "go"] });
  assert.equal(a, b);
});

test("serializePayload: 内容变化会反映到序列化结果", () => {
  const a = serializePayload({ postContent: "hello" });
  const b = serializePayload({ postContent: "hello world" });
  assert.notEqual(a, b);
});

test("isPayloadDirty: 与基准一致为 false，字符串与对象基准等价", () => {
  const baseline = serializePayload({ title: "t", postContent: "c" });
  assert.equal(isPayloadDirty({ title: "t", postContent: "c" }, baseline), false);
  assert.equal(isPayloadDirty({ title: "t", postContent: "c" }, { title: "t", postContent: "c" }), false);
  assert.equal(isPayloadDirty({ title: "t", postContent: "c2" }, baseline), true);
});

test("isPayloadDirty: undefined 与空串视为相同内容", () => {
  assert.equal(isPayloadDirty({ summary: undefined }, { summary: "" }), false);
});

test("isPayloadEmpty: 无标题且正文过短才为空", () => {
  assert.equal(isPayloadEmpty({}), true);
  assert.equal(isPayloadEmpty({ postContent: "   ab  " }), true);
  assert.equal(isPayloadEmpty({ postContent: "0123456789" }), false);
  assert.equal(isPayloadEmpty({ title: "标题" }), false);
});

test("resolveSaveChannel: 服务端已建号或路由带 id 走更新，否则新建", () => {
  assert.equal(resolveSaveChannel({ serverPostId: 42 }), "update");
  assert.equal(resolveSaveChannel({ routePostId: "hello-world" }), "update");
  assert.equal(resolveSaveChannel({ routePostId: 7 }), "update");
  assert.equal(resolveSaveChannel({}), "create");
  assert.equal(resolveSaveChannel({ serverPostId: null, routePostId: "" }), "create");
});

const conflictError = {
  response: {
    status: 409,
    data: {
      success: false,
      message: "文章已在别处被修改，请重新加载后再保存",
      payload: { currentVersion: 7 }
    }
  }
};

test("isConflictError: HTTP 409 与业务码 409 都识别为冲突", () => {
  assert.equal(isConflictError(conflictError), true);
  assert.equal(isConflictError({ code: 409 }), true);
  assert.equal(isConflictError({ response: { status: 400, data: { code: 409 } } }), true);
  assert.equal(isConflictError({ response: { status: 400, data: {} } }), false);
  assert.equal(isConflictError(null), false);
  assert.equal(isConflictError(new Error("network")), false);
});

test("parseConflictVersion: 从冲突响应取回 currentVersion", () => {
  assert.equal(parseConflictVersion(conflictError), 7);
});

test("parseConflictVersion: 服务端真实信封把 currentVersion 放在 metadata 里", () => {
  const real = {
    response: {
      status: 409,
      data: {
        success: false,
        code: 4002,
        message: "文章已在别处被修改，请重新加载后再保存",
        metadata: { currentVersion: 12 }
      }
    }
  };
  assert.equal(isConflictError(real), true);
  assert.equal(parseConflictVersion(real), 12);
});

test("parseConflictVersion: 非冲突或缺失版本号返回 null", () => {
  assert.equal(parseConflictVersion({ response: { status: 400, data: {} } }), null);
  assert.equal(parseConflictVersion({ response: { status: 409, data: { payload: {} } } }), null);
  assert.equal(parseConflictVersion(undefined), null);
});

test("toDraftServerInfo: 没有有效文章 id 就不写进草稿，版本号缺失或不合法时不带", () => {
  assert.equal(toDraftServerInfo(undefined), undefined);
  // 版本号再对，没有文章 id 也没有意义
  assert.equal(toDraftServerInfo(null, 0), undefined);
  for (const bad of [0, -1, 1.5, NaN, "42", {}]) {
    assert.equal(toDraftServerInfo(bad), undefined, String(bad));
  }
  assert.deepEqual(toDraftServerInfo(42), { serverPostId: 42 });
  // 版本号只认非负整数
  assert.deepEqual(toDraftServerInfo(42, "3"), { serverPostId: 42 });
  assert.deepEqual(toDraftServerInfo(42, -1), { serverPostId: 42 });
  assert.deepEqual(toDraftServerInfo(42, 0), { serverPostId: 42, version: 0 });
});

test("readDraftServerInfo: 旧记录没有 server 字段、或被改写过时当作没有", () => {
  for (const no of [
    undefined,
    null,
    "42",
    {},
    { serverPostId: "42" },
    { serverPostId: 0 },
    { serverPostId: 4.5 }
  ]) {
    assert.equal(readDraftServerInfo(no), null);
  }
  // 合法记录原样读回，没有的字段不凭空补
  assert.deepEqual(readDraftServerInfo({ serverPostId: 42 }), {
    serverPostId: 42
  });
  assert.deepEqual(readDraftServerInfo({ serverPostId: 42, version: "3" }), {
    serverPostId: 42
  });
  assert.deepEqual(readDraftServerInfo({ serverPostId: 42, version: 3 }), {
    serverPostId: 42,
    version: 3
  });
});

test("草稿记录里的服务端草稿身份写进去再读出来不变", () => {
  const record = {
    ruleForm: { title: "标题" },
    savedAt: 1,
    server: toDraftServerInfo(42, 3)
  };
  // IndexedDB 存的是结构化克隆，JSON 往返足以模拟落盘
  const stored = JSON.parse(JSON.stringify(record));
  assert.deepEqual(readDraftServerInfo(stored.server), {
    serverPostId: 42,
    version: 3
  });
  // 还没建号的记录没有 server 字段，读出 null
  const plain = JSON.parse(JSON.stringify({ ruleForm: {}, savedAt: 1 }));
  assert.equal(readDraftServerInfo(plain.server), null);
});

// 取详情接口（GET /post/detail/:id）的成功信封
const detail = (postId, extra = {}) => ({
  code: 200,
  payload: {
    postId,
    title: "",
    published: 0,
    isDeleted: 0,
    version: 0,
    ...extra
  }
});
// 行不存在时这个接口不报错，而是回零值文章（GetPostDetail 查不到就是零值）
const zeroPost = detail(0);
// http 封装对非 2xx 的抛错形态
const recordNotFound = {
  response: { status: 400, data: { code: 3000, message: "找不到记录" } },
  message: "找不到记录"
};

test("toDraftOwnerLookup: 文章还在时带出 published 与 version", () => {
  assert.deepEqual(
    toDraftOwnerLookup(detail(42, { published: 0, version: 0 })),
    { status: "exists", published: 0, version: 0 }
  );
  assert.deepEqual(
    toDraftOwnerLookup(detail(42, { published: 1, version: 3 })),
    { status: "exists", published: 1, version: 3 }
  );
});

test("toDraftOwnerLookup: 零值文章与已软删除都算文章已不存在", () => {
  assert.deepEqual(toDraftOwnerLookup(zeroPost), { status: "gone" });
  // 后台删除是软删除，详情不过滤已删除，照常返回这一行
  assert.deepEqual(
    toDraftOwnerLookup(detail(42, { isDeleted: 1, published: 1 })),
    { status: "gone" }
  );
});

test("toDraftOwnerLookup: 抛错、非 200、没有 payload 都算取不到", () => {
  // 网络错误等
  assert.deepEqual(toDraftOwnerLookup(null, new Error("Network Error")), {
    status: "unknown"
  });
  // HTTP 400「找不到记录」是查询出错才有的，不代表文章不存在
  assert.deepEqual(toDraftOwnerLookup(null, recordNotFound), {
    status: "unknown"
  });
  assert.deepEqual(toDraftOwnerLookup({ code: 3000, message: "找不到记录" }), {
    status: "unknown"
  });
  assert.deepEqual(toDraftOwnerLookup({ code: 200, payload: null }), {
    status: "unknown"
  });
  assert.deepEqual(toDraftOwnerLookup(null), { status: "unknown" });
});

test("resolveDraftTakeover: 还是没保存过的草稿，交给它的编辑页", () => {
  assert.equal(
    resolveDraftTakeover(
      { serverPostId: 42 },
      { status: "exists", published: 0 }
    ),
    "edit-page"
  );
  assert.equal(
    resolveDraftTakeover(
      { serverPostId: 42, version: 0 },
      { status: "exists", published: 0, version: 0 }
    ),
    "edit-page"
  );
});

test("resolveDraftTakeover: 已发布或在别处被显式保存过，本地这份过时", () => {
  assert.equal(
    resolveDraftTakeover(
      { serverPostId: 42 },
      { status: "exists", published: 1, version: 0 }
    ),
    "stale"
  );
  assert.equal(
    resolveDraftTakeover(
      { serverPostId: 42, version: 0 },
      { status: "exists", published: 0, version: 1 }
    ),
    "stale"
  );
});

test("resolveDraftTakeover: 文章已不存在时本地草稿是仅存的副本；取不到详情时不动它", () => {
  assert.equal(
    resolveDraftTakeover({ serverPostId: 42, version: 0 }, { status: "gone" }),
    "post-gone"
  );
  assert.equal(
    resolveDraftTakeover(
      { serverPostId: 42, version: 0 },
      { status: "unknown" }
    ),
    "unknown"
  );
});

test("resolveDraftTakeover: 记录里没有 version 时只看文章还在且未发布", () => {
  // 详情里的版本号已经前进也交给编辑页：那边的 tryRestoreDraft(文章最后修改时间)
  // 会按时间把过时的本地草稿丢掉
  assert.equal(
    resolveDraftTakeover(
      { serverPostId: 42 },
      { status: "exists", published: 0, version: 7 }
    ),
    "edit-page"
  );
  assert.equal(
    resolveDraftTakeover(
      { serverPostId: 42 },
      { status: "exists", published: 1, version: 7 }
    ),
    "stale"
  );
  // 反过来，详情里没有版本号时也无从比较
  assert.equal(
    resolveDraftTakeover(
      { serverPostId: 42, version: 0 },
      { status: "exists", published: 0 }
    ),
    "edit-page"
  );
});

// http 封装对非 2xx 的抛错形态：axios error，响应体是服务端的错误信封
const postGoneError = {
  response: {
    status: 400,
    data: {
      success: false,
      code: 3000,
      message: "文章不存在",
      timestamp: "2026-12-07 10:00:00",
      path: "/api/v1/site/post/draft/42"
    }
  },
  message: "文章不存在"
};

test("isPostGoneError: HTTP 400 + 业务码 3000 + 文章不存在才算文章已删除", () => {
  assert.equal(isPostGoneError(postGoneError), true);
  // 个别网关把错误包进 HTTP 200：业务代码拿到的是响应体本身
  assert.equal(isPostGoneError({ code: 3000, message: "文章不存在" }), true);
});

test("isPostGoneError: 其他失败都不算，免得误作废还在用的文章 id", () => {
  // 同为业务码 3000 的其他 400
  assert.equal(
    isPostGoneError({
      response: { status: 400, data: { code: 3000, message: "参数错误" } }
    }),
    false
  );
  // 状态码或业务码对不上：宁可停在失败重试，也不另建新草稿
  assert.equal(
    isPostGoneError({
      response: { status: 500, data: { code: 3000, message: "文章不存在" } }
    }),
    false
  );
  assert.equal(
    isPostGoneError({
      response: { status: 404, data: { code: 4000, message: "文章不存在" } }
    }),
    false
  );
  assert.equal(isPostGoneError(conflictError), false);
  // 只有文案、没有信封（如 new Error(res.message)）不算服务端的明确答复
  assert.equal(isPostGoneError(new Error("文章不存在")), false);
  assert.equal(isPostGoneError(new Error("network")), false);
  assert.equal(isPostGoneError(null), false);
});
