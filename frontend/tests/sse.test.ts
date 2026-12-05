import { test } from "node:test";
import assert from "node:assert/strict";
import { createAIStreamDispatcher, readSSE } from "../src/utils/sse.ts";

/** 把若干文本块包成 ReadableStream，模拟分块到达的 SSE 响应体 */
function streamOf(...chunks: string[]): ReadableStream<Uint8Array> {
  const encoder = new TextEncoder();
  return new ReadableStream<Uint8Array>({
    start(controller) {
      for (const chunk of chunks) controller.enqueue(encoder.encode(chunk));
      controller.close();
    }
  });
}

test("readSSE: 事件被数据块边界切开时仍能完整解析", async () => {
  const events: string[] = [];
  await readSSE(
    streamOf(
      'data: {"type":"delta","content":"你"}\n\ndata: {"type":"del',
      'ta","content":"好"}\n\n'
    ),
    evt => {
      events.push(String(evt.content));
    }
  );
  assert.deepEqual(events, ["你", "好"]);
});

test("readSSE: 连接关闭时补发没有空行结尾的最后一个事件", async () => {
  const types: string[] = [];
  await readSSE(streamOf('data: {"type":"delta","content":"x"}\n\ndata: {"type":"done"}'), evt => {
    types.push(String(evt.type));
  });
  assert.deepEqual(types, ["delta", "done"]);
});

test("readSSE: 非 JSON 的 data 行与 CRLF 结尾都被正确处理", async () => {
  const types: string[] = [];
  await readSSE(
    streamOf('data: ping\r\n\r\ndata: {"type":"delta","content":"x"}\r\n\r\n'),
    evt => {
      types.push(String(evt.type));
    }
  );
  assert.deepEqual(types, ["delta"]);
});

test("readSSE: 回调返回 false 后停止读取，不再回调后续事件", async () => {
  const types: string[] = [];
  await readSSE(
    streamOf(
      'data: {"type":"done"}\n\ndata: {"type":"delta","content":"late"}\n\n'
    ),
    evt => {
      types.push(String(evt.type));
      return evt.type !== "done";
    }
  );
  assert.deepEqual(types, ["done"]);
});

function recorded() {
  const calls: string[] = [];
  const handlers = {
    onDelta: (text: string) => calls.push(`delta:${text}`),
    onReasoning: (text: string) => calls.push(`reasoning:${text}`),
    onDone: (usage?: unknown) => calls.push(`done:${JSON.stringify(usage)}`),
    onError: (message: string) => calls.push(`error:${message}`)
  };
  return { calls, handlers };
}

test("dispatcher: done 事件只触发一次 onDone，随后的 end 不再补发", () => {
  const { calls, handlers } = recorded();
  const dispatcher = createAIStreamDispatcher(handlers);
  assert.equal(dispatcher.onEvent({ type: "delta", content: "a" }), true);
  assert.equal(
    dispatcher.onEvent({ type: "done", usage: { tokens: 3 } }),
    false
  );
  dispatcher.end();
  dispatcher.end();
  dispatcher.fail("迟到的失败");
  assert.deepEqual(calls, ["delta:a", 'done:{"tokens":3}']);
});

test("dispatcher: error 之后不再触发 onDone", () => {
  const { calls, handlers } = recorded();
  const dispatcher = createAIStreamDispatcher(handlers);
  dispatcher.onEvent({ type: "error", message: "配额不足" });
  dispatcher.end();
  dispatcher.onEvent({ type: "done" });
  assert.deepEqual(calls, ["error:配额不足"]);
});

test("dispatcher: error 事件缺少 message 时使用默认文案", () => {
  const { calls, handlers } = recorded();
  createAIStreamDispatcher(handlers).onEvent({ type: "error" });
  assert.deepEqual(calls, ["error:生成失败"]);
});

test("dispatcher: 流结束但没有 done 事件时按完成处理", () => {
  const { calls, handlers } = recorded();
  const dispatcher = createAIStreamDispatcher(handlers);
  dispatcher.onEvent({ type: "reasoning", content: "思考" });
  dispatcher.end();
  assert.deepEqual(calls, ["reasoning:思考", "done:undefined"]);
});

test("dispatcher: fail 只触发一次 onError", () => {
  const { calls, handlers } = recorded();
  const dispatcher = createAIStreamDispatcher(handlers);
  dispatcher.fail("请求失败（400）");
  dispatcher.end();
  assert.deepEqual(calls, ["error:请求失败（400）"]);
});
