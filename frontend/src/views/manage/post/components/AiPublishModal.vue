<template>
  <el-dialog
    :model-value="visible"
    title="✨ AI 发文助手与质量体检中心"
    width="740px"
    append-to-body
    class="ai-publish-dialog"
    :before-close="handleClose"
  >
    <el-tabs v-model="activeTab" class="publish-tabs">
      <!-- 选项卡 1：AI 元数据智能提炼 -->
      <el-tab-pane label="AI 智能提炼 (Copilot)" name="copilot">
        <div class="copilot-tab-body">
          <el-alert
            type="info"
            :closable="false"
            show-icon
            title="基于全文深度提炼推荐标题、精炼摘要与精准匹配标签，确认后可一键注入文章表单。"
            style="margin-bottom: 16px"
          />

          <!-- 1. 推荐标题 -->
          <div class="copilot-section">
            <div class="copilot-section-header">
              <span class="copilot-section-title">
                <el-icon class="mr-4px text-primary"><CollectionTag /></el-icon>
                推荐候选标题
              </span>
              <el-button
                link
                type="primary"
                size="small"
                :loading="copilotTitleLoading"
                @click="regenTitle"
              >
                换一批
              </el-button>
            </div>
            <div class="copilot-title-list">
              <el-radio-group v-model="chosenTitle" class="copilot-radio-group">
                <el-radio
                  v-for="(t, idx) in titleCandidates"
                  :key="idx"
                  :label="t"
                  class="copilot-title-radio"
                >
                  {{ t }}
                </el-radio>
                <el-radio
                  v-if="currentTitle"
                  :label="currentTitle"
                  class="copilot-title-radio text-gray-500"
                >
                  保持当前标题：{{ currentTitle }}
                </el-radio>
              </el-radio-group>
            </div>
          </div>

          <!-- 2. 文章摘要 -->
          <div class="copilot-section">
            <div class="copilot-section-header">
              <span class="copilot-section-title">
                <el-icon class="mr-4px text-primary"><Tickets /></el-icon>
                精炼核心摘要
              </span>
              <el-button
                link
                type="primary"
                size="small"
                :loading="copilotSummaryLoading"
                @click="regenSummary"
              >
                重新提炼
              </el-button>
            </div>
            <el-input
              v-model="summaryText"
              type="textarea"
              :rows="3"
              maxlength="500"
              show-word-limit
              placeholder="AI 正在生成摘要…"
            />
          </div>

          <!-- 3. 标签匹配与建议 -->
          <div class="copilot-section">
            <div class="copilot-section-header">
              <span class="copilot-section-title">
                <el-icon class="mr-4px text-primary"><PriceTag /></el-icon>
                智能标签匹配 (比对系统已有标签库)
              </span>
              <el-button
                link
                type="primary"
                size="small"
                :loading="copilotTagsLoading"
                @click="regenTags"
              >
                重新建议
              </el-button>
            </div>

            <!-- 命中已有标签 -->
            <div v-if="matchedTags.length > 0" class="copilot-tag-subgroup">
              <div class="subgroup-label">命中系统已有标签（建议勾选复用）：</div>
              <div class="copilot-tags-wrap">
                <el-check-tag
                  v-for="t in matchedTags"
                  :key="t"
                  :checked="selectedTags.includes(t)"
                  class="copilot-tag-item matched"
                  @change="toggleTag(t)"
                >
                  <el-icon class="mr-2px"><Check /></el-icon>
                  {{ t }}
                </el-check-tag>
              </div>
            </div>

            <!-- 推荐新建的标签 -->
            <div v-if="newTags.length > 0" class="copilot-tag-subgroup">
              <div class="subgroup-label">推荐新建标签：</div>
              <div class="copilot-tags-wrap">
                <el-check-tag
                  v-for="t in newTags"
                  :key="t"
                  :checked="selectedTags.includes(t)"
                  class="copilot-tag-item new-tag"
                  @change="toggleTag(t)"
                >
                  + {{ t }}
                </el-check-tag>
              </div>
            </div>
          </div>
        </div>
      </el-tab-pane>

      <!-- 选项卡 2：SEO 与发文质量体检 -->
      <el-tab-pane label="发文质量与 SEO 体检" name="checklist">
        <div class="checklist-tab-body">
          <!-- 总体健康度卡片 -->
          <div class="score-card" :class="scoreClass">
            <div class="score-left">
              <div class="score-num">{{ healthScore }}</div>
              <div class="score-desc">
                <div class="score-title">发文综合健康度</div>
                <div class="score-subtitle">{{ scoreLabel }}</div>
              </div>
            </div>
            <div class="score-meta">
              <span>全文共约 {{ wordCount }} 字</span>
              <span>· 预估阅读时间约 {{ readMinutes }} 分钟</span>
            </div>
          </div>

          <!-- 各项指标列表 -->
          <div class="check-items-list">
            <!-- 标题体检 -->
            <div class="check-item">
              <el-icon :class="titleCheck.iconClass"><component :is="titleCheck.icon" /></el-icon>
              <div class="check-content">
                <div class="check-title">文章标题 ({{ currentTitle.length }} 字符)</div>
                <div class="check-hint">{{ titleCheck.hint }}</div>
              </div>
            </div>

            <!-- 标题 SERP 展示长度体检 -->
            <div class="check-item">
              <el-icon :class="serpCheck.iconClass"><component :is="serpCheck.icon" /></el-icon>
              <div class="check-content">
                <div class="check-title">标题搜索结果展示 (约 {{ serpWeight }} CJK 等效字符)</div>
                <div class="check-hint">{{ serpCheck.hint }}</div>
              </div>
            </div>

            <!-- 摘要体检 -->
            <div class="check-item">
              <el-icon :class="summaryCheck.iconClass"><component :is="summaryCheck.icon" /></el-icon>
              <div class="check-content">
                <div class="check-title">文章摘要 ({{ (summaryText || currentSummary).length }} 字符)</div>
                <div class="check-hint">{{ summaryCheck.hint }}</div>
              </div>
            </div>

            <!-- 文章别名体检 -->
            <div class="check-item">
              <el-icon :class="slugCheck.iconClass"><component :is="slugCheck.icon" /></el-icon>
              <div class="check-content">
                <div class="check-title">文章别名 (URL)</div>
                <div class="check-hint">{{ slugCheck.hint }}</div>
              </div>
            </div>

            <!-- 分类与标签体检 -->
            <div class="check-item">
              <el-icon :class="taxonomyCheck.iconClass"><component :is="taxonomyCheck.icon" /></el-icon>
              <div class="check-content">
                <div class="check-title">分类与标签</div>
                <div class="check-hint">{{ taxonomyCheck.hint }}</div>
              </div>
            </div>

            <!-- 封面体检 -->
            <div class="check-item">
              <el-icon :class="coverCheck.iconClass"><component :is="coverCheck.icon" /></el-icon>
              <div class="check-content">
                <div class="check-title">文章封面配置</div>
                <div class="check-hint">{{ coverCheck.hint }}</div>
              </div>
            </div>

            <!-- 图片 alt 体检 -->
            <div class="check-item">
              <el-icon :class="imagesAltCheck.iconClass"><component :is="imagesAltCheck.icon" /></el-icon>
              <div class="check-content">
                <div class="check-title">图片 alt 描述</div>
                <div class="check-hint">{{ imagesAltCheck.hint }}</div>
              </div>
            </div>

            <!-- 标题层级体检 -->
            <div class="check-item">
              <el-icon :class="headingJumpCheck.iconClass"><component :is="headingJumpCheck.icon" /></el-icon>
              <div class="check-content">
                <div class="check-title">标题层级结构</div>
                <div class="check-hint">{{ headingJumpCheck.hint }}</div>
              </div>
            </div>

            <!-- 站内链接体检 -->
            <div class="check-item">
              <el-icon :class="internalLinkCheck.iconClass"><component :is="internalLinkCheck.icon" /></el-icon>
              <div class="check-content">
                <div class="check-title">站内链接 ({{ internalLinkCount }} 个)</div>
                <div class="check-hint">{{ internalLinkCheck.hint }}</div>
              </div>
            </div>

            <!-- 外部链接提示 -->
            <div class="check-item">
              <el-icon :class="externalLinkCheck.iconClass"><component :is="externalLinkCheck.icon" /></el-icon>
              <div class="check-content">
                <div class="check-title">外部链接 ({{ externalLinkCount }} 个)</div>
                <div class="check-hint">{{ externalLinkCheck.hint }}</div>
              </div>
            </div>

            <!-- 代码块语法高亮体检 -->
            <div class="check-item">
              <el-icon :class="codeBlockCheck.iconClass"><component :is="codeBlockCheck.icon" /></el-icon>
              <div class="check-content">
                <div class="check-title">代码块语法高亮检查</div>
                <div class="check-hint">{{ codeBlockCheck.hint }}</div>
              </div>
            </div>
          </div>
        </div>
      </el-tab-pane>
    </el-tabs>

    <template #footer>
      <div class="publish-dialog-foot">
        <div class="foot-tip text-xs text-gray-400">
          已选：标题 {{ chosenTitle ? '✓' : '-' }} · 摘要 {{ summaryText ? '✓' : '-' }} · 标签 ({{ selectedTags.length }})
        </div>
        <div class="foot-actions">
          <el-button @click="handleClose">取消</el-button>
          <el-button
            type="primary"
            plain
            :disabled="!chosenTitle && !summaryText && selectedTags.length === 0"
            @click="applyToFormOnly"
          >
            仅应用到表单
          </el-button>
          <el-button
            type="primary"
            :loading="submitLoading"
            @click="applyAndPublish"
          >
            应用并立即提交
          </el-button>
        </div>
      </div>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { ref, computed, watch } from "vue";
