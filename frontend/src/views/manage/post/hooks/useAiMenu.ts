import { ref, type Ref } from "vue";
import type { AIEditRequest } from "@/api/ai";
import { message } from "@/utils/message";
import { parseProofreadOutput, type ProofreadItem } from "@/utils/proofread";
import { detectCodeBlock } from "@/utils/codeBlock";
import { captureSelection } from "./editorSelection";

// 快捷指令标签：菜单输入框下方一键填充的常用指令，菜单组件与本 hook 共用同一份
export const aiQuickPromptTags = [
  "转为表格",
  "提炼核心要点",
  "生成 Mermaid 流程图",
  "为代码添加注释",
  "排查代码 Bug",
  "更口语化"
];

/**
 * Toolbar 上的 AI 助手下拉菜单：菜单数据、快捷指令、代码块助手与全文校对入口。
 * 菜单本体渲染在 AiToolbarMenu.vue 里，这里只负责状态与动作。
 */
export function useAiMenu(options: {
  editorRef: Ref<any>;
  ruleForm: Ref<any>;
  startAiStream: (
    req: AIEditRequest,
    options?: {
      label?: string;
      applyType?: "replace-selection" | "insert-cursor";
      selectionText?: string;
      selectionRange?: { from: number; to: number };
      onDelta?: (text: string) => void;
      onDone?: (fullText: string) => void;
    }
  ) => void;
  runContinue: () => void;
  openOutlineDialog: () => void;
  /** "自定义指令模板"菜单项：收起菜单后由外部打开模板弹窗 */
  onOpenTemplates: () => void;
  proofreadItems: Ref<ProofreadItem[]>;
  refreshDecorations: () => void;
}) {
  const { editorRef, ruleForm, proofreadItems } = options;

  // Toolbar 菜单项
  const aiMenuVisible = ref(false);
  const aiCustomPrompt = ref("");

  const aiMenuData = [
    { label: "✨ 智能润色", value: "polish" },
    { label: "✍️ 深度续写", value: "continue" },
    { label: "🔍 全文校对 (错别字/语病)", value: "proofread" },
    { label: "💡 提炼摘要", value: "summary" },
    { label: "📑 生成文章大纲", value: "outline" },
    { label: "⚡ 精简内容", value: "shorten" },
    { label: "📖 丰富扩写", value: "expand" },
    { label: "🎓 学术专业化", value: "academic" },
    { label: "☕ 口语平易化", value: "casual" },
    { label: "🌐 翻译为地道英文", value: "translate" }
  ];

  const aiCodeMenuData = [
    { label: "📝 为代码添加精细注释", value: "code_comment" },
    { label: "🐞 排查潜在 Bug 与并发安全", value: "code_bug" },
    { label: "⚡ 性能与可读性优化", value: "code_optimize" },
    { label: "🧪 自动生成单元测试", value: "code_test" },
    { label: "🔄 跨语言代码转换", value: "code_convert" },
    { label: "💡 深入解释核心逻辑", value: "code_explain" },
    { label: "🗺️ 生成 Mermaid 架构流程图", value: "mermaid" }
  ];

  const codeConvertVisible = ref(false);
  const targetConvertLang = ref("TypeScript");

  let pendingCodeBlockInfo: ReturnType<typeof detectCodeBlock> = null;
  let pendingCodeSel: ReturnType<typeof captureSelection> = null;

  // 快捷标签与输入框发送共用：先把提示词写回输入框状态，再立即发起请求
  function applyQuickPrompt(prompt: string) {
    aiCustomPrompt.value = prompt;
    runCustomSelectionPrompt();
  }

  function runCustomSelectionPrompt() {
    const prompt = aiCustomPrompt.value.trim();
    if (!prompt) return;
    aiMenuVisible.value = false;
    aiCustomPrompt.value = "";

    const sel = captureSelection(editorRef);
    const text = sel?.text || ruleForm.value.postContent;

    options.startAiStream(
      {
        task: "polish",
        selection: sel?.text,
        digest: ruleForm.value.postContent,
        instruction: prompt
      },
      {
        label: prompt.slice(0, 10),
        applyType: sel?.text ? "replace-selection" : "insert-cursor",
        selectionText: sel?.text,
        selectionRange: sel ? { from: sel.from, to: sel.to } : undefined
      }
    );
  }

  function onAiMenuClick(item: any) {
    aiMenuVisible.value = false;
    const value = item.value;

    if (value === "continue") {
      options.runContinue();
      return;
    }
    if (value === "outline") {
      options.openOutlineDialog();
      return;
    }
    if (value === "proofread") {
      options.startAiStream(
        {
          task: "proofread",
          digest: ruleForm.value.postContent
        },
        {
          label: "全文校对",
          onDone: fullText => {
            proofreadItems.value = parseProofreadOutput(fullText);
            options.refreshDecorations();
            if (proofreadItems.value.length > 0) {
              message(
                `全文校对完成，发现 ${proofreadItems.value.length} 处待优化建议，已在正文中以波浪线高亮标出`,
                { type: "info" }
              );
            } else {
              message("全文校对完成，未发现明显语病或错别字！", { type: "success" });
            }
          }
        }
      );
      return;
    }

    const sel = captureSelection(editorRef);
    const text = sel?.text || ruleForm.value.postContent;

    options.startAiStream(
      {
        task: "polish",
        selection: sel?.text,
        digest: ruleForm.value.postContent,
        mode: value
      },
      {
        label: item.label,
        applyType: sel?.text ? "replace-selection" : "insert-cursor",
        selectionText: sel?.text,
        selectionRange: sel ? { from: sel.from, to: sel.to } : undefined
      }
    );
  }

  function onAiCodeMenuClick(item: any) {
    aiMenuVisible.value = false;
    const sel = captureSelection(editorRef);
    const view = editorRef.value?.getEditorView?.();
    const doc = view?.state?.doc?.toString() || ruleForm.value.postContent;
    const from = sel ? sel.from : 0;
    const to = sel ? sel.to : doc.length;
    const codeInfo = detectCodeBlock(doc, from, to);

    if (item.value === "code_convert") {
      pendingCodeBlockInfo = codeInfo;
      pendingCodeSel = sel;
      codeConvertVisible.value = true;
      return;
    }

    const isBlock = !!codeInfo;
    const code = codeInfo?.code || sel?.text || ruleForm.value.postContent;

    options.startAiStream(
      {
        task: "polish",
        mode: item.value,
        selection: code,
        digest: ruleForm.value.postContent
      },
      {
        label: item.label,
        applyType: "replace-selection",
        selectionText: isBlock ? codeInfo.fullBlock : sel?.text,
        selectionRange: isBlock
          ? { from: codeInfo.from, to: codeInfo.to }
          : sel
          ? { from: sel.from, to: sel.to }
          : undefined
      }
    );
  }

  function confirmCodeConvert() {
    codeConvertVisible.value = false;
    const sel = pendingCodeSel || captureSelection(editorRef);
    const view = editorRef.value?.getEditorView?.();
    const doc = view?.state?.doc?.toString() || ruleForm.value.postContent;
    const from = sel ? sel.from : 0;
    const to = sel ? sel.to : doc.length;
    const codeInfo = pendingCodeBlockInfo || detectCodeBlock(doc, from, to);
    pendingCodeBlockInfo = null;
    pendingCodeSel = null;

    const isBlock = !!codeInfo;
    const code = codeInfo?.code || sel?.text || ruleForm.value.postContent;

    options.startAiStream(
      {
        task: "polish",
        mode: "code_convert",
        selection: code,
        digest: ruleForm.value.postContent,
        instruction: `将上述代码转换为 ${targetConvertLang.value} 语言实现`
      },
      {
        label: `转为 ${targetConvertLang.value}`,
        applyType: "replace-selection",
        selectionText: isBlock ? codeInfo.fullBlock : sel?.text,
        selectionRange: isBlock
          ? { from: codeInfo.from, to: codeInfo.to }
          : sel
          ? { from: sel.from, to: sel.to }
          : undefined
      }
    );
  }

  // "自定义指令模板"菜单项：先收起菜单，再交由外部打开模板弹窗
  function openTplDialog() {
    aiMenuVisible.value = false;
    options.onOpenTemplates();
  }

  return {
    aiMenuVisible,
    aiCustomPrompt,
    aiQuickPromptTags,
    aiMenuData,
    aiCodeMenuData,
    applyQuickPrompt,
    runCustomSelectionPrompt,
    onAiMenuClick,
    onAiCodeMenuClick,
    confirmCodeConvert,
    openTplDialog,
    codeConvertVisible,
    targetConvertLang
  };
}
