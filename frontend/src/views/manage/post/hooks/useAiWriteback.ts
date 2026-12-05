import type { Ref } from "vue";
import { ElMessageBox } from "element-plus";
import { message } from "@/utils/message";
import { resolveApplyRange, type DocRange } from "@/utils/textRange";
import { captureSelection } from "./editorSelection";

/**
 * AI 结果抽屉回写正文：应用回原选区、插入其下方或复制到剪贴板。
 * 回写前先校验请求时记录的选区快照在当前文档里是否仍然有效，避免生成期间
 * 文档变动导致内容写错位置；无法定位时引导作者改为在光标处插入。
 */
export function useAiWriteback(options: {
  editorRef: Ref<any>;
  ruleForm: Ref<any>;
  aiOriginalSelection: Ref<string>;
  aiSelRange: Ref<{ from: number; to: number } | null>;
  aiResultText: Ref<string>;
  aiDrawerVisible: Ref<boolean>;
  /** 返回 false 表示正文暂时不能改写（AI 续写进行中） */
  canWrite: () => boolean;
}) {
  const {
    editorRef,
    ruleForm,
    aiOriginalSelection,
    aiSelRange,
    aiResultText,
    aiDrawerVisible,
    canWrite
  } = options;

  // 把抽屉结果定位到当前文档：无选区时取光标处，有选区时先校验快照是否仍然有效
  function resolveApplyTarget(
    view,
    sel: ReturnType<typeof captureSelection>
  ): DocRange | null {
    if (!aiOriginalSelection.value) {
      const cursor = sel?.to ?? view.state.doc.length;
      return { from: cursor, to: cursor };
    }

    const target = resolveApplyRange(
      view.state.doc.toString(),
      aiSelRange.value,
      aiOriginalSelection.value
    );
    if (target.kind === "exact") return target;
    if (target.kind === "relocated") {
      message("原选区的位置已变动，已按原文内容重新定位", { type: "info" });
      return target;
    }

    ElMessageBox.confirm(
      "原文在生成期间已被修改，无法定位到原来的选区。是否改为在光标处插入？",
      "无法定位原选区",
      {
        confirmButtonText: "在光标处插入",
        cancelButtonText: "取消",
        type: "warning"
      }
    )
      .then(() => {
        const cursor = captureSelection(editorRef)?.to ?? view.state.doc.length;
        const text = aiResultText.value;
        view.dispatch({
          changes: { from: cursor, insert: text },
          selection: { anchor: cursor + text.length },
          scrollIntoView: true
        });
        ruleForm.value.postContent = view.state.doc.toString();
        aiDrawerVisible.value = false;
        message("已在光标处插入生成内容", { type: "success" });
      })
      .catch(() => {});
    return null;
  }

  // 应用抽屉结果回写选区
  function applyAIResult() {
    const view = editorRef.value?.getEditorView?.();
    if (!view || !aiResultText.value || !canWrite()) return;

    const target = resolveApplyTarget(view, captureSelection(editorRef));
    if (!target) return;

    view.dispatch({
      changes: { from: target.from, to: target.to, insert: aiResultText.value },
      selection: { anchor: target.from + aiResultText.value.length },
      scrollIntoView: true
    });

    ruleForm.value.postContent = view.state.doc.toString();
    aiDrawerVisible.value = false;
    message("已应用 AI 内容至选区", { type: "success" });
  }

  function insertBelowAIResult() {
    const view = editorRef.value?.getEditorView?.();
    if (!view || !aiResultText.value || !canWrite()) return;

    const target = resolveApplyTarget(view, captureSelection(editorRef));
    if (!target) return;
    const insertText = "\n\n" + aiResultText.value;

    view.dispatch({
      changes: { from: target.to, insert: insertText },
      selection: { anchor: target.to + insertText.length },
      scrollIntoView: true
    });

    ruleForm.value.postContent = view.state.doc.toString();
    aiDrawerVisible.value = false;
    message("已在下方插入生成内容", { type: "success" });
  }

  function copyAIResult() {
    if (!aiResultText.value) return;
    navigator.clipboard.writeText(aiResultText.value);
    message("已复制到剪贴板", { type: "success" });
  }

  return { resolveApplyTarget, applyAIResult, insertBelowAIResult, copyAIResult };
}