import {
  CollectionTag,
  Tickets,
  PriceTag,
  Check,
  CircleCheckFilled,
  WarningFilled,
  CircleCloseFilled,
  InfoFilled
} from "@element-plus/icons-vue";
import { streamAIEdit } from "@/api/ai";
import { message } from "@/utils/message";
import {
  cjkWeightedLength,
  computePublishHealthScore,
  countExternalLinks,
  countInternalLinks,
  runPublishChecks,
  type CheckItemResult,
  type CheckLevel
} from "@/utils/publishCheck";

const props = defineProps<{
  visible: boolean;
  currentTitle: string;
  currentSummary: string;
  currentTags: string[];
  currentCategoryId?: number | string;
  currentCover?: string;
  /** 文章别名，空串表示交给服务端自动生成 */
  currentSlug?: string;
  postContent: string;
  systemTags: any[];
  submitLoading?: boolean;
  /** AI 是否开启；关闭时跳过 Copilot 的 AI 请求，体检页签不受影响 */
  aiEnabled?: boolean;
}>();

const emit = defineEmits<{
  (e: "update:visible", val: boolean): void;
  (
    e: "apply",
    payload: {
      title: string;
      summary: string;
      tags: string[];
      publishImmediately: boolean;
    }
  ): void;
}>();

