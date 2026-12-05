<template>
  <div
    class="editor-container"
    :class="{ 'focus-mode': focusMode }"
    @keydown.esc.exact="handleEscKey"
  >
    <el-card class="editor-card">
      <template #header>
        <div class="card-header">
          <span class="card-title">{{ isEdit ? "编辑文章" : "新增文章" }}</span>
          <div class="header-actions">
            <el-button @click="router.go(-1)">取消</el-button>
            <!-- 仅未上线的文章（新建/草稿）提供存草稿入口：已上线的文章存草稿等于把它下线 -->
            <el-button
              v-if="showQuickSaveDraft"
              :loading="saveDraftLoading"
              title="保存为后台草稿，不会改变文章的公开状态"
              @click="handleSaveAsDraft"
            >
              保存草稿
            </el-button>
            <el-button
              :loading="previewLoading"
              title="保存当前内容后，在新标签页打开带预览令牌的公开链接"
              @click="handlePreview"
            >
              <el-icon class="mr-2px"><View /></el-icon>
              预览
            </el-button>
            <el-button
              type="primary"
              :loading="saveLoading"
              @click="submitForm(ruleFormRef)"
            >
              {{ submitLabel }}
            </el-button>
            <el-dropdown trigger="click" @command="handleHeaderCommand">
              <el-button title="导入导出、专注模式等更多操作">
                更多
                <el-icon class="el-icon--right"><ArrowDown /></el-icon>
              </el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item command="import">
                    导入 .md
                  </el-dropdown-item>
                  <el-dropdown-item command="export">
                    导出 .md
                  </el-dropdown-item>
                  <el-dropdown-item command="focus">
                    {{ focusMode ? "退出专注" : "专注模式" }}
                  </el-dropdown-item>
                  <el-dropdown-item command="history">
                    草稿时光机
                  </el-dropdown-item>
                  <template v-if="aiEnabled">
                    <el-dropdown-item command="outline" divided>
                      ✨ 生成大纲
                    </el-dropdown-item>
                    <el-dropdown-item command="publish-check">
                      发文体检与 AI 助手
                    </el-dropdown-item>
                  </template>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </div>
        </div>
      </template>

      <el-form
        ref="ruleFormRef"
        :model="ruleForm"
        :rules="rules"
        label-position="top"
        class="editor-form"
        status-icon
      >
        <el-row :gutter="20">
          <el-col v-bind="mainColProps">
            <el-form-item label="文章标题" prop="title">
              <el-input
                v-model="ruleForm.title"
                placeholder="请输入文章标题"
                clearable
                maxlength="200"
                show-word-limit
              >
                <template #append>
                  <el-popover
                    v-if="aiEnabled"
                    v-model:visible="titlePopoverVisible"
                    placement="bottom"
                    width="320"
                    trigger="click"
                  >
                    <div class="ai-title-pop">
                      <div v-if="aiTitleLoading" class="ai-title-tip">
                        正在生成候选标题…
                      </div>
                      <template v-else>
                        <div
                          v-for="t in aiTitleCandidates"
                          :key="t"
                          class="ai-title-item"
                          @click="applyTitle(t)"
                        >
                          {{ t }}
                        </div>
                        <div v-if="!aiTitleCandidates.length" class="ai-title-tip">
                          点击右侧 ✨ 按钮生成
                        </div>
                      </template>
                    </div>
                    <template #reference>
                      <el-button
                        :loading="aiTitleLoading"
                        title="AI 生成推荐标题"
                        @click="generateTitle"
                      >
                        ✨
                      </el-button>
                    </template>
                  </el-popover>
                </template>
              </el-input>
            </el-form-item>

            <el-form-item label="文章正文" prop="postContent">
              <!-- 空白页灵感启动台 -->
              <div
                v-if="aiEnabled && !ruleForm.postContent.trim() && showOutlineInspiration"
                class="ai-outline-banner"
              >
                <div class="banner-left">
                  <span class="banner-badge">✨ 灵感启动台</span>
                  <span class="banner-text">
                    文章正文尚为空白？输入一个主题，让 AI 协助梳理严谨的多级技术大纲与写作要点
                  </span>
                </div>
                <div class="banner-right">
                  <el-button
                    size="small"
                    type="primary"
                    @click="openOutlineDialog"
                  >
                    生成文章大纲
                  </el-button>
                  <el-button
                    size="small"
                    text
                    title="收起引导"
                    @click="showOutlineInspiration = false"
                  >
                    <el-icon><Close /></el-icon>
                  </el-button>
                </div>
              </div>

              <!-- 续写光标流式插入状态条 -->
              <div
                v-if="aiEnabled && (inlineStreaming || inlineDoneTip)"
                class="ai-inline-bar"
                :class="{ 'is-streaming': inlineStreaming }"
              >
                <template v-if="inlineStreaming">
                  <span class="ai-inline-dot"></span>
                  <span class="ai-inline-label">AI 续写中…</span>
                  <span
                    v-if="inlineReasoning"
                    class="ai-inline-reasoning"
                    :title="inlineReasoning"
                  >
                    {{ inlineReasoning }}
                  </span>
                  <span class="ai-inline-actions">
                    <el-button size="small" type="danger" plain @click="stopInline">
                      停止
                    </el-button>
                  </span>
                </template>
                <template v-else>
                  <span class="ai-inline-label">{{ inlineDoneTip }}</span>
                  <span class="ai-inline-actions">
                    <el-button
                      v-if="inlineUndoable"
                      size="small"
                      @click="undoInline"
                    >
                      撤销
                    </el-button>
                    <el-button
                      v-if="inlineUndoable"
                      size="small"
                      type="primary"
                      plain
                      @click="retryInline"
                    >
                      重试
                    </el-button>
                  </span>
                </template>
              </div>

              <!-- 编辑器主体 -->
              <div class="editor-wrap-relative">
                <MdEditor
                  ref="editorRef"
                  v-model="ruleForm.postContent"
                  :toolbars="toolbars"
                  :floating-toolbars="aiEnabled ? floatingToolbars : []"
                  language="zh-CN"
                  :preview="true"
                  :sync-scroll="true"
                  code-theme="atom"
                  :style="editorStyle"
                  class="markdown-editor"
                  @onHtmlChanged="onHtmlChanged"
                  @onGetCatalog="onGetCatalog"
                  @onUploadImg="onUploadImg"
                  @onSave="handleSaveDraft"
                  @input="handleEditorInput"
                >
                  <template #defToolbars>
                    <!-- 索引 0：主工具栏的 AI 菜单 -->
                    <AiToolbarMenu
                      v-if="aiEnabled"
                      :visible="aiMenuVisible"
                      v-model:custom-prompt="aiCustomPrompt"
                      :text-menu="aiMenuData"
                      :code-menu="aiCodeMenuData"
                      :model-options="aiModelOptions"
                      :current-model="aiModelChoice"
                      :quota-exhausted="aiQuotaExhausted"
                      :quota-text="aiQuotaText"
                      @update:visible="(v: boolean) => (aiMenuVisible = v)"
                      @select="onAiMenuClick"
                      @select-code="onAiCodeMenuClick"
                      @update:current-model="setAIModel"
                      @send="applyQuickPrompt"
                      @open-templates="openTplDialog"
                    />
                    <!-- 索引 1：选中浮层里的 AI 菜单，展开状态与主工具栏相互独立 -->
                    <AiToolbarMenu
                      v-if="aiEnabled"
                      :visible="floatingAiMenuVisible"
                      v-model:custom-prompt="aiCustomPrompt"
                      :text-menu="aiMenuData"
                      :code-menu="aiCodeMenuData"
                      :model-options="aiModelOptions"
                      :current-model="aiModelChoice"
                      :quota-exhausted="aiQuotaExhausted"
                      :quota-text="aiQuotaText"
                      @update:visible="(v: boolean) => (floatingAiMenuVisible = v)"
                      @select="closeFloatingAiMenuThen(onAiMenuClick)"
                      @select-code="closeFloatingAiMenuThen(onAiCodeMenuClick)"
                      @update:current-model="setAIModel"
                      @send="closeFloatingAiMenuThen(applyQuickPrompt)"
                      @open-templates="closeFloatingAiMenuThen(openTplDialog)"
                    />
                  </template>
                </MdEditor>

                <!-- 浮动 Tab 智能续写幽灵胶囊 -->
                <div
                  v-if="ghostTipVisible"
                  class="ghost-tip-capsule"
                  :style="{ top: `${ghostTipPos.top}px`, left: `${ghostTipPos.left}px` }"
                  @click="runContinue"
                >
                  <span class="ghost-sparkle">✨</span>
                  <span class="ghost-text">按 <kbd>Tab</kbd> 让 AI 智能续写</span>
                </div>
              </div>

              <div class="form-tip">
                支持 Markdown 语法格式 · 键入 <code>/</code> 快速唤起命令菜单 · 按 <code>⌘K</code> 快速发起 AI 创作
                <span v-if="draftSavedAtText" class="draft-indicator">
                  · 草稿自动保存于 {{ draftSavedAtText }}
                </span>
                <el-button
                  link
                  type="primary"
                  size="small"
                  class="ml-2"
                  @click="openHistoryModal"
                >
                  查看历史快照
                </el-button>
              </div>
            </el-form-item>
          </el-col>

          <!-- 右栏元数据面板 -->
          <el-col v-if="!focusMode" :xs="24" :sm="24" :md="8" :lg="6">
            <el-form-item label="文章分类" prop="categoryId">
              <el-select
                v-model="ruleForm.categoryId"
                clearable
                filterable
                placeholder="请选择分类"
                style="width: 100%"
              >
                <el-option
                  v-for="item in categories"
                  :key="item.categoryId"
                  :label="item.categoryName"
                  :value="item.categoryId"
                />
              </el-select>
            </el-form-item>

            <el-form-item label="文章标签" prop="tags">
              <el-select
                v-model="ruleForm.tags"
                style="width: 100%"
                multiple
                filterable
                allow-create
                default-first-option
                :reserve-keyword="false"
                placeholder="选择或创建文章标签"
              >
                <el-option
                  v-for="item in tags"
                  :key="item.tagId"
                  :label="item.tagName"
                  :value="item.tagName"
                />
              </el-select>
              <div v-if="aiEnabled" class="form-tip">
                <el-popover
                  v-model:visible="tagsPopoverVisible"
                  placement="bottom"
                  width="300"
                  trigger="click"
                >
                  <div class="ai-title-pop">
                    <div v-if="aiTagsLoading" class="ai-title-tip">
                      正在分析正文生成标签建议…
                    </div>
                    <template v-else>
                      <div
                        v-for="t in aiTagCandidates"
                        :key="t"
                        class="ai-title-item"
                        @click="applyTag(t)"
                      >
                        {{ t }}
                      </div>
                      <div v-if="!aiTagCandidates.length" class="ai-title-tip">
                        点击右侧 ✨ 按钮生成
                      </div>
                    </template>
                  </div>
                  <template #reference>
                    <el-button
                      link
                      type="primary"
                      size="small"
                      :loading="aiTagsLoading"
                      @click="generateTags"
                    >
                      ✨ AI 建议标签
                    </el-button>
                  </template>
                </el-popover>
              </div>
            </el-form-item>

            <el-form-item label="文章摘要" prop="summary">
              <el-input
                v-model="ruleForm.summary"
                type="textarea"
                :rows="4"
                placeholder="请输入文章摘要，或使用 AI 发文助手一键提炼"
                maxlength="500"
                show-word-limit
              />
              <div v-if="aiEnabled" class="form-tip">
                <el-button
                  link
                  type="primary"
                  size="small"
                  :loading="aiSummaryLoading"
                  @click="generateSummary"
                >
                  ✨ AI 提炼摘要
                </el-button>
              </div>
            </el-form-item>

            <!-- 文章别名（URL slug）：留空由服务端按 hashids 生成，填写则走后端唯一性校验 -->
            <el-form-item label="文章别名（URL）" prop="postSlug">
              <div class="form-tip slug-preview">
                公开链接：/post/{{ ruleForm.postSlug || "（保存时自动生成）" }}
              </div>
              <el-input
                v-model="ruleForm.postSlug"
                placeholder="留空自动生成，如 go-concurrency-101"
                clearable
                maxlength="80"
              >
                <template #append>
                  <el-button title="按标题拼音生成别名" @click="handleGenSlug">
                    由标题生成
                  </el-button>
                </template>
              </el-input>
              <div v-if="slugChanged" class="form-tip slug-changed-tip">
                修改后旧链接将失效
              </div>
            </el-form-item>

            <!-- 文章封面管理器模块 -->
            <el-form-item label="文章封面" class="cover-form-item">
              <CoverManager
                v-model="ruleForm.coverImage"
                @open-tech-cover="techCoverVisible = true"
              />
              <div class="form-tip">
                支持上传、外链、壁纸库或 AI 极客技术封面；留空启用动态星空流星效果
              </div>
            </el-form-item>

            <el-row :gutter="20">
              <el-col :xs="24" :span="24">
                <el-form-item label="发布时间">
                  <el-switch
                    v-model="scheduleEnabled"
                    active-text="定时发布"
                    inactive-text="立即"
                    style="margin-bottom: 8px"
                  />
                  <el-date-picker
                    v-if="scheduleEnabled"
                    v-model="scheduleTime"
                    type="datetime"
                    placeholder="选择上线时间"
                    format="YYYY-MM-DD HH:mm"
                    value-format="X"
                    :clearable="false"
                    style="width: 100%"
                  />
                  <div v-if="scheduleEnabled" class="form-tip">
                    保存后进入定时状态，到所选时间才对访客可见
                  </div>
                  <div v-else class="form-tip">
                    「公开」保存后立即对访客可见，「草稿」仅后台可见
                  </div>
                </el-form-item>
              </el-col>

              <el-col :xs="24" :span="24">
                <el-form-item label="文章系列">
                  <el-input
                    v-model="ruleForm.series"
                    placeholder="选填，如：Go 并发编程核心原理"
                    clearable
                    maxlength="50"
                  />
                  <div class="form-tip">
                    同名系列的文章会在正文下方生成连载导航
                  </div>
                </el-form-item>
              </el-col>

              <el-col :xs="24" :span="24">
                <el-form-item label="文章状态" prop="status">
                  <el-radio-group
                    v-model="ruleForm.status"
                    class="radio-group-block"
                  >
                    <el-radio :label="1" border>公开</el-radio>
                    <el-radio :label="0" border>草稿</el-radio>
                  </el-radio-group>
                </el-form-item>
              </el-col>

              <el-col :xs="24" :span="24">
                <el-form-item label="文章类型" prop="type">
                  <el-radio-group
                    v-model="ruleForm.type"
                    class="radio-group-block"
                  >
                    <el-radio :label="1" border>原创</el-radio>
                    <el-radio :label="0" border>转载</el-radio>
                  </el-radio-group>
                </el-form-item>
              </el-col>
            </el-row>
          </el-col>
        </el-row>
      </el-form>
    </el-card>

    <!-- 隐藏的本地 Markdown 文件上传 input -->
    <input
      ref="mdFileInputRef"
      type="file"
      accept=".md,.markdown"
      style="display: none"
      @change="handleImportMdFile"
    />

    <!-- AI 结果流式抽屉组件 -->
    <AiResultDrawer
      v-model:visible="aiDrawerVisible"
      v-model:result-text="aiResultText"
      :last-request="aiLastRequest"
      :task-label="aiTaskLabel"
      :streaming="aiStreaming"
      :error="aiError"
      :reasoning-text="aiReasoningText"
      :meta="aiMeta"
      :quota-text="aiQuotaText"
      :history="aiHistory"
      :history-idx="aiHistoryIdx"
      :original-selection="aiOriginalSelection"
      :apply-type="aiApplyType"
      :proofread-items="proofreadItems"
      :pending-proofread-count="pendingProofreadCount"
      :applied-proofread-count="appliedProofreadCount"
      @close="aiDrawerVisible = false"
      @apply-result="applyAIResult"
      @insert-below="insertBelowAIResult"
      @copy-result="copyAIResult"
      @regen="regenAI"
      @stop="stopAI"
      @refine="refineAI"
      @nav-history="aiNavHistory"
      @select-history="selectHistoryIndex"
      @apply-proofread="applyProofreadItem"
      @ignore-proofread="ignoreProofreadItem"
      @locate-proofread="locateProofreadItem"
      @apply-all-proofread="applyAllProofreadItems"
    />

    <!-- 就地校对悬浮卡片 -->
    <ProofreadHoverCard
      :visible="hoverCardVisible"
      :item="hoverCardItem"
      :position="hoverCardPos"
      @apply="applyProofreadItem"
      @ignore="ignoreProofreadItem"
      @close="hideHoverCard"
    />

    <!-- 快速命令 Slash 菜单 -->
    <SlashCommand
      :visible="slashCommandVisible"
      :position="slashCommandPos"
      :filter-text="slashFilterText"
      @select="handleSelectSlashCommand"
      @close="slashCommandVisible = false"
    />

    <!-- Cmd+K 浮动 AI 指令中心 -->
    <AiFloatingBar
      :visible="floatingAiBarVisible"
      :has-selection="!!floatingAiSelection"
      :selection-length="floatingAiSelection.length"
      :models="aiModelOptions"
      :current-model="aiModelChoice"
      @update:current-model="setAIModel"
      @submit="handleFloatingAiSubmit"
      @close="floatingAiBarVisible = false"
    />

    <!-- 草稿时光机快照对比弹窗 -->
    <DraftHistoryModal
      v-model:visible="historyModalVisible"
      :revisions="revisionHistory"
      :current-content="ruleForm.postContent"
      @restore="restoreRevision"
      @delete="deleteRevision"
      @clear-all="clearAllRevisions"
    />

    <!-- AI 指令模板管理弹窗 -->
    <AiTemplateModal v-model:visible="aiTplVisible" />

    <!-- AI 多级大纲生成器弹窗 -->
    <AiOutlineModal
      v-model:visible="outlineDialogVisible"
      :initial-topic="ruleForm.title"
      :ai-model-choice="aiModelChoice"
      :ai-quota-exhausted="aiQuotaExhausted"
      @apply="handleApplyOutline"
    />

    <!-- AI 极客技术封面工作台 -->
    <TechCoverModal
      v-model:visible="techCoverVisible"
      :post-title="ruleForm.title"
      :post-tags="ruleForm.tags"
      :post-category-name="currentCategoryName"
      @applied="onTechCoverApplied"
    />

    <!-- AI 发文助手与 SEO 质量体检一站式弹窗 -->
    <AiPublishModal
      v-model:visible="publishModalVisible"
      :current-title="ruleForm.title"
      :current-summary="ruleForm.summary"
      :current-tags="ruleForm.tags"
      :current-category-id="ruleForm.categoryId"
      :current-cover="ruleForm.coverImage"
      :current-slug="ruleForm.postSlug"
      :post-content="ruleForm.postContent"
      :system-tags="tags"
      :submit-loading="saveLoading"
      :ai-enabled="aiEnabled"
      @apply="handleApplyPublishMeta"
    />

    <!-- 发文成功喜报弹窗 -->
    <PostPublishModal
      :visible="postPublishCelebrationVisible"
      :is-edit="wasLiveBeforeSave"
      :outcome="publishOutcome"
      :scheduled-time="publishedScheduledTime"
      :post-id="publishedPostId"
      :post-title="publishedPostTitle"
      @continue-edit="handleContinueEdit"
      @write-another="handleWriteAnother"
      @back-to-list="router.push({ name: '内容管理' })"
    />

    <!-- 语言转换目标选择弹窗 -->
    <el-dialog
      v-model="codeConvertVisible"
      title="🔄 跨语言代码转换"
      width="420px"
      append-to-body
    >
      <div style="padding: 10px 0;">
        <div style="margin-bottom: 8px; font-size: 13px; color: #606266;">
          选择目标编程语言：
        </div>
        <el-radio-group v-model="targetConvertLang" style="display: flex; flex-wrap: wrap; gap: 8px;">
          <el-radio-button
            v-for="lang in ['Go', 'TypeScript', 'Python', 'Rust', 'Java', 'C++', 'PHP']"
            :key="lang"
            :label="lang"
          />
        </el-radio-group>
      </div>
      <template #footer>
        <el-button @click="codeConvertVisible = false">取消</el-button>
        <el-button type="primary" @click="confirmCodeConvert">开始转换</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script lang="ts" setup>
