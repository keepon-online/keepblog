import { ref, computed, type Ref } from "vue";
import { ElMessageBox } from "element-plus";
import { useDebounceFn } from "@vueuse/core";
import { message } from "@/utils/message";
import {
  createDraft,
  getServerDraft,
  saveServerDraft,
  discardServerDraft,
  type PostPayload,
  type ServerDraftInfo
} from "@/api/post";
import {
  isPayloadEmpty,
  isPostGoneError,
  POST_GONE_MESSAGE,
  serializePayload,
  toContentPayload
} from "@/utils/serverDraft";

export type ServerSaveStatus = "idle" | "saving" | "saved" | "error";

export interface UseServerDraftOptions {
  /** 编辑器表单：内容 payload 与脏判断都从这里取 */
  ruleForm: Ref<any>;
  /** 服务端草稿建号后的数字 id：新文章首次自动保存后写入，保存通道随之切到更新 */
  serverPostId: Ref<number | undefined>;
  /** 文章版本号（乐观锁基线），由 editor.vue 持有并在显式保存后推进 */
  postVersion: Ref<number>;
  /** 自动保存放行条件：表单加载完成、无续写与提交在途 */
  canAutosave: () => boolean;
  /** "继续编辑"分支把服务端草稿内容回填表单 */
  applyPayload: (payload: PostPayload) => void;
  /** 首次建号回调：编辑器把数字 id 回填表单，供后续更新与发布版本列表定位文章 */
  onDraftCreated?: (info: {
    postId: number;
    postSlug?: string;
    version?: number;
  }) => void | Promise<void>;
  /**
   * 记住的文章已作废（自动保存被服务端回"文章不存在"）后的回调：
   * 编辑器据此把表单与本地草稿记录里的文章 id 一并清掉
   */
  onDraftForgotten?: () => void | Promise<void>;
  /**
   * 自动保存被回"文章不存在"时，是否作废记住的 id 并当场重新建稿。编辑器只在路由
   * 还停在新增页时返回 true：编辑页的文章在别处被删除多半是有意的，不该由自动保存
   * 把内容另存成一篇新草稿，那里维持"失败·重试"交给作者处理
   */
  recreateOnPostGone?: () => boolean;
  /** 确认弹窗可注入，便于脱离 Element Plus 环境测试 */
  confirm?: typeof ElMessageBox.confirm;
}

/**
 * 服务端草稿：自动保存到 /post/draft 工作草稿区（不触碰文章行），
 * 与 useDraftHistory 的本地 IndexedDB 草稿互为补充——本地兜底断网，
 * 服务端草稿跨设备并在显式保存时被服务端清空。
 */