const activeTab = ref("copilot");
const chosenTitle = ref("");
const summaryText = ref("");
const selectedTags = ref<string[]>([]);
const matchedTags = ref<string[]>([]);
const newTags = ref<string[]>([]);
const titleCandidates = ref<string[]>([]);

const copilotTitleLoading = ref(false);
const copilotSummaryLoading = ref(false);
const copilotTagsLoading = ref(false);

let abortTitle: (() => void) | null = null;
let abortSummary: (() => void) | null = null;
let abortTags: (() => void) | null = null;

watch(
  () => props.visible,
  val => {
    if (val) {
      chosenTitle.value = props.currentTitle || "";
      summaryText.value = props.currentSummary || "";
      selectedTags.value = [...(props.currentTags || [])];
      matchedTags.value = [];
      newTags.value = [];
      titleCandidates.value = [];

      // AI 未开启时（例如只想用体检页签）不发 AI 请求，避免无意义的失败提示
      if (props.aiEnabled !== false) {
        regenTitle();
        regenSummary();
        regenTags();
      }
    } else {
      stopAll();
    }
  }
);

const stopAll = () => {
  abortTitle?.();
  abortSummary?.();
  abortTags?.();
  copilotTitleLoading.value = false;
  copilotSummaryLoading.value = false;
  copilotTagsLoading.value = false;
};

const handleClose = () => {
  stopAll();
  emit("update:visible", false);
};

