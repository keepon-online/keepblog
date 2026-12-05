import { ref, type Ref } from "vue";
import { RangeSetBuilder, StateEffect, StateField } from "@codemirror/state";
import { Decoration, type DecorationSet, EditorView } from "@codemirror/view";
import type { ProofreadItem } from "@/utils/proofread";
import { message } from "@/utils/message";
import { findAll, pickNonOverlapping, type DocRange } from "@/utils/textRange";

const PROOFREAD_MARK_SELECTOR =
  ".cm-proofread-typo, .cm-proofread-grammar, .cm-proofread-style";

export interface ProofreadLocation {
  item: ProofreadItem;
  from: number;
  to: number;
}

export const setProofreadEffect = StateEffect.define<ProofreadLocation[]>();
export const clearProofreadEffect = StateEffect.define<void>();

export const proofreadStateField = StateField.define<DecorationSet>({
  create() {
    return Decoration.none;
  },
  update(underlines, tr) {
    underlines = underlines.map(tr.changes);

    for (const effect of tr.effects) {
      if (effect.is(clearProofreadEffect)) {
        return Decoration.none;
      }
      if (effect.is(setProofreadEffect)) {
        const locations = effect.value;
        const builder = new RangeSetBuilder<Decoration>();

        // 必须按起始位置升序排序
        const sorted = [...locations].sort((a, b) => a.from - b.from);

        for (const loc of sorted) {
          if (loc.from >= loc.to || loc.to > tr.newDoc.length) continue;
          if (loc.item.status && loc.item.status !== "pending") continue;

          let className = "cm-proofread-typo";
          if (loc.item.type.includes("语法") || loc.item.type.includes("语病") || loc.item.type.includes("标点")) {
            className = "cm-proofread-grammar";
          } else if (loc.item.type.includes("风格") || loc.item.type.includes("表达") || loc.item.type.includes("冗余")) {
            className = "cm-proofread-style";
          }

          const mark = Decoration.mark({
            class: className,
            attributes: {
              "data-proofread-id": loc.item.id,
              "data-proofread-original": loc.item.original,
              "data-proofread-suggestion": loc.item.suggestion,
              "data-proofread-reason": loc.item.reason || "",
              "data-proofread-type": loc.item.type
            }
          });

          builder.add(loc.from, loc.to, mark);
        }

        return builder.finish();
      }
    }

    return underlines;
  },
  provide: f => EditorView.decorations.from(f)
});