defineOptions({
  name: "Editor"
});

import {
  ref,
  reactive,
  computed,
  watch,
  onMounted,
  onBeforeUnmount,
  nextTick
} from "vue";
import { useRouter, useRoute, onBeforeRouteLeave } from "vue-router";
import { ElMessageBox, type FormInstance, type FormRules } from "element-plus";
import {
  ArrowDown,
  Close,
  View
} from "@element-plus/icons-vue";
import {
  MdEditor,
  config,
  type ToolbarNames
} from "md-editor-v3";
import "md-editor-v3/lib/style.css";
import "md-editor-v3/lib/preview.css";
import { EditorView } from "@codemirror/view";
import { useDebounceFn } from "@vueuse/core";
import dayjs from "dayjs";
import { message } from "@/utils/message";

import { getCategoryList } from "@/api/category";
import { getTagList } from "@/api/tag";
import {
  getPost,
  savePost,
  updatePost,
  createPreviewToken,
  buildPreviewUrl
} from "@/api/post";
import { upload } from "@/api/common";
import { type ProofreadItem } from "@/utils/proofread";
import { slugify } from "@/utils/slug";

// Hooks
import { useDraftHistory, type DraftRevision } from "./hooks/useDraftHistory";
import { useMdIO } from "./hooks/useMdIO";
import { installEditorMarkdownExtensions } from "@/utils/editorMarkdown";
import { useAiStreaming } from "./hooks/useAiStreaming";
import { useProofreadHighlight, proofreadStateField } from "./hooks/useProofreadHighlight";
import { captureSelection } from "./hooks/editorSelection";
import { useInlineContinue } from "./hooks/useInlineContinue";
import { useAiWriteback } from "./hooks/useAiWriteback";
import { useAiMetaGen } from "./hooks/useAiMetaGen";
import { useAiMenu } from "./hooks/useAiMenu";