const regenTitle = () => {
  if (!props.postContent) return;
  copilotTitleLoading.value = true;
  titleCandidates.value = [];
  let acc = "";
  abortTitle = streamAIEdit(
    { task: "title", digest: props.postContent },
    {
      onDelta: t => (acc += t),
      onDone: () => {
        copilotTitleLoading.value = false;
        const candidates = acc
          .split("\n")
          .map(x => x.replace(/^[-*\d.、\s]+/, "").trim())
          .filter(Boolean)
          .slice(0, 4);
        titleCandidates.value = candidates;
        if (!chosenTitle.value && candidates.length > 0) {
          chosenTitle.value = candidates[0];
        }
      },
      onError: err => {
        copilotTitleLoading.value = false;
        message(err || "标题提炼失败", { type: "error" });
      }
    }
  );
};

const regenSummary = () => {
  if (!props.postContent) return;
  copilotSummaryLoading.value = true;
  let acc = "";
  abortSummary = streamAIEdit(
    { task: "summary", digest: props.postContent },
    {
      onDelta: t => (acc += t),
      onDone: () => {
        copilotSummaryLoading.value = false;
        if (acc.trim()) {
          summaryText.value = acc.trim();
        }
      },
      onError: err => {
        copilotSummaryLoading.value = false;
        message(err || "摘要提炼失败", { type: "error" });
      }
    }
  );
};

const regenTags = () => {
  if (!props.postContent) return;
  copilotTagsLoading.value = true;
  matchedTags.value = [];
  newTags.value = [];
  let acc = "";
  abortTags = streamAIEdit(
    {
      task: "tags",
      digest: props.postContent,
      title: chosenTitle.value || props.currentTitle
    },
    {
      onDelta: t => (acc += t),
      onDone: () => {
        copilotTagsLoading.value = false;
        const recTags = acc
          .split("\n")
          .map(x => x.replace(/^[-*\d.、\s]+/, "").trim())
          .filter(Boolean)
          .slice(0, 8);

        const systemTagNames: string[] = (props.systemTags || []).map(
          (t: any) => t.tagName || ""
        );

        const matched: string[] = [];
        const created: string[] = [];

        recTags.forEach(tag => {
          const found = systemTagNames.find(
            st => st.toLowerCase() === tag.toLowerCase()
          );
          if (found) {
            if (!matched.includes(found)) matched.push(found);
            if (!selectedTags.value.includes(found)) {
              selectedTags.value.push(found);
            }
          } else {
            if (!created.includes(tag)) created.push(tag);
          }
        });

        matchedTags.value = matched;
        newTags.value = created;
      },
      onError: err => {
        copilotTagsLoading.value = false;
        message(err || "标签建议生成失败", { type: "error" });
      }
    }
  );
};

const toggleTag = (t: string) => {
  const idx = selectedTags.value.indexOf(t);
  if (idx > -1) {
    selectedTags.value.splice(idx, 1);
  } else {
    selectedTags.value.push(t);
  }
};

// ==================== SEO & 质量体检计算 ====================
// 规则项全部收敛到 utils/publishCheck.ts 纯函数里，组件只负责把 level 映射成图标
const wordCount = computed(() => (props.postContent || "").replace(/\s+/g, "").length);
const readMinutes = computed(() => Math.max(1, Math.ceil(wordCount.value / 350)));