export function useServerDraft(options: UseServerDraftOptions) {
  const { ruleForm, serverPostId, postVersion } = options;
  const confirmBox = options.confirm ?? ElMessageBox.confirm;

  // 服务端最后承认过的内容（上次显式保存或上次自动保存）的序列化结果：
  // 自动保存的脏判断只跟它比
  const lastServerSerialized = ref(serializePayload(ruleForm.value));
  // 最近一次显式保存的内容：头部「有未发布的修改」标签以此为基准，
  // 自动保存不推进它，否则标签永远不亮
  const lastExplicitSerialized = ref(lastServerSerialized.value);

  // 服务端为工作草稿生成的文章行别名：预览链接要用行上的别名而不是表单里未保存的
  const serverPostSlug = ref("");
  const saveStatus = ref<ServerSaveStatus>("idle");
  const savedAt = ref<number | null>(null);

  const serverSavedAtText = computed(() =>
    savedAt.value
      ? new Date(savedAt.value).toLocaleTimeString("zh-CN", {
          hour: "2-digit",
          minute: "2-digit",
          second: "2-digit"
        })
      : ""
  );

  /** 从表单抽取九个内容字段，即服务端草稿接口的 payload 形态 */
  const buildPayload = (): PostPayload => toContentPayload(ruleForm.value);

  /** 相对服务端已承认内容是否有改动：自动保存是否真的发请求由它把关 */
  const hasServerDirty = computed(
    () => serializePayload(buildPayload()) !== lastServerSerialized.value
  );

  /** 相对最近一次显式保存是否有改动（新空文章不亮标签） */
  const hasUnpublishedChanges = computed(
    () =>
      !isPayloadEmpty(ruleForm.value) &&
      serializePayload(buildPayload()) !== lastExplicitSerialized.value
  );

  let inFlight: Promise<boolean> | null = null;

  /** 新文章首次落草稿：创建服务端草稿文章拿到 id，之后就地继续编辑 */
  const createServerDraft = async (payload: PostPayload) => {
    // 不跳转不重建，不打断输入，URL 要等下一次显式保存才同步
    const res = await createDraft(payload);
    if (res.code !== 200 || !res.payload?.postId) {
      throw new Error(res.message || "创建服务端草稿失败");
    }
    serverPostId.value = res.payload.postId;
    serverPostSlug.value = res.payload.postSlug || "";
    if (typeof res.payload.version === "number") {
      postVersion.value = res.payload.version;
    }
    // 编辑器在回调里把带着文章 id 的本地草稿立即落盘。等它写完再算保存结束：
    // 建号后到下一次防抖落盘之间刷新的话，恢复出来的草稿没有 id，继续写会再建一篇
    await options.onDraftCreated?.({
      postId: res.payload.postId,
      postSlug: res.payload.postSlug,
      version: res.payload.version
    });
    savedAt.value = Date.now();
  };

  /**
   * 就地更新服务端工作草稿。返回 "gone" 表示服务端明确回了"文章不存在"：
   * 记住的文章已被删除，这次没有保存
   */
  const updateServerDraft = async (
    postId: number,
    payload: PostPayload
  ): Promise<"saved" | "gone"> => {
    try {
      const res = await saveServerDraft(postId, payload, postVersion.value);
      if (res.code !== 200) {
        // 个别网关把错误包成 HTTP 200 返回，这时业务码在响应体里
        if (isPostGoneError(res)) return "gone";
        throw new Error(res.message || "保存服务端草稿失败");
      }
      savedAt.value =
        typeof res.payload?.savedAt === "number"
          ? res.payload.savedAt * 1000
          : Date.now();
      return "saved";
    } catch (e) {
      // http 封装把非 2xx 以 axios error 抛出。只有服务端明确回"文章不存在"才作废
      // 文章 id；网络错误、超时、冲突等照旧抛出去报失败，留着 id 等重试
      if (isPostGoneError(e)) return "gone";
      throw e;
    }
  };

  /** 记住的文章已作废：内存里的 id、别名与版本基线清掉，本地草稿记录里的 id 随回调清掉 */
  const forgetServerDraft = async () => {
    serverPostId.value = undefined;
    serverPostSlug.value = "";
    postVersion.value = 0;
    await options.onDraftForgotten?.();
  };

  const runSave = async (): Promise<boolean> => {
    if (!options.canAutosave()) return false;
    const payload = buildPayload();
    // 空表单不建草稿：还没有标题且正文过短的内容没有保存价值
    if (isPayloadEmpty(payload)) return false;
    const serialized = serializePayload(payload);
    // 内容与服务端已承认的一致时不重复保存
    if (serialized === lastServerSerialized.value) return false;

    saveStatus.value = "saving";
    try {
      if (serverPostId.value == null) {
        await createServerDraft(payload);
      } else if (
        (await updateServerDraft(serverPostId.value, payload)) === "gone"
      ) {
        // 文章已在别处被删除，记住的 id 作废。允许重新建稿时清掉后当场再建，
        // 不停在"失败·重试"；留到下一次自动保存的话，作者停手后就没有触发点了
        if (!options.recreateOnPostGone?.()) {
          throw new Error(POST_GONE_MESSAGE);
        }
        await forgetServerDraft();
        await createServerDraft(payload);
      }
      lastServerSerialized.value = serialized;
      saveStatus.value = "saved";
      return true;
    } catch (e) {
      console.warn("[server-draft] 自动保存失败", e);
      saveStatus.value = "error";
      return false;
    }
  };

  // 复用进行中的保存 promise：防抖触发与显式 flush 撞车时只发一次请求
  const guardedRun = () => {
    if (inFlight) return inFlight;
    inFlight = runSave().finally(() => {
      inFlight = null;
    });
    return inFlight;
  };

  // 改动后防抖 5s 自动保存；持续输入会不断重置防抖，最长 20s 强制落一次，
  // 与本地草稿防抖（2s/5s）同一模式
  const scheduleAutosave = useDebounceFn(
    () => {
      void guardedRun();
    },
    5000,
    { maxWait: 20000 }
  );

  /** 表单变更入口：调度一次防抖自动保存，是否真的保存由 canAutosave 与脏判断决定 */
  const markDirty = () => {
    scheduleAutosave();
  };

  /** 立即保存一次（预览前、路由离开前），可 await */
  const flush = () => guardedRun();

  /** 保存失败后手动重试 */
  const retry = () => {
    if (saveStatus.value !== "error") return;
    void guardedRun();
  };

  /**
   * 显式保存成功后调用：两个基线都对齐当前表单内容。
   * 服务端在显式保存时会清空工作草稿，这里同步重置脏状态，
   * 自动保存不会对相同内容再做一次无意义的保存
   */
  const markExplicitSaved = () => {
    const serialized = serializePayload(buildPayload());
    lastServerSerialized.value = serialized;
    lastExplicitSerialized.value = serialized;
  };

  /**
   * 进入已有文章后检查服务端工作草稿：存在则弹「继续编辑 / 丢弃修改」。
   * 继续时回填草稿内容并把自动保存基线对齐到草稿；
   * 丢弃时删除服务端草稿。返回草稿信息供调用方给本地草稿提示去重
   * （本地草稿早于服务端草稿的会被静默丢弃，避免连弹两个恢复提示）；
   * 无草稿返回 null
   */
  const checkServerDraft = async (
    postId: number
  ): Promise<ServerDraftInfo | null> => {
    if (!postId) return null;
    let info: ServerDraftInfo | null = null;
    try {
      const res = await getServerDraft(postId);
      if (res.code === 200 && res.payload?.payload) {
        info = res.payload;
      }
    } catch (e) {
      console.warn("[server-draft] 读取服务端草稿失败", e);
      return null;
    }
    if (!info) return null;

    const minutes = info.updateTime
      ? Math.max(1, Math.round((Date.now() - info.updateTime * 1000) / 60000))
      : 0;
    const timeText = minutes ? ` ${minutes} 分钟前` : "";
    // 文章当前版本比草稿基线新：草稿保存之后文章在别处被更新过，必须明确提醒
    const staleText =
      typeof info.postVersion === "number" &&
      typeof info.baseVersion === "number" &&
      info.postVersion > info.baseVersion
        ? "文章在你上次编辑后已被更新。"
        : "";
    try {
      await confirmBox(
        `检测到${timeText}未发布的修改，是否继续编辑？${staleText}「继续编辑」恢复这些修改，「丢弃修改」清除服务端草稿。`,
        "发现未发布的修改",
        {
          type: "info",
          confirmButtonText: "继续编辑",
          cancelButtonText: "丢弃修改",
          // 关闭（× / Esc）与"丢弃修改"必须区分：关闭只是这次不想处理，
          // 草稿要原样留着，下次进来再问；只有明确点了"丢弃修改"才删
          distinguishCancelAndClose: true
        }
      );
      options.applyPayload(info.payload);
      // 应用即视为服务端已承认的内容，自动保存不会立刻把相同内容再存一遍
      lastServerSerialized.value = serializePayload(info.payload);
    } catch (action) {
      if (action === "cancel") {
        try {
          await discardServerDraft(postId);
        } catch (e) {
          console.warn("[server-draft] 丢弃服务端草稿失败", e);
        }
        message("已丢弃未发布的修改", { type: "info" });
      }
      // action === "close"：保留草稿，本次不恢复
      return null;
    }
    return info;
  };

  return {
    serverPostSlug,
    saveStatus,
    savedAt,
    serverSavedAtText,
    hasServerDirty,
    hasUnpublishedChanges,
    buildPayload,
    markDirty,
    flush,
    retry,
    markExplicitSaved,
    checkServerDraft
  };
}