// Components
import CoverManager from "./components/CoverManager.vue";
import DraftHistoryModal from "./components/DraftHistoryModal.vue";
import AiTemplateModal from "./components/AiTemplateModal.vue";
import AiOutlineModal from "./components/AiOutlineModal.vue";
import TechCoverModal from "./components/TechCoverModal.vue";
import AiPublishModal from "./components/AiPublishModal.vue";
import PostPublishModal from "./components/PostPublishModal.vue";
import ProofreadHoverCard from "./components/ProofreadHoverCard.vue";
import SlashCommand, { type SlashCommandItem } from "./components/SlashCommand.vue";
import AiFloatingBar from "./components/AiFloatingBar.vue";
import AiResultDrawer from "./components/AiResultDrawer.vue";
import AiToolbarMenu from "./components/AiToolbarMenu.vue";

const router = useRouter();
const route = useRoute();
const ruleFormRef = ref<FormInstance>();
const saveLoading = ref(false);
const editorRef = ref<any>(null);

const isEdit = computed(() => !!route.params.id);
const currentPostId = computed(() => (route.params.id as string) || undefined);

// 专注模式
const focusMode = ref(false);
const mainColProps = computed(() =>
  focusMode.value
    ? { xs: 24, sm: 24, md: 24, lg: 24 }
    : { xs: 24, sm: 24, md: 16, lg: 18 }
);

const editorStyle = computed(() => {
  const offset = focusMode.value ? 260 : 320;
  return {
    height: `calc(100vh - ${offset}px)`,
    minHeight: focusMode.value ? "600px" : "500px"
  };
});

