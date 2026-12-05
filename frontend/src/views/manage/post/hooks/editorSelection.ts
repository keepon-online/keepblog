import type { EditorView } from "@codemirror/view";
import type { Ref } from "vue";

/** 从编辑器当前选区抓到的快照：位置 + 原文，供各 AI 动作发起请求前记录 */
export interface EditorSelection {
  view: EditorView;
  from: number;
  to: number;
  text: string;
}

/**
 * 抓取编辑器当前选区：各 AI 动作发起请求前都要先记下"改的是哪一段"。
 * 取不到编辑器实例或选区时返回 null，由调用方降级处理。
 */
export function captureSelection(editorRef: Ref<any>): EditorSelection | null {
  const view = editorRef.value?.getEditorView?.();
  const sel = view?.state?.selection?.main;
  if (!view || !sel) return null;
  return {
    view,
    from: sel.from,
    to: sel.to,
    text: view.state.sliceDoc(sel.from, sel.to)
  };
}
