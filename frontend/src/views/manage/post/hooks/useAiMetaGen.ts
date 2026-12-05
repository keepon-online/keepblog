import { ref, type Ref } from "vue";
import { streamAIEdit, type AIEditRequest } from "@/api/ai";
import { message } from "@/utils/message";
import { parseCandidateLines } from "@/utils/candidates";

/**
 * AI 元数据生成：标题候选、标签候选与摘要提炼。
 *
 * 三个任务共用同一套流式管线：onDelta 只累积文本，onDone 先复位加载态再交给
 * 各任务自己的结果处理并刷新配额，onError 只复位加载态。
 */
export function useAiMetaGen(options: {
  ruleForm: Ref<any>;
  aiModelChoice: Ref<string>;
  refreshAIStatus: () => Promise<void>;
}) {
  const { ruleForm, aiModelChoice } = options;

  // 三个生成任务共用的流式管线，完成后先复位加载态，再由 onDone 处理累积文本
  const runMetaGenStream = (
    req: AIEditRequest,
    loading: Ref<boolean>,
    onDone: (acc: string) => void
  ) => {
    let acc = "";
    streamAIEdit(req, {
      onDelta: d => (acc += d),
      onDone: () => {
        loading.value = false;
        onDone(acc);
      },
      onError: () => {
        loading.value = false;
      }
    });
  };

  // 标题生成
  const titlePopoverVisible = ref(false);
  const aiTitleLoading = ref(false);
  const aiTitleCandidates = ref<string[]>([]);

  function generateTitle() {
    if (!ruleForm.value.postContent.trim()) {
      message("请先输入正文内容，以便 AI 准确提炼标题", { type: "warning" });
      return;
    }
    aiTitleLoading.value = true;
    aiTitleCandidates.value = [];

    runMetaGenStream(
      {
        task: "title",
        digest: ruleForm.value.postContent,
        model: aiModelChoice.value === "default" ? undefined : aiModelChoice.value
      },
      aiTitleLoading,
      acc => {
        aiTitleCandidates.value = parseCandidateLines(acc, 5);
        options.refreshAIStatus();
      }
    );
  }

  function applyTitle(t: string) {
    ruleForm.value.title = t;
    titlePopoverVisible.value = false;
    message("已应用标题", { type: "success" });
  }

  // 标签生成
  const tagsPopoverVisible = ref(false);
  const aiTagsLoading = ref(false);
  const aiTagCandidates = ref<string[]>([]);

  function generateTags() {
    if (!ruleForm.value.postContent.trim()) {
      message("请先输入正文内容", { type: "warning" });
      return;
    }
    aiTagsLoading.value = true;
    aiTagCandidates.value = [];

    runMetaGenStream(
      {
        task: "tags",
        digest: ruleForm.value.postContent,
        title: ruleForm.value.title,
        model: aiModelChoice.value === "default" ? undefined : aiModelChoice.value
      },
      aiTagsLoading,
      acc => {
        aiTagCandidates.value = parseCandidateLines(acc, 8);
        options.refreshAIStatus();
      }
    );
  }

  function applyTag(t: string) {
    if (!ruleForm.value.tags.includes(t)) {
      ruleForm.value.tags.push(t);
    }
  }

  // 摘要提炼
  const aiSummaryLoading = ref(false);

  function generateSummary() {
    if (!ruleForm.value.postContent.trim()) {
      message("请先输入正文内容", { type: "warning" });
      return;
    }
    aiSummaryLoading.value = true;

    runMetaGenStream(
      {
        task: "summary",
        digest: ruleForm.value.postContent,
        model: aiModelChoice.value === "default" ? undefined : aiModelChoice.value
      },
      aiSummaryLoading,
      acc => {
        if (acc.trim()) ruleForm.value.summary = acc.trim();
        options.refreshAIStatus();
      }
    );
  }

  return {
    titlePopoverVisible,
    aiTitleLoading,
    aiTitleCandidates,
    generateTitle,
    applyTitle,
    tagsPopoverVisible,
    aiTagsLoading,
    aiTagCandidates,
    generateTags,
    applyTag,
    aiSummaryLoading,
    generateSummary
  };
}