const tags = ref<any[]>([]);
const categories = ref<any[]>([]);

const ruleForm = ref({
  postId: undefined as number | undefined,
  postSlug: "",
  title: "",
  categoryId: undefined,
  tags: [] as string[],
  summary: "",
  status: 1,
  type: 1,
  postContent: "",
  postContentHtml: "",
  coverImage: "",
  series: ""
});

const currentCategoryName = computed(() => {
  const cat = categories.value.find(c => c.categoryId === ruleForm.value.categoryId);
  return cat?.categoryName || "";
});

// 定时发布
const scheduleEnabled = ref(false);
const scheduleTime = ref<string | number>("");
// 编辑时文章原有的发布时间（秒），用来识别"定时文章被改成立即发布"
const loadedPubTime = ref(0);
// 编辑加载时文章的公开状态与原别名：决定「保存草稿」「预览」的保存策略与旧链提示
const loadedPublished = ref<0 | 1>(0);
const loadedSlug = ref("");

// 仅未上线的文章提供「保存草稿」：已上线的文章存草稿等于把它下线
const canSaveDraft = computed(() => !isEdit.value || loadedPublished.value !== 1);

// 别名相对加载时的原值发生了修改，提示旧链接失效
const slugChanged = computed(
  () => !!loadedSlug.value && ruleForm.value.postSlug !== loadedSlug.value
);

// 提交按钮文案随动作变化：定时发布 / 发布（更新）/ 保存草稿
// 主按钮文案随动作变化：定时发布 / 发布（更新）/ 保存。
// 单选框在"草稿"时它本身就是保存草稿，所以快捷按钮不再重复出现
const submitLabel = computed(() => {
  if (scheduleEnabled.value && scheduleTime.value) return "定时发布";
  if (ruleForm.value.status !== 1) return "保存";
  // 选"公开"：文章此前已上线就是在更新，否则（新建或草稿）是在发布
  return loadedPublished.value === 1 ? "更新" : "发布";
});

// 「保存草稿」快捷按钮：只对尚未上线的文章、且单选框停在"公开"时有意义——
// 一键存成草稿而不必先把单选框拨过去
const showQuickSaveDraft = computed(
  () => canSaveDraft.value && ruleForm.value.status === 1
);

// 弹窗显隐控制
const aiTplVisible = ref(false);
const outlineDialogVisible = ref(false);
const techCoverVisible = ref(false);
const publishModalVisible = ref(false);
const postPublishCelebrationVisible = ref(false);
const publishedPostId = ref<string | number>("");
const publishedPostTitle = ref("");
// 喜报弹窗形态：published 正常上线 / draft 已存草稿 / scheduled 已定时
const publishOutcome = ref<"published" | "draft" | "scheduled">("published");
// 本次保存之前文章是否已上线：喜报标题据此区分"发布成功"与"更新成功"
const wasLiveBeforeSave = ref(false);
const publishedScheduledTime = ref("");
const showOutlineInspiration = ref(true);

// 「保存草稿」「预览」按钮各自的 loading
const saveDraftLoading = ref(false);
const previewLoading = ref(false);

// ==================== Hooks 集成 ====================
// 1. 草稿时光机
const {
  draftSavedAtText,
  draftPending,
  historyModalVisible,
  revisionHistory,
  persistDraftDebounced,
  markDraftDirty,
  flushDraftBeforeLeave,
  handleSaveDraft,
  tryRestoreDraft,
  clearDraft,
  openHistoryModal,
  restoreRevision: restoreRevisionFromSnapshot,
  deleteRevision,
  clearAllRevisions
} = useDraftHistory(currentPostId, ruleForm, isEdit);

// 续写进行中不允许用快照覆盖正文
const restoreRevision = (rev: DraftRevision) => {
  if (blockedByInlineStream()) return;
  restoreRevisionFromSnapshot(rev);
};

// 2. AI 流式服务
const {
  aiEnabled,
  aiQuotaText,
  aiQuotaExhausted,
  aiModelOptions,
  aiModelChoice,
  setAIModel,
  refreshAIStatus,
  aiDrawerVisible,
  aiStreaming,
  aiResultText,
  aiReasoningText,
  aiError,
  aiMeta,
  aiTaskLabel,
  aiApplyType,
  aiOriginalSelection,
  aiSelRange,
  aiLastRequest,
  aiHistory,
  aiHistoryIdx,
  aiNavHistory,
  selectHistoryIndex,
  startAiStream,
  stopAI,
  regenAI,
  refineAI
} = useAiStreaming();

// 3. 全文校对与波浪线高亮
const proofreadItems = ref<ProofreadItem[]>([]);
const pendingProofreadCount = computed(
  () => proofreadItems.value.filter(i => !i.status || i.status === "pending").length
);
const appliedProofreadCount = computed(
  () => proofreadItems.value.filter(i => i.status === "applied").length
);

const {
  hoverCardVisible,
  hoverCardItem,
  hoverCardPos,
  refreshDecorations,
  clearDecorations,
  locateProofreadItem,
  applyProofreadItem,
  ignoreProofreadItem,
  applyAllProofreadItems,
  onProofreadMouseOver,
  hideHoverCard
} = useProofreadHighlight(
  editorRef,
  proofreadItems,
  newContent => {
    ruleForm.value.postContent = newContent;
  },
  // 续写进行中正文被锁定，此时不采纳校对建议
  { isLocked: () => inlineStreaming.value }
);

// ==================== CodeMirror 扩展与键盘交互 ====================
// 浮动 AI 指令中心 (Cmd+K)
const floatingAiBarVisible = ref(false);
const floatingAiSelection = ref("");

// Slash 命令菜单 (/)
const slashCommandVisible = ref(false);
const slashCommandPos = ref<{
  top: number;
  left: number;
  placement?: "top" | "bottom";
}>({ top: 0, left: 0, placement: "bottom" });
const slashFilterText = ref("");

// Ghost 智能续写胶囊 (Tab)
const ghostTipVisible = ref(false);
const ghostTipPos = ref({ top: 0, left: 0 });

// Tab 智能续写（幽灵胶囊 / Slash 命令 / AI 菜单共用）：inlineStreamLock 会被
// 下面的 config() 立即放进扩展列表，所以必须先于 config() 初始化
const {
  inlineStreaming,
  inlineDoneTip,
  inlineReasoning,
  inlineUndoable,
  inlineStreamLock,
  runContinue,
  stopInline,
  undoInline,
  retryInline
} = useInlineContinue({
  editorRef,
  ruleForm,
  aiQuotaExhausted,
  aiModelChoice,
  onDone: refreshAIStatus
});

// 续写进行中时，其它会改写正文或回写选区的操作一律拦下并提示
function blockedByInlineStream() {
  if (!inlineStreaming.value) return false;
  message("AI 续写进行中，请先停止或等待完成", { type: "warning" });
  return true;
}

const openFloatingAiBar = (view: EditorView) => {
  if (!aiEnabled.value) return;
  const sel = view.state.selection.main;
  floatingAiSelection.value = sel.empty ? "" : view.state.sliceDoc(sel.from, sel.to);
  floatingAiBarVisible.value = true;
};

// 注册 CodeMirror 扩展
// 提示块与原始 HTML 白名单的预览规则挂在全局配置上：这个版本的 md-editor-v3
// 只认 config() 里的 markdownItConfig，组件属性会被忽略
config({
  markdownItConfig(md) {
    installEditorMarkdownExtensions(md);
  },
  codeMirrorExtensions(extensions) {
    const keyHandler = EditorView.domEventHandlers({
      keydown(event, view) {
        if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
          event.preventDefault();
          openFloatingAiBar(view);
          return true;
        }
        if (event.key === "Tab" && ghostTipVisible.value) {
          event.preventDefault();
          runContinue();
          ghostTipVisible.value = false;
          return true;
        }
        return false;
      },
      mouseover(event, view) {
        onProofreadMouseOver(event, view);
      },
      scroll(event, view) {
        if (slashCommandVisible.value) {
          checkSlashCommand();
        }
      }
    });

    return [
      ...extensions,
      {
        type: "proofread",
        extension: proofreadStateField
      },
      {
        type: "keyHandler",
        extension: keyHandler
      },
      inlineStreamLock
    ];
  }
});