const unlabeledCodeBlockCount = computed(() => {
  const matches = (props.postContent || "").match(/```[ \t]*\r?\n/g);
  return matches ? matches.length : 0;
});

// level → 图标与 Tailwind 配色，与原有绿色/橙色/红色体系保持一致
const LEVEL_ICONS: Record<CheckLevel, any> = {
  ok: CircleCheckFilled,
  info: InfoFilled,
  warn: WarningFilled,
  error: CircleCloseFilled
};
const LEVEL_CLASSES: Record<CheckLevel, string> = {
  ok: "text-green-500",
  info: "text-blue-500",
  warn: "text-orange-500",
  error: "text-red-500"
};

function toIcon(result: CheckItemResult) {
  return {
    icon: LEVEL_ICONS[result.level],
    iconClass: LEVEL_CLASSES[result.level],
    hint: result.hint
  };
}

// 纯规则检查（标题/摘要/别名/图片 alt/标题层级/内外链），随表单与正文实时重算
const publishChecks = computed(() =>
  runPublishChecks({
    title: props.currentTitle || "",
    summary: summaryText.value || props.currentSummary || "",
    slug: props.currentSlug || "",
    content: props.postContent || ""
  })
);

const serpWeight = computed(() =>
  Math.round(cjkWeightedLength(props.currentTitle || ""))
);

const titleCheck = computed(() => toIcon(publishChecks.value.title));
const serpCheck = computed(() => toIcon(publishChecks.value.titleSerp));
const summaryCheck = computed(() => toIcon(publishChecks.value.summary));
const slugCheck = computed(() => toIcon(publishChecks.value.slug));
const imagesAltCheck = computed(() => toIcon(publishChecks.value.imagesAlt));
const headingJumpCheck = computed(() => toIcon(publishChecks.value.headingJump));
const internalLinkCheck = computed(() => toIcon(publishChecks.value.internalLinks));
const externalLinkCheck = computed(() => toIcon(publishChecks.value.externalLinks));
const internalLinkCount = computed(() => countInternalLinks(props.postContent || ""));
const externalLinkCount = computed(() => countExternalLinks(props.postContent || ""));

// 分类与标签的完备度单独留出 level，供综合健康度加权
const taxonomyLevel = computed<CheckLevel>(() => {
  const hasCat = !!props.currentCategoryId;
  const tagLen = selectedTags.value.length || props.currentTags?.length || 0;
  return hasCat && tagLen > 0 ? "ok" : "warn";
});

const taxonomyCheck = computed(() => {
  const hasCat = !!props.currentCategoryId;
  const tagLen = (selectedTags.value.length || props.currentTags?.length || 0);
  if (!hasCat && tagLen === 0) {
    return toIcon({ level: "warn", hint: "未设置分类与标签，文章将难以被分类聚合归档" });
  }
  if (!hasCat) {
    return toIcon({ level: "warn", hint: "未设置文章分类，建议为其指定一个主分类" });
  }
  if (tagLen === 0) {
    return toIcon({ level: "warn", hint: "未设置标签，建议选择 1~4 个技术关键词" });
  }
  return toIcon({ level: "ok", hint: "分类与标签完备，文章归档结构清晰" });
});

const coverCheck = computed(() => {
  if (props.currentCover) {
    return toIcon({ level: "ok", hint: "已配置高清特色封面图片" });
  }
  return toIcon({
    level: "info",
    hint: "未配置图片封面，前台将以动态星空流星效果展示（符合预期）"
  });
});

const codeBlockCheck = computed(() => {
  const count = unlabeledCodeBlockCount.value;
  if (count > 0) {
    return toIcon({
      level: "warn",
      hint: "检测到 " + count + " 处未声明语言的代码块 (```)，建议指定语言 (如 ```go) 以获得精准语法高亮"
    });
  }
  return toIcon({ level: "ok", hint: "所有代码块均已明确声明语法高亮语言" });
});

// 综合健康度：权重分摊在 utils/publishCheck.ts，纯规则项纳入后仍是满分 100
const healthScore = computed(() =>
  computePublishHealthScore({
    checks: publishChecks.value,
    taxonomyLevel: taxonomyLevel.value,
    coverConfigured: !!props.currentCover,
    wordCount: wordCount.value,
    unlabeledCodeBlocks: unlabeledCodeBlockCount.value
  })
);

const scoreClass = computed(() => {
  if (healthScore.value >= 90) return "score-perfect";
  if (healthScore.value >= 75) return "score-good";
  return "score-warning";
});

const scoreLabel = computed(() => {
  if (healthScore.value >= 90) return "极佳 · 符合高标准技术出版规范";
  if (healthScore.value >= 75) return "良好 · 建议参考体检建议优化";
  return "待完善 · 建议参考体检建议逐项优化";
});

const applyToFormOnly = () => {
  emit("apply", {
    title: chosenTitle.value || props.currentTitle,
    summary: summaryText.value || props.currentSummary,
    tags: Array.from(new Set([...props.currentTags, ...selectedTags.value])),
    publishImmediately: false
  });
  handleClose();
};

const applyAndPublish = () => {
  emit("apply", {
    title: chosenTitle.value || props.currentTitle,
    summary: summaryText.value || props.currentSummary,
    tags: Array.from(new Set([...props.currentTags, ...selectedTags.value])),
    publishImmediately: true
  });
  handleClose();
};
</script>

<style scoped lang="scss">
.publish-tabs {
  :deep(.el-tabs__header) {
    margin-bottom: 16px;
  }
}

.copilot-tab-body {
  display: flex;
  flex-direction: column;
  gap: 16px;
  max-height: 480px;
  overflow-y: auto;
  padding-right: 6px;
}

.copilot-section {
  background: var(--el-fill-color-lighter);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 8px;
  padding: 12px 14px;

  .copilot-section-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 8px;

    .copilot-section-title {
      font-size: 13px;
      font-weight: 600;
      color: var(--el-text-color-primary);
      display: flex;
      align-items: center;
    }
  }

  .copilot-radio-group {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
    width: 100%;

    .copilot-title-radio {
      margin-right: 0;
      white-space: normal;
      height: auto;
      line-height: 1.4;
      padding: 6px 8px;
      border-radius: 6px;
      width: 100%;

      &:hover {
        background: var(--el-fill-color);
      }
    }
  }

  .copilot-tag-subgroup {
    margin-top: 10px;

    .subgroup-label {
      font-size: 11px;
      color: var(--el-text-color-secondary);
      margin-bottom: 6px;
    }

    .copilot-tags-wrap {
      display: flex;
      flex-wrap: wrap;
      gap: 6px;

      .copilot-tag-item {
        font-size: 12px;
        padding: 3px 10px;
        border-radius: 4px;
      }
    }
  }
}

.checklist-tab-body {
  display: flex;
  flex-direction: column;
  gap: 16px;
  max-height: 480px;
  overflow-y: auto;
  padding-right: 6px;

  .score-card {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 16px 20px;
    border-radius: 8px;
    background: var(--el-fill-color-light);
    border: 1px solid var(--el-border-color-lighter);

    &.score-perfect {
      background: linear-gradient(135deg, rgba(34, 197, 94, 0.1), rgba(16, 185, 129, 0.05));
      border-color: rgba(34, 197, 94, 0.3);

      .score-num {
        color: #16a34a;
      }
    }

    &.score-good {
      background: linear-gradient(135deg, rgba(59, 130, 246, 0.1), rgba(37, 99, 235, 0.05));
      border-color: rgba(59, 130, 246, 0.3);

      .score-num {
        color: #2563eb;
      }
    }

    &.score-warning {
      background: linear-gradient(135deg, rgba(245, 158, 11, 0.1), rgba(217, 119, 6, 0.05));
      border-color: rgba(245, 158, 11, 0.3);

      .score-num {
        color: #d97706;
      }
    }

    .score-left {
      display: flex;
      align-items: center;
      gap: 16px;

      .score-num {
        font-size: 38px;
        font-weight: 800;
        line-height: 1;
      }

      .score-title {
        font-size: 14px;
        font-weight: 600;
        color: var(--el-text-color-primary);
      }

      .score-subtitle {
        font-size: 12px;
        color: var(--el-text-color-secondary);
        margin-top: 2px;
      }
    }

    .score-meta {
      font-size: 12px;
      color: var(--el-text-color-secondary);
    }
  }

  .check-items-list {
    display: flex;
    flex-direction: column;
    gap: 10px;

    .check-item {
      display: flex;
      align-items: flex-start;
      gap: 12px;
      padding: 12px 14px;
      border-radius: 6px;
      background: var(--el-fill-color-blank);
      border: 1px solid var(--el-border-color-lighter);

      .el-icon {
        font-size: 18px;
        margin-top: 2px;
      }

      .check-title {
        font-size: 13px;
        font-weight: 600;
        color: var(--el-text-color-primary);
      }

      .check-hint {
        font-size: 12px;
        color: var(--el-text-color-secondary);
        margin-top: 2px;
      }
    }
  }
}

.publish-dialog-foot {
  display: flex;
  justify-content: space-between;
  align-items: center;

  .foot-actions {
    display: flex;
    gap: 10px;
  }
}
</style>
