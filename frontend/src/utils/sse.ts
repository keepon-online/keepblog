/**
 * SSE（Server-Sent Events）流解析与 AI 流式事件分发。
 *
 * 事件按"空行分隔、data: 行承载 JSON"的约定切分；分发器保证终态回调只触发
 * 一次——此前 done 事件后循环结束会再补发一次 onDone，error 之后也会触发
 * onDone，抽屉的历史版本因此每次生成重复两条。不依赖 DOM 与 axios，可在
 * Node 下直接单测。
 */

export type SSEEvent = { type?: string } & Record<string, unknown>;

/** 事件回调；返回 false 表示已到终态，应停止读取 */
export type SSEEventHandler = (evt: SSEEvent) => boolean | void;

/**
 * 逐块读取 SSE 文本流并回调事件。
 *
 * 半包留在缓冲区等下一个数据块；连接关闭时若还剩一个没有空行结尾的事件，
 * 也补发出去。回调返回 false 时取消读取并正常返回（不抛错）。
 */
export async function readSSE(
  stream: ReadableStream<Uint8Array>,
  onEvent: SSEEventHandler
): Promise<void> {
  const reader = stream.getReader();
  const decoder = new TextDecoder("utf-8");
  let buffer = "";
  let stopped = false;

  const dispatchBlock = (block: string) => {
    for (const line of block.split("\n")) {
      if (!line.startsWith("data:")) continue;
      let evt: SSEEvent;
      try {
        evt = JSON.parse(line.slice(5).trim());
      } catch {
        /* 非 JSON 的 data 行（心跳、注释）跳过 */
        continue;
      }
      if (onEvent(evt) === false) {
        stopped = true;
        return;
      }
    }
  };

  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      // 统一成 \n，CRLF 结尾的流也能按空行切分
      buffer += decoder.decode(value, { stream: true }).replace(/\r\n/g, "\n");

      // SSE 事件以空行分隔；按块切出完整事件再解析，半包留在 buffer
      const blocks = buffer.split("\n\n");
      buffer = blocks.pop() ?? "";
      for (const block of blocks) {
        dispatchBlock(block);
        if (stopped) break;
      }
      if (stopped) break;
    }
    if (!stopped && buffer.trim()) dispatchBlock(buffer);
  } finally {
    reader.cancel().catch(() => {});
  }
}

export type AIStreamHandlers = {
  onDelta?: (text: string) => void;
  /** 推理模型正文前的思考增量（用于"思考中"展示） */
  onReasoning?: (text: string) => void;
  onDone?: (usage?: any) => void;
  onError?: (message: string) => void;
};

export type AIStreamDispatcher = {
  /** 处理一条事件；返回 false 表示终态已到，应停止读取 */
  onEvent: SSEEventHandler;
  /** 流结束但没有显式 done 事件：按完成处理 */
  end: () => void;
  /** 请求层失败（非 2xx、网络错误） */
  fail: (message: string) => void;
};

/**
 * 把 SSE 事件翻译成 AI 流式回调，并保证 onDone / onError 只触发一次。
 * done 与 error 都算终态：终态之后到达的事件一律忽略。
 */
export function createAIStreamDispatcher(
  handlers: AIStreamHandlers
): AIStreamDispatcher {
  let finished = false;
  const finish = (fn: () => void) => {
    if (finished) return;
    finished = true;
    fn();
  };

  return {
    onEvent: evt => {
      if (finished) return false;
      if (evt.type === "delta" && typeof evt.content === "string") {
        handlers.onDelta?.(evt.content);
      } else if (evt.type === "reasoning" && typeof evt.content === "string") {
        handlers.onReasoning?.(evt.content);
      } else if (evt.type === "done") {
        finish(() => handlers.onDone?.(evt.usage));
        return false;
      } else if (evt.type === "error") {
        const message =
          typeof evt.message === "string" && evt.message
            ? evt.message
            : "生成失败";
        finish(() => handlers.onError?.(message));
        return false;
      }
      return true;
    },
    end: () => finish(() => handlers.onDone?.()),
    fail: message => finish(() => handlers.onError?.(message))
  };
}