// 编辑器输入监听 (Slash 命令与 Ghost 提示)
const handleEditorInput = (_event?: Event) => {
  checkSlashCommand();
  checkGhostTip();
};

const checkSlashCommand = () => {
  const view = editorRef.value?.getEditorView?.();
  if (!view) return;
  const pos = view.state.selection.main.head;
  const line = view.state.doc.lineAt(pos);
  const textBeforeCursor = line.text.slice(0, pos - line.from);

  if (textBeforeCursor.startsWith("/") && textBeforeCursor.length <= 12) {
    const coords = view.coordsAtPos(pos);
    if (coords && coords.bottom >= 0 && coords.top <= window.innerHeight) {
      const menuHeight = 320;
      const menuWidth = 320;
      const vh = window.innerHeight;
      const vw = window.innerWidth;
      const spaceBelow = vh - coords.bottom;
      const spaceAbove = coords.top;

      // 当底部可用空间不足预估高度(320px)且上方空间比下方更宽敞时，自动向上翻转弹出
      const placeUp = spaceBelow < menuHeight && spaceAbove > spaceBelow;

      slashCommandPos.value = {
        top: placeUp ? coords.top - 6 : coords.bottom + 6,
        left: Math.min(Math.max(12, coords.left - 10), Math.max(12, vw - menuWidth - 20)),
        placement: placeUp ? "top" : "bottom"
      };
      slashFilterText.value = textBeforeCursor.slice(1);
      slashCommandVisible.value = true;
      return;
    }
  }
  slashCommandVisible.value = false;
};

const checkGhostTip = useDebounceFn(() => {
  const view = editorRef.value?.getEditorView?.();
  if (!view || !aiEnabled.value || aiStreaming.value || inlineStreaming.value) {
    ghostTipVisible.value = false;
    return;
  }
  const pos = view.state.selection.main.head;
  const doc = view.state.doc;
  if (pos < 10) {
    ghostTipVisible.value = false;
    return;
  }
  const line = doc.lineAt(pos);
  if (pos === line.to && line.text.trim().length > 6) {
    const coords = view.coordsAtPos(pos);
    if (coords) {
      ghostTipPos.value = {
        top: coords.top - 28,
        left: Math.min(window.innerWidth - 200, coords.left + 10)
      };
      ghostTipVisible.value = true;
      return;
    }
  }
  ghostTipVisible.value = false;
}, 1200);

const handleSelectSlashCommand = (cmd: SlashCommandItem) => {
  const view = editorRef.value?.getEditorView?.();
  if (!view || blockedByInlineStream()) return;
  const pos = view.state.selection.main.head;
  const line = view.state.doc.lineAt(pos);

  view.dispatch({
    changes: { from: line.from, to: pos, insert: "" }
  });

  slashCommandVisible.value = false;

  if (cmd.template) {
    view.dispatch({
      changes: { from: line.from, insert: cmd.template },
      selection: { anchor: line.from + cmd.template.length },
      scrollIntoView: true
    });
    ruleForm.value.postContent = view.state.doc.toString();
  } else if (cmd.action === "ai-continue") {
    runContinue();
  } else if (cmd.action === "ai-outline") {
    openOutlineDialog();
  }
};

const handleFloatingAiSubmit = (payload: { prompt: string; task?: string; model?: string }) => {
  const sel = captureSelection(editorRef);
  const text = sel?.text || ruleForm.value.postContent;
  startAiStream(
    {
      task: (payload.task as any) || "polish",
      selection: sel?.text,
      digest: ruleForm.value.postContent,
      instruction: payload.prompt,
      model: payload.model
    },
    {
      label: payload.prompt.slice(0, 10),
      applyType: sel?.text ? "replace-selection" : "insert-cursor",
      selectionText: sel?.text,
      selectionRange: sel ? { from: sel.from, to: sel.to } : undefined
    }
  );
};

// ==================== AI 结果回写正文 ====================
const { applyAIResult, insertBelowAIResult, copyAIResult } = useAiWriteback({
  editorRef,
  ruleForm,
  aiOriginalSelection,
  aiSelRange,
  aiResultText,
  aiDrawerVisible,
  canWrite: () => !blockedByInlineStream()
});

// ==================== AI 元数据生成（标题 / 标签 / 摘要） ====================
const {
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
} = useAiMetaGen({
  ruleForm,
  aiModelChoice,
  refreshAIStatus
});

// ==================== Toolbar AI 菜单（渲染在 AiToolbarMenu 组件里） ====================
const {
  aiMenuVisible,
  aiCustomPrompt,
  aiMenuData,
  aiCodeMenuData,
  applyQuickPrompt,
  onAiMenuClick,
  onAiCodeMenuClick,
  confirmCodeConvert,
  openTplDialog,
  codeConvertVisible,
  targetConvertLang
} = useAiMenu({
  editorRef,
  ruleForm,
  startAiStream,
  runContinue,
  openOutlineDialog,
  onOpenTemplates: () => {
    aiTplVisible.value = true;
  },
  proofreadItems,
  refreshDecorations
});

// 选中浮层里的 AI 菜单：与主工具栏共用同一套处理函数，但展开状态各自独立，
// 触发任一动作后先收起自己
const floatingAiMenuVisible = ref(false);
function closeFloatingAiMenuThen<T extends unknown[]>(handler: (...args: T) => void) {
  return (...args: T) => {
    floatingAiMenuVisible.value = false;
    handler(...args);
  };
}

function openOutlineDialog() {
  outlineDialogVisible.value = true;
}

function handleApplyOutline(payload: {
  content: string;
  mode: "replace" | "append" | "sync-title";
  title?: string;
  summary?: string;
}) {
  if (blockedByInlineStream()) return;
  if (payload.mode === "replace") {
    ruleForm.value.postContent = payload.content;
  } else if (payload.mode === "append") {
    ruleForm.value.postContent =
      ruleForm.value.postContent.trimEnd() + "\n\n" + payload.content;
  } else if (payload.mode === "sync-title") {
    ruleForm.value.postContent = payload.content;
    if (payload.title) ruleForm.value.title = payload.title;
    if (payload.summary) ruleForm.value.summary = payload.summary;
  }
  showOutlineInspiration.value = false;
  message("大纲已成功应用到编辑器", { type: "success" });
}

function onTechCoverApplied(url: string) {
  ruleForm.value.coverImage = url;
}

function openPublishModal() {
  publishModalVisible.value = true;
}

function handleApplyPublishMeta(payload: {
  title: string;
  summary: string;
  tags: string[];
  publishImmediately: boolean;
}) {
  if (payload.title) ruleForm.value.title = payload.title;
  if (payload.summary) ruleForm.value.summary = payload.summary;
  if (payload.tags && payload.tags.length > 0) ruleForm.value.tags = payload.tags;

  if (payload.publishImmediately) {
    submitForm(ruleFormRef.value);
  } else {
    message("已更新文章标题、摘要与标签", { type: "success" });
  }
}

function handleContinueEdit() {
  postPublishCelebrationVisible.value = false;
  if (!isEdit.value && publishedPostId.value) {
    router.replace({
      name: "内容编辑",
      params: { id: String(publishedPostId.value) }
    });
  }
}

function handleWriteAnother() {
  postPublishCelebrationVisible.value = false;
  ruleForm.value = {
    postId: undefined,
    postSlug: "",
    title: "",
    categoryId: undefined,
    tags: [],
    summary: "",
    status: 1,
    type: 1,
    postContent: "",
    postContentHtml: "",
    coverImage: "",
    series: ""
  };
  clearDecorations();
  router.push({ path: "/manage/editor" });
}

// 专注模式切换
const toggleFocusMode = () => {
  focusMode.value = !focusMode.value;
  message(focusMode.value ? "已进入专注写作模式 (按 Esc 退出)" : "已退出专注模式", {
    type: "info"
  });
};

