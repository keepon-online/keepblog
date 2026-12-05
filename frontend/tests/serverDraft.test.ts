import { test } from "node:test";
import assert from "node:assert/strict";
import {
  serializePayload,
  isPayloadDirty,
  isPayloadEmpty,
  toContentPayload,
  resolveSaveChannel,
  isConflictError,
  parseConflictVersion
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