export function useProofreadHighlight(
  editorRef: Ref<any>,
  proofreadItems: Ref<ProofreadItem[]>,
  onContentUpdated?: (newContent: string) => void,
  options?: {
    /** 返回 true 表示正文正被 AI 流式写入，此时拒绝改写正文 */
    isLocked?: () => boolean;
  }
) {
  const hoverCardVisible = ref(false);
  const hoverCardItem = ref<ProofreadItem | null>(null);
  const hoverCardPos = ref({ top: 0, left: 0 });
  const activeLocation = ref<ProofreadLocation | null>(null);

  const isLocked = () => {
    if (!options?.isLocked?.()) return false;
    message("AI 续写进行中，请先停止或等待完成", { type: "warning" });
    return true;
  };

  // 在文档中检索所有待处理校对项的位置。同一处原文可能出现多次，全部标出；
  // 两条建议覆盖同一段文字时只保留先到的那条（装饰区间不允许重叠）。
  const computeLocations = (docText: string, items: ProofreadItem[]): ProofreadLocation[] => {
    const pendingItems = items.filter(i => !i.status || i.status === "pending");
    const candidates: ProofreadLocation[] = [];

    for (const item of pendingItems) {
      if (!item.original) continue;
      for (const range of findAll(docText, item.original)) {
        candidates.push({ item, from: range.from, to: range.to });
      }
    }

    return pickNonOverlapping(candidates);
  };

  // 刷新波浪线高亮；正文里已经找不到的待处理项顺带标记为未匹配
  const refreshDecorations = () => {
    const view = editorRef.value?.getEditorView?.();
    if (!view) return;

    const docText = view.state.doc.toString();
    const locations = computeLocations(docText, proofreadItems.value);
    const locatedIds = new Set(locations.map(loc => loc.item.id));

    for (const item of proofreadItems.value) {
      if ((!item.status || item.status === "pending") && !locatedIds.has(item.id)) {
        item.status = "not_found";
      }
    }

    view.dispatch({
      effects: setProofreadEffect.of(locations)
    });
  };

  // 清除所有高亮
  const clearDecorations = () => {
    const view = editorRef.value?.getEditorView?.();
    if (!view) return;
    view.dispatch({
      effects: clearProofreadEffect.of()
    });
    hoverCardVisible.value = false;
  };

  // 定位某一项到编辑器视口中央
  const locateProofreadItem = (item: ProofreadItem) => {
    const view = editorRef.value?.getEditorView?.();
    if (!view) return;

    const docText = view.state.doc.toString();
    const index = docText.indexOf(item.original);
    if (index === -1) {
      message(`在正文中未找到「${item.original}」，可能已被修改`, {
        type: "warning"
      });
      item.status = "not_found";
      return;
    }

    const from = index;
    const to = index + item.original.length;
    view.dispatch({
      selection: { anchor: from, head: to },
      scrollIntoView: true
    });

    const coords = view.coordsAtPos(from);
    if (coords) {
      showHoverCard(item, {
        top: coords.bottom + 8,
        left: Math.max(10, coords.left - 40)
      }, { item, from, to });
    }

    const lineNo = docText.slice(0, from).split("\n").length;
    message(`已在正文第 ${lineNo} 行定位并聚焦`, { type: "info" });
  };

  // 采纳单个修改。悬停卡片上点采纳时替换被点击的那一处（区间里仍是原文才有效），
  // 从抽屉清单点采纳时取第一处；同一原文多处出现时，全部替换完才算已采纳。
  const applyProofreadItem = (item: ProofreadItem) => {
    const view = editorRef.value?.getEditorView?.();
    if (!view || isLocked()) return;

    const docText = view.state.doc.toString();
    const active = activeLocation.value;
    const target =
      active && active.item === item && docText.slice(active.from, active.to) === item.original
        ? active
        : findAll(docText, item.original)[0];
    if (!target) {
      message(`在正文中未找到「${item.original}」，无法采纳`, {
        type: "warning"
      });
      item.status = "not_found";
      hoverCardVisible.value = false;
      return;
    }

    view.dispatch({
      changes: { from: target.from, to: target.to, insert: item.suggestion },
      selection: { anchor: target.from + item.suggestion.length },
      scrollIntoView: true
    });

    const stillPresent = view.state.doc.toString().includes(item.original);
    item.status = stillPresent ? "pending" : "applied";
    hoverCardVisible.value = false;

    const newContent = view.state.doc.toString();
    onContentUpdated?.(newContent);

    message(
      stillPresent
        ? `已采纳一处：「${item.original}」→「${item.suggestion}」，正文里还有相同原文待处理`
        : `已采纳：「${item.original}」→「${item.suggestion}」`,
      { type: "success" }
    );

    refreshDecorations();
  };

  // 忽略单个修改
  const ignoreProofreadItem = (item: ProofreadItem) => {
    item.status = "ignored";
    hoverCardVisible.value = false;
    refreshDecorations();
  };

  // 一键采纳全部待处理项。同一段文字可能被两条建议同时覆盖：先剔除重叠区间，
  // 再倒序合并成一次提交，避免从后往前替换时前面的位置失效或撞出重叠变更。
  const applyAllProofreadItems = () => {
    const view = editorRef.value?.getEditorView?.();
    if (!view || isLocked()) return;

    const pending = proofreadItems.value.filter(i => i.status === "pending" || !i.status);
    if (pending.length === 0) return;

    const docText = view.state.doc.toString();
    const candidates: (DocRange & { item: ProofreadItem; insert: string })[] = [];

    for (const item of pending) {
      if (!item.original) continue;
      for (const range of findAll(docText, item.original)) {
        candidates.push({ ...range, item, insert: item.suggestion });
      }
    }

    const locatedItems = new Set(candidates.map(c => c.item.id));
    for (const item of pending) {
      if (!locatedItems.has(item.id)) item.status = "not_found";
    }

    const replacements = pickNonOverlapping(candidates).reverse();
    if (replacements.length === 0) {
      message("未在正文中找到可采纳的内容", { type: "warning" });
      return;
    }

    view.dispatch({
      changes: replacements.map(r => ({
        from: r.from,
        to: r.to,
        insert: r.insert
      })),
      scrollIntoView: true
    });

    for (const item of pending) {
      if (locatedItems.has(item.id)) item.status = "applied";
    }

    const newContent = view.state.doc.toString();
    onContentUpdated?.(newContent);

    message(`已成功一键采纳 ${replacements.length} 处修改`, {
      type: "success"
    });

    clearDecorations();
  };

  // 鼠标悬停在波浪线上：同一处原文出现多次时，定位到鼠标所在的那一处
  const onProofreadMouseOver = (event: MouseEvent, view: EditorView) => {
    const target = event.target as HTMLElement | null;
    const markEl = target?.closest(PROOFREAD_MARK_SELECTOR) as HTMLElement | null;
    if (!markEl) return;

    const id = markEl.getAttribute("data-proofread-id");
    const item = proofreadItems.value.find(i => i.id === id);
    if (!item || (item.status && item.status !== "pending")) return;

    const docText = view.state.doc.toString();
    let located: ProofreadLocation | null = null;
    for (const range of findAll(docText, item.original)) {
      // 取区间内部一点对应的 DOM，看是不是落在被悬停的这个标记元素里
      const dom = view.domAtPos(range.from + Math.min(1, range.to - range.from - 1));
      const el =
        dom.node.nodeType === Node.TEXT_NODE
          ? dom.node.parentElement
          : (dom.node as HTMLElement);
      if (el?.closest(PROOFREAD_MARK_SELECTOR) === markEl) {
        located = { item, from: range.from, to: range.to };
        break;
      }
    }

    const rect = markEl.getBoundingClientRect();
    showHoverCard(
      item,
      { top: rect.bottom + 6, left: Math.max(10, rect.left - 20) },
      located ?? undefined
    );
  };

  const showHoverCard = (
    item: ProofreadItem,
    pos: { top: number; left: number },
    loc?: ProofreadLocation
  ) => {
    hoverCardItem.value = item;
    hoverCardPos.value = pos;
    activeLocation.value = loc || null;
    hoverCardVisible.value = true;
  };

  const hideHoverCard = () => {
    hoverCardVisible.value = false;
  };

  return {
    hoverCardVisible,
    hoverCardItem,
    hoverCardPos,
    activeLocation,
    refreshDecorations,
    clearDecorations,
    locateProofreadItem,
    applyProofreadItem,
    ignoreProofreadItem,
    applyAllProofreadItems,
    onProofreadMouseOver,
    showHoverCard,
    hideHoverCard
  };
}