const handleEscKey = () => {
  if (focusMode.value) {
    focusMode.value = false;
  }
};

// 导入导出 .md：元数据走 Front Matter，与导出互为往返
const { mdFileInputRef, triggerImportMd, handleImportMdFile, handleExportMd } =
  useMdIO({
    ruleForm,
    categoryName: id =>
      categories.value.find(c => c.categoryId === id)?.categoryName || "",
    findCategoryId: name =>
      categories.value.find(c => c.categoryName === name)?.categoryId,
    publishTime: () => loadedPubTime.value || Math.floor(Date.now() / 1000),
    canWrite: () => !blockedByInlineStream()
  });

// 表单校验规则
const rules = reactive<FormRules>({
  title: [
    { required: true, message: "请输入文章标题", trigger: "blur" },
    { min: 2, max: 200, message: "长度在 2 到 200 个字符", trigger: "blur" }
  ],
  categoryId: [
    { required: true, message: "请选择文章分类", trigger: "change" }
  ],
  postContent: [
    { required: true, message: "请输入文章内容", trigger: "blur" }
  ]
});

// 编辑器工具栏配置
const toolbars: ToolbarNames[] = [
  "bold",
  "underline",
  "italic",
  "strikeThrough",
  "-",
  "title",
  "sub",
  "sup",
  "quote",
  "unorderedList",
  "orderedList",
  "task",
  "-",
  "codeRow",
  "code",
  "link",
  "image",
  // 数字 0 对应 defToolbars 插槽里的第一个组件（AI 下拉菜单）。
  // 自定义工具栏只有在这里登记索引才会被挂载——v3.1.0 重构时这个索引丢了，
  // AI 菜单此后一直没渲染出来
  0,
  "table",
  "mermaid",
  "katex",
  "-",
  "revoke",
  "next",
  "save",
  "=",
  "pageFullscreen",
  "fullscreen",
  "preview",
  "htmlPreview",
  "catalog"
];

// 选中文本后浮现的快速工具栏；数字 1 指 defToolbars 插槽里的第二个组件
// （浮层专用的 AI 菜单实例，展开状态与主工具栏的相互独立）
const floatingToolbars: ToolbarNames[] = [
  "bold",
  "italic",
  "underline",
  "strikeThrough",
  "-",
  "title",
  "quote",
  "code",
  "link",
  1
];

const onHtmlChanged = (html: string) => {
  ruleForm.value.postContentHtml = html;
};

const onGetCatalog = () => {};

const onUploadImg = async (
  files: File[],
  callback: (urls: string[]) => void
) => {
  try {
    const res = await Promise.all(
      files.map(file => {
        return new Promise<string>((resolve, reject) => {
          const form = new FormData();
          form.append("file", file);
          upload(form)
            .then(res => {
              if (res.code === 200) {
                resolve(res.payload);
              } else {
                reject(new Error(res.message || "上传失败"));
              }
            })
            .catch(error => reject(error));
        });
      })
    );
    callback(res);
  } catch (e: any) {
    message(e?.message || "上传图片失败", { type: "error" });
  }
};

// ==================== 保存相关：统一请求与三种保存模式 ====================
// 回填 postId/postSlug 会触发表单监听，期间挂起草稿自动保存（声明提前供 requestSave 引用）
let suppressDraftPersist = false;
// mode 说明：
// - normal：按表单当前选择落库（定时开关优先，其次"公开/草稿"单选）
// - draft：强制 published=0，作为后台草稿保存，不碰发布时间
// - keep-live：强制保持上线（published=1）。已上线的文章没有服务端草稿的概念，
//   「预览」这类动作只能就地把当前内容更新上线，绝不能把文章带下线
const buildSavePayload = (mode: "normal" | "draft" | "keep-live") => {
  const payload: Record<string, any> = { ...ruleForm.value };
  // 正文 HTML 前台是请求时现渲染的，库里那列只写不读，不再上传
  delete payload.postContentHtml;
  // status 列后端从不读取：可见性以 published 为准，由"文章状态"直接换算
  delete payload.status;
  delete payload.pubTime;
  delete payload.published;
  if (mode === "draft") {
    payload.published = 0;
    return payload;
  }
  if (scheduleEnabled.value && scheduleTime.value) {
    payload.pubTime = Number(scheduleTime.value);
    payload.published = 1;
  } else {
    // 新建与编辑一视同仁：选"公开"即发布，选"草稿"即下线为草稿。
    // 此前编辑态不发送 published，把草稿改成"公开"保存后仍是草稿
    payload.published =
      mode === "keep-live" ? 1 : ruleForm.value.status === 1 ? 1 : 0;
    // 原本是定时文章、这次关掉了开关：作者要的是"立即"，发布时间改为现在，
    // 否则后端保留原来的未来时间，文章仍然到点才可见
    if (loadedPubTime.value * 1000 > Date.now()) {
      payload.pubTime = Math.floor(Date.now() / 1000);
    }
  }
  return payload;
};

// 发送保存/更新请求并完成成功后的账务处理（回填 postId/postSlug、清本地草稿）。
// 业务失败或网络异常（含服务端对非法别名等返回的 400 中文 message，http 封装
// 已把它挂到 error.message 上）都统一在此弹错误提示，返回 undefined
const requestSave = async (payload: Record<string, any>, actionText: string) => {
  try {
    const res = isEdit.value ? await updatePost(payload) : await savePost(payload);
    if (res.code !== 200) {
      message(`${actionText}失败: ${res.message || "未知错误"}`, { type: "error" });
      return undefined;
    }
    await clearDraft();
    // 记住保存前的上线状态（喜报标题用），再把"已上线"标记对齐到这次落库的结果，
    // 同一次会话里继续编辑时按钮文案才会从"发布"变成"更新"
    wasLiveBeforeSave.value = loadedPublished.value === 1;
    loadedPublished.value = payload.published === 1 ? 1 : 0;
    // 下面回填 postId/postSlug 会触发表单监听：先挂起草稿保存，否则刚提交的
    // 内容又会被存成一份"未保存草稿"，下次进入时误提示恢复
    suppressDraftPersist = true;
    if (res.payload?.postId) ruleForm.value.postId = res.payload.postId;
    if (res.payload?.postSlug) ruleForm.value.postSlug = res.payload.postSlug;
    nextTick(() => {
      suppressDraftPersist = false;
    });
    const targetSlug =
      res.payload?.postSlug ||
      ruleForm.value.postSlug ||
      (route.params.id as string) ||
      res.payload?.postId ||
      res.payload?.id ||
      ruleForm.value.postId ||
      "";
    publishedPostId.value = targetSlug;
    publishedPostTitle.value = ruleForm.value.title;
    return res;
  } catch (error: any) {
    message(`${actionText}失败: ${error?.message || error}`, { type: "error" });
    return undefined;
  }
};

// 提交表单
const submitForm = async (formEl: FormInstance | undefined) => {
  if (!formEl) return;

  const handleInvalid = () => {
    if (focusMode.value) focusMode.value = false;
    message("表单验证失败，请检查必填项", { type: "warning" });
  };

  await formEl.validate(async (valid) => {
    if (valid) {
      saveLoading.value = true;
      // 结果文案在提交前定格：提交过程中开关状态可能变化
      const actionText = submitLabel.value;
      try {
        const payload = buildSavePayload("normal");
        const res = await requestSave(payload, actionText);
        if (!res) return;
        message(`${actionText}成功`, { type: "success" });
        // 喜报形态按本次落库结果判定：定时优先，其次草稿，否则视为已发布
        if (scheduleEnabled.value && scheduleTime.value) {
          publishOutcome.value = "scheduled";
          publishedScheduledTime.value = dayjs
            .unix(Number(scheduleTime.value))
            .format("YYYY-MM-DD HH:mm");
        } else if (payload.published === 0) {
          publishOutcome.value = "draft";
        } else {
          publishOutcome.value = "published";
        }
        postPublishCelebrationVisible.value = true;
      } finally {
        saveLoading.value = false;
      }
    } else {
      handleInvalid();
    }
  });
};

