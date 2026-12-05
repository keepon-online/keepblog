import { ref, type Ref } from "vue";
import { Annotation, EditorState } from "@codemirror/state";
import { streamAIEdit } from "@/api/ai";
import { message } from "@/utils/message";

/**
 * Tab 智能续写：在光标处流式插入 AI 续写内容，完成后支持一键撤销与重试。
 *
 * 续写期间编辑器被事务过滤锁锁定，editor.vue 把 inlineStreamLock 放进 config()
 * 的扩展列表（位置不变），与本 hook 共享同一把锁和事务标记。
 */
export function useInlineContinue(options: {
  editorRef: Ref<any>;
  ruleForm: Ref<any>;
  aiQuotaExhausted: Ref<boolean>;
  aiModelChoice: Ref<string>;
  /** 续写正常完成后刷新配额状态 */
  onDone: () => void;
}) {
  const { editorRef, ruleForm, aiQuotaExhausted, aiModelChoice } = options;

  // 续写流式插入的事务标记与编辑锁：续写进行中只放行带标记的事务，其余改动
  // 文档的操作一律拦截。插入点是裸偏移量，期间一旦有别的编辑就会错位写到别处。
  const inlineChange = Annotation.define<boolean>();
  let inlineStreamLocked = false;

  // 续写状态
  const inlineStreaming = ref(false);
  const inlineDoneTip = ref("");
  const inlineReasoning = ref("");
  const inlineUndoable = ref(false);
  let inlineAbort: (() => void) | null = null;
  let inlineInsertedRange: { from: number; to: number } | null = null;
  // 实际写入的续写文本，撤销前用它确认这段内容没被手动改过
  let inlineInsertedText = "";

  // 事务过滤扩展：导出给 editor.vue 的 config()，须摆在扩展列表原来的位置
  const inlineStreamLock = {
    type: "inlineStreamLock",
    extension: EditorState.transactionFilter.of(tr => {
      if (!tr.docChanged || !inlineStreamLocked || tr.annotation(inlineChange)) {
        return tr;
      }
      // 续写期间作者继续输入：视为停止续写，这一次按键被吞掉，之后恢复编辑
      setTimeout(stopInline, 0);
      return [];
    })
  };

  function runContinue() {
    if (aiQuotaExhausted.value) {
      message("今日 AI 调用配额已用完", { type: "warning" });
      return;
    }
    // Tab 幽灵胶囊与 AI 菜单可能连点：已在续写时不重复发起第二条流
    if (inlineStreaming.value) return;
    const view = editorRef.value?.getEditorView?.();
    if (!view) return;

    const sel = view.state.selection.main;
    const insertPos = sel.head;
    const beforeText = view.state.sliceDoc(0, insertPos);
    const afterText = view.state.sliceDoc(insertPos);

    inlineStreaming.value = true;
    inlineDoneTip.value = "";
    inlineReasoning.value = "";
    inlineUndoable.value = false;
    inlineInsertedRange = { from: insertPos, to: insertPos };
    inlineInsertedText = "";
    inlineStreamLocked = true;

    let currentEnd = insertPos;

    inlineAbort = streamAIEdit(
      {
        task: "continue",
        before: beforeText,
        after: afterText,
        title: ruleForm.value.title,
        series: ruleForm.value.series,
        model: aiModelChoice.value === "default" ? undefined : aiModelChoice.value
      },
      {
        onDelta: delta => {
          view.dispatch({
            changes: { from: currentEnd, insert: delta },
            selection: { anchor: currentEnd + delta.length },
            scrollIntoView: true,
            annotations: inlineChange.of(true)
          });
          currentEnd += delta.length;
          inlineInsertedText += delta;
          if (inlineInsertedRange) inlineInsertedRange.to = currentEnd;
        },
        onReasoning: r => {
          inlineReasoning.value += r;
        },
        onDone: () => {
          finishInline("AI 续写完成");
          options.onDone();
        },
        onError: err => {
          finishInline("续写失败");
          message(err || "续写中断", { type: "error" });
        }
      }
    );
  }

  function stopInline() {
    inlineAbort?.();
    // 手动停止时已写入的部分保留，同样可以一键撤销
    finishInline("已停止续写");
  }

  // 收尾：解锁编辑器、同步表单，有内容写入才允许撤销
  function finishInline(tip: string) {
    inlineAbort = null;
    inlineStreamLocked = false;
    inlineStreaming.value = false;
    inlineDoneTip.value = tip;
    const view = editorRef.value?.getEditorView?.();
    if (view) ruleForm.value.postContent = view.state.doc.toString();
    inlineUndoable.value = !!inlineInsertedRange && inlineInsertedText.length > 0;
  }

  function undoInline() {
    const view = editorRef.value?.getEditorView?.();
    if (!view || !inlineInsertedRange) return;
    const { from, to } = inlineInsertedRange;

    // 续写结束后作者可能又动过这段内容：与写入时不一致就不自动删除
    if (view.state.sliceDoc(from, to) !== inlineInsertedText) {
      message("续写内容已被手动修改，无法自动撤销，请手动处理", {
        type: "warning"
      });
      inlineUndoable.value = false;
      return;
    }

    view.dispatch({
      changes: { from, to, insert: "" },
      selection: { anchor: from }
    });
    ruleForm.value.postContent = view.state.doc.toString();
    inlineUndoable.value = false;
    inlineDoneTip.value = "已撤销续写内容";
  }

  function retryInline() {
    undoInline();
    runContinue();
  }

  return {
    inlineStreaming,
    inlineDoneTip,
    inlineReasoning,
    inlineUndoable,
    inlineStreamLock,
    runContinue,
    stopInline,
    undoInline,
    retryInline
  };
}