// 「保存草稿」：校验后强制以 published=0 落库，不改变作者的"公开/草稿"单选
const handleSaveAsDraft = async () => {
  if (!ruleFormRef.value || blockedByInlineStream()) return;
  ruleFormRef.value.validate(async valid => {
    if (!valid) {
      message("表单验证失败，请检查必填项", { type: "warning" });
      return;
    }
    saveDraftLoading.value = true;
    // 保存期间把单选框临时拨到"草稿"，落库的即是草稿态；完成后恢复作者的选择，
    // 界面不跳变（按钮文案也不会停留在"保存草稿"）
    const prevStatus = ruleForm.value.status;
    ruleForm.value.status = 0;
    try {
      const res = await requestSave(buildSavePayload("draft"), "保存草稿");
      if (!res) return;
      message("已保存为草稿", { type: "success" });
      // 新建文章落库后把路由替换成编辑页：后续保存走更新，不再重复建文。
      // 路由按完整路径作 key，替换后编辑器会整个重建，喜报弹窗留在旧实例里显示不出来，
      // 这种情况只靠上面的成功提示
      if (!isEdit.value && publishedPostId.value) {
        router.replace({
          name: "内容编辑",
          params: { id: String(publishedPostId.value) }
        });
      } else {
        publishOutcome.value = "draft";
        postPublishCelebrationVisible.value = true;
      }
    } finally {
      ruleForm.value.status = prevStatus;
      saveDraftLoading.value = false;
    }
  });
};

// 「预览」：先保存再申请一次性预览令牌，用公开链接加令牌在新标签页打开。
// 尚未上线的文章（新建/草稿）只能以草稿身份保存，绝不因预览而发布；
// 已上线的文章没有服务端草稿的概念，预览只能就地把当前内容更新上线——这是有副作用
// 的操作，动手前先确认
const handlePreview = () => {
  if (!ruleFormRef.value || blockedByInlineStream()) return;

  // 新窗口必须在点击事件的调用栈里打开：浏览器只认用户手势，等保存和令牌请求
  // 都结束再 window.open 会被当成弹窗拦截。先开一个空白页占位，拿到链接后再跳转
  const previewWin = window.open("", "_blank");
  if (previewWin) previewWin.opener = null;
  const abandon = (text?: string) => {
    previewWin?.close();
    if (text) message(text, { type: "warning" });
  };

  ruleFormRef.value.validate(async valid => {
    if (!valid) {
      abandon("表单验证失败，请检查必填项");
      return;
    }
    const keepLive = isEdit.value && loadedPublished.value === 1;
    if (keepLive) {
      try {
        await ElMessageBox.confirm(
          "这篇文章已发布。预览会先把当前修改保存并更新上线，再打开文章页，是否继续？",
          "预览已发布的文章",
          {
            type: "warning",
            confirmButtonText: "保存并预览",
            cancelButtonText: "取消"
          }
        );
      } catch {
        abandon();
        return;
      }
    }

    previewLoading.value = true;
    const prevStatus = ruleForm.value.status;
    if (!keepLive) ruleForm.value.status = 0;
    try {
      const res = await requestSave(
        buildSavePayload(keepLive ? "keep-live" : "draft"),
        keepLive ? "更新" : "保存草稿"
      );
      if (!res) {
        abandon();
        return;
      }
      // 新文章落库后同样替换路由，避免后续保存重复建文；预览链接由当前这次调用的
      // 闭包继续打开，不受组件重建影响
      if (!isEdit.value && publishedPostId.value) {
        router.replace({
          name: "内容编辑",
          params: { id: String(publishedPostId.value) }
        });
      }
      const postId = res.payload?.postId || ruleForm.value.postId;
      const slug = res.payload?.postSlug || ruleForm.value.postSlug;
      if (!postId) {
        abandon("缺少文章 ID，无法生成预览链接");
        return;
      }
      try {
        const tokenRes = await createPreviewToken(postId);
        const token = tokenRes.payload?.token;
        if (tokenRes.code !== 200 || !token) {
          abandon();
          message(tokenRes.message || "获取预览令牌失败", { type: "error" });
          return;
        }
        const url = buildPreviewUrl(slug, token);
        if (previewWin) {
          previewWin.location.replace(url);
        } else {
          // 占位页被拦截时退回到直接打开（部分浏览器对刚发生的点击留有短暂的宽松窗口）
          window.open(url, "_blank", "noopener");
        }
      } catch (error: any) {
        abandon();
        message(`获取预览链接失败: ${error?.message || error}`, { type: "error" });
      }
    } finally {
      ruleForm.value.status = prevStatus;
      previewLoading.value = false;
    }
  });
};

// 「更多」下拉动作分发：全部复用既有的处理函数
const handleHeaderCommand = (command: string) => {
  switch (command) {
    case "import":
      triggerImportMd();
      break;
    case "export":
      handleExportMd();
      break;
    case "focus":
      toggleFocusMode();
      break;
    case "history":
      openHistoryModal();
      break;
    case "outline":
      openOutlineDialog();
      break;
    case "publish-check":
      openPublishModal();
      break;
  }
};

// 由标题生成文章别名：标题为空时只提示不动作
const handleGenSlug = () => {
  const slug = slugify(ruleForm.value.title);
  if (!slug) {
    message("请先填写文章标题，再由标题生成别名", { type: "warning" });
    return;
  }
  ruleForm.value.postSlug = slug;
};

// 监听表单改动自动保存草稿
watch(
  ruleForm,
  () => {
    if (suppressDraftPersist) return;
    markDraftDirty();
    persistDraftDebounced();
  },
  { deep: true }
);

// 离开保护：切到后台其它页面前，把尚未落盘的改动立即写入本地草稿再放行；
// 关闭/刷新页签时，只有最近一次防抖还没写盘的改动才触发浏览器原生提示
onBeforeRouteLeave(async () => {
  await flushDraftBeforeLeave();
});

const onBeforeUnload = (event: BeforeUnloadEvent) => {
  if (!draftPending.value) return;
  event.preventDefault();
  event.returnValue = "";
};

// 初始化数据
const initData = async () => {
  try {
    const [catRes, tagRes] = await Promise.all([
      getCategoryList(),
      getTagList()
    ]);
    if (catRes.code === 200) categories.value = catRes.payload ?? [];
    if (tagRes.code === 200) tags.value = tagRes.payload ?? [];
  } catch (e) {
    console.warn("加载分类或标签失败", e);
  }

  await refreshAIStatus();

  if (isEdit.value) {
    try {
      const postRes = await getPost(route.params.id);
      if (postRes.code === 200 && postRes.payload) {
        const p = postRes.payload;
        ruleForm.value = {
          postId: p.postId,
          postSlug: p.postSlug || (route.params.id as string) || "",
          title: p.title || "",
          categoryId: p.categoryId,
          tags: Array.isArray(p.tags) ? p.tags.map((t: any) => t.tagName || t) : [],
          summary: p.summary || "",
          // 单选框表示可见性，按真实发布状态回显；status 列后端不读，不能作为依据
          status: p.published === 1 ? 1 : 0,
          type: p.type ?? 1,
          postContent: p.postContent || "",
          postContentHtml: p.postContentHtml || "",
          coverImage: p.coverImage || "",
          series: p.series || ""
        };

        // 只有发布时间还在未来的才是定时发布；已发布文章编辑时不自动打开开关
        loadedPubTime.value = p.pubTime || 0;
        // 记住加载时的公开状态与原别名：「保存草稿」是否可见、别名改动提示都以此为基准
        loadedPublished.value = p.published === 1 ? 1 : 0;
        loadedSlug.value = ruleForm.value.postSlug;
        if (p.published === 1 && loadedPubTime.value * 1000 > Date.now()) {
          scheduleEnabled.value = true;
          scheduleTime.value = p.pubTime;
        }

        // 接口返回的是秒级时间戳（lastModifiedTime），换算成毫秒再与草稿比较
        await tryRestoreDraft(
          p.lastModifiedTime ? p.lastModifiedTime * 1000 : undefined
        );
      }
    } catch (e) {
      console.warn("获取文章详情失败", e);
    }
  } else {
    await tryRestoreDraft();
  }
};

onMounted(() => {
  window.addEventListener("beforeunload", onBeforeUnload);
  initData();
});

// 离开页面时中止进行中的 AI 流，避免流回调继续写已销毁的编辑器实例
onBeforeUnmount(() => {
  window.removeEventListener("beforeunload", onBeforeUnload);
  stopInline();
  stopAI();
});
</script>

<style scoped lang="scss">
.editor-container {
  padding: 16px;
  min-height: 100vh;
  box-sizing: border-box;
  background-color: var(--el-bg-color-page);
  transition: all 0.3s ease;

  &.focus-mode {
    padding: 8px;
    background-color: var(--el-bg-color);

    .editor-card {
      box-shadow: none;
      border: none;
    }
  }
}

.editor-card {
  border-radius: 8px;

  .card-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    flex-wrap: wrap;
    gap: 12px;

    .card-title {
      font-size: 16px;
      font-weight: 600;
      color: var(--el-text-color-primary);
    }

    .header-actions {
      display: flex;
      align-items: center;
      flex-wrap: wrap;
      gap: 8px;
    }
  }
}

.editor-form {
  margin-top: 8px;
}

.editor-wrap-relative {
  position: relative;
  width: 100%;
}

.markdown-editor:not(.md-editor-fullscreen) {
  isolation: isolate;
  position: relative;
  z-index: 1;
}

:deep(.md-editor-preview .md-editor-code .md-editor-code-head) {
  z-index: 2 !important;
}

:deep(.md-editor-catalog-fixed) {
  z-index: 10 !important;
}

:deep(.md-editor.md-editor-fullscreen) {
  z-index: 1500 !important;
}

.ghost-tip-capsule {
  position: fixed;
  z-index: 2100;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  background: var(--el-bg-color-overlay, #ffffff);
  border: 1px solid var(--el-color-primary-light-5);
  box-shadow: 0 4px 14px rgba(0, 0, 0, 0.12);
  padding: 3px 10px;
  border-radius: 20px;
  cursor: pointer;
  font-size: 11px;
  color: var(--el-color-primary);
  animation: ghostPulse 1.8s infinite;

  kbd {
    background: var(--el-fill-color-darker);
    border-radius: 3px;
    padding: 1px 4px;
    font-size: 10px;
  }

  &:hover {
    background: var(--el-color-primary-light-9);
    border-color: var(--el-color-primary);
  }
}

.form-tip {
  font-size: 12px;
  color: var(--el-text-color-placeholder);
  margin-top: 6px;
  line-height: 1.4;

  code {
    background: var(--el-fill-color);
    padding: 1px 4px;
    border-radius: 3px;
    font-family: ui-monospace, SFMono-Regular, monospace;
    font-size: 11px;
  }

  .draft-indicator {
    color: var(--el-color-success);
    margin-left: 6px;
  }
}

/* 别名公开链接预览与"旧链接失效"提示 */
.slug-preview {
  margin-top: 0;
  width: 100%;
}

.slug-changed-tip {
  color: var(--el-color-warning);
}

.radio-group-block {
  display: flex;
  gap: 12px;

  :deep(.el-radio) {
    margin-right: 0;
    flex: 1;
    display: flex;
    justify-content: center;
  }
}

.ai-outline-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  background: linear-gradient(135deg, rgba(64, 158, 255, 0.08), rgba(103, 194, 58, 0.06));
  border: 1px dashed var(--el-color-primary-light-5);
  border-radius: 6px;
  padding: 8px 14px;
  margin-bottom: 8px;

  .banner-left {
    display: flex;
    align-items: center;
    gap: 8px;

    .banner-badge {
      font-size: 12px;
      font-weight: 600;
      color: var(--el-color-primary);
    }

    .banner-text {
      font-size: 12px;
      color: var(--el-text-color-regular);
    }
  }

  .banner-right {
    display: flex;
    align-items: center;
    gap: 6px;
  }
}

.ai-inline-bar {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 12px;
  border-radius: 6px;
  background: var(--el-fill-color-light);
  border: 1px solid var(--el-border-color-lighter);
  margin-bottom: 8px;
  font-size: 12px;

  &.is-streaming {
    background: rgba(64, 158, 255, 0.08);
    border-color: rgba(64, 158, 255, 0.3);
  }

  .ai-inline-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--el-color-primary);
    animation: inlineDotPulse 1s infinite;
  }

  .ai-inline-label {
    font-weight: 500;
    color: var(--el-text-color-primary);
  }

  .ai-inline-reasoning {
    color: var(--el-text-color-placeholder);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 260px;
  }

  .ai-inline-actions {
    margin-left: auto;
    display: flex;
    gap: 6px;
  }
}

.ai-title-pop {
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 220px;
  overflow-y: auto;

  .ai-title-tip {
    font-size: 12px;
    color: var(--el-text-color-placeholder);
    text-align: center;
    padding: 10px 0;
  }

  .ai-title-item {
    font-size: 13px;
    padding: 6px 8px;
    border-radius: 4px;
    cursor: pointer;
    color: var(--el-text-color-primary);

    &:hover {
      background: var(--el-color-primary-light-9);
      color: var(--el-color-primary);
    }
  }
}

/* 预览里的 GitHub 风格提示块与原始 HTML 占位块：规则见 utils/editorMarkdown.ts，
   样式与前台 index.css 保持一致 */
:deep(.md-editor-preview .markdown-alert) {
  margin: 16px 0;
  padding: 12px 16px 12px 40px;
  border: none;
  border-left: 4px solid #57606a;
  border-radius: 4px;
  background: rgba(87, 96, 106, 0.06);
  font-style: normal;

  .markdown-alert-title {
    margin: 0 0 4px;
    font-weight: 600;
  }

  > p {
    margin: 0;
  }

  &.markdown-alert-tip {
    border-color: #2da44e;
    background: rgba(45, 164, 78, 0.08);
  }

  &.markdown-alert-important {
    border-color: #8250df;
    background: rgba(130, 80, 223, 0.08);
  }

  &.markdown-alert-warning {
    border-color: #d4a72c;
    background: rgba(212, 167, 44, 0.1);
  }

  &.markdown-alert-caution {
    border-color: #cf222e;
    background: rgba(207, 34, 46, 0.08);
  }
}

html[data-theme="dark"] :deep(.md-editor-preview .markdown-alert) {
  background: rgba(255, 255, 255, 0.05);
}

:deep(.md-editor-preview .raw-html-dropped) {
  display: inline-block;
  margin: 0 2px;
  padding: 1px 8px;
  border: 1px dashed var(--el-border-color);
  border-radius: 4px;
  color: var(--el-text-color-placeholder);
  font-size: 12px;
  line-height: 1.6;
}

/* CodeMirror 6 波浪线高亮样式 */
:deep(.cm-proofread-typo) {
  text-decoration: underline wavy #ef4444 2px !important;
  text-underline-offset: 3px !important;
  background: rgba(239, 68, 68, 0.08) !important;
  cursor: pointer !important;
}

:deep(.cm-proofread-grammar) {
  text-decoration: underline wavy #f59e0b 2px !important;
  text-underline-offset: 3px !important;
  background: rgba(245, 158, 11, 0.08) !important;
  cursor: pointer !important;
}

:deep(.cm-proofread-style) {
  text-decoration: underline wavy #3b82f6 2px !important;
  text-underline-offset: 3px !important;
  background: rgba(59, 130, 246, 0.08) !important;
  cursor: pointer !important;
}

@keyframes ghostPulse {
  0% {
    transform: translateY(0);
  }
  50% {
    transform: translateY(-2px);
  }
  100% {
    transform: translateY(0);
  }
}

@keyframes inlineDotPulse {
  0% {
    opacity: 0.4;
  }
  50% {
    opacity: 1;
  }
  100% {
    opacity: 0.4;
  }
}
</style>
