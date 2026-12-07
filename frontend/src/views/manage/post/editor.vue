<template>
  <div
    class="editor-container"
    :class="{ 'focus-mode': focusMode }"
    @keydown.esc.exact="handleEscKey"
  >
    <el-card class="editor-card">
      <template #header>
        <div class="card-header">
          <span class="card-title">
            {{ isEdit ? "编辑文章" : "新增文章" }}
            <!-- 当前内容与最近一次显式保存不一致时亮出提醒（新空文章不亮） -->
            <el-tag
              v-if="hasUnpublishedChanges"
              size="small"
              type="warning"
              effect="plain"
              class="ml-2"
            >
              有未发布的修改
            </el-tag>
          </span>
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
                <!-- 服务端工作草稿的自动保存状态 -->
                <span v-if="serverSaveStatus === 'saving'" class="draft-indicator">
                  · 正在保存到服务器…
                </span>
                <span
                  v-else-if="serverSaveStatus === 'saved' && serverSavedAtText"
                  class="draft-indicator"
                >
                  · 已自动保存到服务器 {{ serverSavedAtText }}
                </span>
                <el-button
                  v-if="serverSaveStatus === 'error'"
                  link
                  type="danger"
                  size="small"
                  class="ml-2"
                  @click="retryServerDraftSave"
                >
                  自动保存到服务器失败 · 重试
                </el-button>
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

    <!-- 草稿时光机：发布版本（服务端）与本地快照两个页签 -->
    <DraftHistoryModal
      v-model:visible="historyModalVisible"
      :revisions="revisionHistory"
      :current-content="ruleForm.postContent"
      :server-post-id="historyPostId"
      @restore="restoreRevision"
      @delete="deleteRevision"
      @clear-all="clearAllRevisions"
      @server-restore="handleServerRevisionRestore"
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
  toRaw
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
  buildPreviewUrl,
  restoreRevision as restorePostRevision,
  type PostPayload
} from "@/api/post";
import { upload } from "@/api/common";
import { type ProofreadItem } from "@/utils/proofread";
import {
  isConflictError,
  parseConflictVersion,
  resolveDraftTakeover,
  resolveSaveChannel,
  toDraftOwnerLookup,
  toDraftServerInfo
} from "@/utils/serverDraft";
import { slugify } from "@/utils/slug";

// Hooks
import { useDraftHistory, type DraftRevision } from "./hooks/useDraftHistory";
import { useServerDraft } from "./hooks/useServerDraft";
import { useMdIO } from "./hooks/useMdIO";
import { installEditorMarkdownExtensions } from "@/utils/editorMarkdown";
import { compressImages, summarizeCompression } from "@/utils/imageCompress";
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

// 服务端草稿建号后的数字 id：新文章首次自动保存后就地升级为"编辑"态，
// 保存请求切到更新通道，但路由要等下一次显式保存成功才同步
const serverPostId = ref<number | undefined>(undefined);
const currentPostId = computed(() =>
  serverPostId.value != null
    ? String(serverPostId.value)
    : (route.params.id as string) || undefined
);
const isEdit = computed(() => !!currentPostId.value);
// 路由上原本的文章标识：判断"URL 是否还停留在新增页"要用它而不是 isEdit
const routePostId = computed(() => (route.params.id as string) || undefined);
// 乐观锁基线：详情/建号/显式保存/版本恢复都会推进它
const postVersion = ref(0);
// 表单加载完成前不允许自动保存，避免把空表单或详情加载中的中间态存上服务器
const formReady = ref(false);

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
  // 「保存草稿」进行期间主按钮显示"保存"。此前靠把单选框临时拨到"草稿"实现，
  // 但那是一次程序性表单变更，会触发表单监听置位待落盘标记（挂起监听要靠
  // nextTick 复位，多个保存窗口重叠时复位会被在途微任务甩到后面，挂起失效），
  // 改为直接看保存中的标记，表单字段不再被程序拨动
  if (saveDraftLoading.value || ruleForm.value.status !== 1) return "保存";
  // 选"公开"：文章此前已上线就是在更新，否则（新建或草稿）是在发布
  return loadedPublished.value === 1 ? "更新" : "发布";
});

// 「保存草稿」快捷按钮：只对尚未上线的文章、且单选框停在"公开"时有意义——
// 一键存成草稿而不必先把单选框拨过去；保存进行中先隐藏
const showQuickSaveDraft = computed(
  () =>
    canSaveDraft.value && !saveDraftLoading.value && ruleForm.value.status === 1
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
// 本地草稿的键在新增页会话内必须稳定。此前直接传 currentPostId：建号后它从空变成数字
// id，键随之从 new 切到 post-draft:<id>，而刷新后的新增页仍读 post-draft:new——记录里
// 既没有文章 id，内容也停在建号前，显式保存清掉的也只是数字 id 那一份。编辑页不变
const localDraftPostId = computed(() =>
  routePostId.value ? currentPostId.value : undefined
);
const {
  draftSavedAtText,
  draftPending,
  historyModalVisible,
  revisionHistory,
  persistDraftImmediately,
  persistDraftDebounced,
  markDraftDirty,
  flushDraftBeforeLeave,
  handleSaveDraft,
  tryRestoreDraft,
  peekDraftServerInfo,
  moveDraftToPost,
  dropDraftServerInfo,
  clearDraft,
  openHistoryModal,
  restoreRevision: restoreRevisionFromSnapshot,
  deleteRevision,
  clearAllRevisions
} = useDraftHistory(localDraftPostId, ruleForm, isEdit, () =>
  // 只有新增页的草稿记服务端草稿身份（"这份草稿属于哪篇自动保存建出的文章"），供下次
  // 进入新增页时判断去向；编辑页的草稿按文章 id 分键，用不着
  routePostId.value
    ? undefined
    : toDraftServerInfo(serverPostId.value, postVersion.value)
);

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

// ==================== 服务端草稿：自动保存与工作草稿 ====================
// 服务端草稿内容回填表单：只覆盖有值的字段，缺省字段保留详情内容
const applyServerDraftPayload = (payload: PostPayload) => {
  const d = payload || ({} as PostPayload);
  if (d.title != null) ruleForm.value.title = d.title;
  if (d.postContent != null) ruleForm.value.postContent = d.postContent;
  if (d.summary != null) ruleForm.value.summary = d.summary;
  if (Array.isArray(d.tags)) ruleForm.value.tags = [...d.tags];
  if (d.categoryId != null) ruleForm.value.categoryId = d.categoryId;
  if (d.coverImage != null) ruleForm.value.coverImage = d.coverImage;
  if (d.series != null) ruleForm.value.series = d.series;
  if (d.type != null) ruleForm.value.type = d.type;
  if (d.postSlug != null) ruleForm.value.postSlug = d.postSlug;
};

const {
  serverPostSlug,
  saveStatus: serverSaveStatus,
  serverSavedAtText,
  hasServerDirty,
  hasUnpublishedChanges,
  markDirty: markServerDraftDirty,
  flush: flushServerDraft,
  retry: retryServerDraftSave,
  markExplicitSaved,
  checkServerDraft
} = useServerDraft({
  ruleForm,
  serverPostId,
  postVersion,
  // 提交、快捷存草稿、预览任一在途或表单未就绪时都不自动保存
  canAutosave: () =>
    formReady.value &&
    !inlineStreaming.value &&
    !saveLoading.value &&
    !saveDraftLoading.value &&
    !previewLoading.value,
  applyPayload: applyServerDraftPayload,
  // 自动保存被回"文章不存在"时，只有路由还停在新增页才作废 id、重新建稿
  recreateOnPostGone: () => !routePostId.value,
  // 建号后把数字 id 回填表单：后续显式保存走更新通道时请求体能定位到文章，
  // 发布版本列表也要靠它拉取
  onDraftCreated: async info => {
    ruleForm.value.postId = info.postId;
    // 建号成功立刻把带着文章 id 的本地草稿落盘，不等防抖：否则建号后到下一次落盘
    // 之间刷新页面，恢复出来的草稿没有 id，继续写又会建出一篇孤儿草稿
    const persisted = await persistDraftImmediately(false);
    if (!persisted) {
      // IndexedDB 写失败时只提醒风险，不中断建号流程（文章号已经在服务端落定）
      message("本地草稿保存失败，刷新后需从文章列表找回这篇草稿", {
        type: "warning"
      });
    }
  },
  // 记住的文章已作废：表单 postId 与本地草稿记录里的 id 一并清掉，接着重新建号
  onDraftForgotten: async () => {
    ruleForm.value.postId = undefined;
    await persistDraftImmediately(false);
  }
});

// 发布版本列表的目标文章数字 id：详情回填、显式保存或服务端草稿建号后可用
const historyPostId = computed<number | undefined>(
  () => ruleForm.value.postId ?? serverPostId.value
);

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
  // URL 还停留在新增页时同步为编辑页（服务端草稿建号后的编辑态不算数，看路由）；
  // 已经是编辑页则原地继续写
  if (!routePostId.value && publishedPostId.value) {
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
  // 就地重置上一篇的会话状态：建号 id、版本基线与保存基准都不能泄漏到新文章
  serverPostId.value = undefined;
  postVersion.value = 0;
  loadedPublished.value = 0;
  loadedSlug.value = "";
  markExplicitSaved();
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

// 正文图片上传：先压缩再上传，逐张独立结算——一张失败不拖累其余
const onUploadImg = async (files: File[], callback: (urls: string[]) => void) => {
  const results = await compressImages(files);
  const summary = summarizeCompression(results);
  if (summary) message(summary, { type: "info" });

  const settled = await Promise.allSettled(
    results.map(async ({ file }) => {
      const form = new FormData();
      form.append("file", file);
      const res = await upload(form);
      if (res.code === 200 && res.payload) {
        return res.payload;
      }
      throw new Error(res.message || "上传失败");
    })
  );
  // 编辑器只在回调时才把图片写进正文：回调里给几张就插入几张，
  // 所以失败的那几张不会留下悬空的占位
  const urls = settled.flatMap(item => (item.status === "fulfilled" ? [item.value] : []));
  if (urls.length > 0) callback(urls);

  const failed = settled.length - urls.length;
  if (failed === settled.length) {
    message("上传图片失败，请检查网络或稍后重试", { type: "error" });
  } else if (failed > 0) {
    message(`${failed} 张图片上传失败，其余 ${urls.length} 张已插入`, {
      type: "warning"
    });
  }
};
// ==================== 保存相关：统一请求与保存模式 ====================
// 接管草稿跳编辑页期间挂起表单监听（redirectToPost 置位，跳转失败就地复位；
// 不用 nextTick 复位——复位回调会排在在途微任务后面，把后设的挂起提前撕掉）。
// 声明提前供 redirectToPost 引用
let suppressDraftPersist = false;
// 表单改动序号：表单监听里递增（程序性变更都不触发表单监听，不计入）。声明提前供
// requestSave 引用：成功后用它判断请求期间作者有没有新的输入
let formChangeSeq = 0;
// mode 说明：
// - normal：按表单当前选择落库（定时开关优先，其次"公开/草稿"单选）
// - draft：强制 published=0，作为后台草稿保存，不碰发布时间
// 注：预览不再落库（改走服务端工作草稿），曾经的 keep-live 模式随之移除
const buildSavePayload = (mode: "normal" | "draft") => {
  const payload: Record<string, any> = { ...ruleForm.value };
  // 正文 HTML 前台是请求时现渲染的，库里那列只写不读，不再上传
  delete payload.postContentHtml;
  // status 列后端从不读取：可见性以 published 为准，由"文章状态"直接换算
  delete payload.status;
  delete payload.pubTime;
  delete payload.published;
  if (mode === "draft") {
    payload.published = 0;
  } else if (scheduleEnabled.value && scheduleTime.value) {
    payload.pubTime = Number(scheduleTime.value);
    payload.published = 1;
  } else {
    // 新建与编辑一视同仁：选"公开"即发布，选"草稿"即下线为草稿。
    // 此前编辑态不发送 published，把草稿改成"公开"保存后仍是草稿
    payload.published = ruleForm.value.status === 1 ? 1 : 0;
    // 原本是定时文章、这次关掉了开关：作者要的是"立即"，发布时间改为现在，
    // 否则后端保留原来的未来时间，文章仍然到点才可见
    if (loadedPubTime.value * 1000 > Date.now()) {
      payload.pubTime = Math.floor(Date.now() / 1000);
    }
  }
  // 乐观锁：带上当前已知版本号，服务端发现版本已前进时返回 409。
  // 以"文章是否已落库"来判断：已落库文章的版本号从 0 起，0 也必须带——按版本号
  // 是否大于 0 来判断的话，从未更新过的文章永远检测不到冲突。新文章没有版本号，不带
  if (currentPostId.value != null) {
    payload.version = postVersion.value;
  }
  return payload;
};

// 版本冲突（HTTP 409 或业务码 409）统一入口：弹「重新加载 / 覆盖保存」。
// 覆盖保存以服务端当前版本为基线原地重试一次；关闭弹窗视为放弃本次保存
const handleSaveConflict = async (
  payload: Record<string, any>,
  actionText: string,
  currentVersion: number | undefined,
  allowRetry: boolean
): Promise<any> => {
  let overwrite = false;
  try {
    await ElMessageBox.confirm(
      "文章已在别处被修改。重新加载会丢弃当前未保存的修改；覆盖则以你现在的内容为准。",
      "保存冲突",
      {
        type: "warning",
        confirmButtonText: "重新加载",
        cancelButtonText: "覆盖保存",
        distinguishCancelAndClose: true
      }
    );
  } catch (action) {
    // cancel = 覆盖保存；close（× / Esc）= 放弃，保留当前编辑内容
    if (action !== "cancel") return undefined;
    overwrite = true;
  }
  if (!overwrite) {
    // 重新加载：整页刷新拿回服务端最新内容（未保存改动会先留在本地草稿）
    window.location.reload();
    return undefined;
  }
  if (!allowRetry) {
    // 只重试一次：再冲突说明又有人在编辑，继续覆盖只会反复丢别人的改动
    message("文章又在别处被修改，覆盖保存未成功，请刷新后重试", { type: "error" });
    return undefined;
  }
  // 覆盖保存：以服务端当前版本为基线重试一次
  if (typeof currentVersion === "number") {
    postVersion.value = currentVersion;
    payload.version = currentVersion;
  }
  return requestSave(payload, actionText, false);
};

// 发送保存/更新请求并完成成功后的账务处理（回填 postId/postSlug、清本地草稿）。
// 业务失败或网络异常（含服务端对非法别名等返回的 400 中文 message，http 封装
// 已把它挂到 error.message 上）都统一在此弹错误提示，返回 undefined
const requestSave = async (
  payload: Record<string, any>,
  actionText: string,
  allowConflictRetry = true
) => {
  // 提交那一刻的表单改动序号：payload 是此刻的快照，之后的新输入不在这次落库里
  const seqAtSubmit = formChangeSeq;
  try {
    // 保存通道由"服务端草稿是否已建号 / 路由是否带 id"决定：
    // 新文章自动保存建号后，即使路由还是新增页也走更新，避免重复建文
    const channel = resolveSaveChannel({
      serverPostId: serverPostId.value ?? null,
      routePostId: routePostId.value
    });
    const res =
      channel === "update" ? await updatePost(payload) : await savePost(payload);
    if (res.code === 409) {
      // 个别网关把冲突包成 200 + 业务码 409：与 HTTP 409 走同一处理
      return handleSaveConflict(
        payload,
        actionText,
        (res.payload as any)?.currentVersion,
        allowConflictRetry
      );
    }
    if (res.code !== 200) {
      message(`${actionText}失败: ${res.message || "未知错误"}`, { type: "error" });
      return undefined;
    }
    await clearDraft();
    // 请求期间没有新输入时，把待落盘标记一并清掉：排着的防抖定时器到点不再写、
    // 随后跳转触发的离开守卫也不会把已提交的内容写回本地草稿（保存后跳转时路由
    // 还没变，会写回 new 键）。期间有新输入则保留标记——那部分不在这次落库里，
    // 仍要照常落盘
    if (formChangeSeq === seqAtSubmit) {
      draftPending.value = false;
    }
    // 记住保存前的上线状态（喜报标题用），再把"已上线"标记对齐到这次落库的结果，
    // 同一次会话里继续编辑时按钮文案才会从"发布"变成"更新"
    wasLiveBeforeSave.value = loadedPublished.value === 1;
    loadedPublished.value = payload.published === 1 ? 1 : 0;
    // 回填走 raw 对象：这是程序性账务，不该触发表单监听（否则刚提交的内容又会被
    // 存成一份"未保存草稿"，下次进入时误提示恢复）。挂起监听再靠 nextTick 复位的
    // 老办法在多个保存窗口重叠时会被在途微任务撕开（复位先于监听运行），raw 写
    // 不触发响应式，别名输入框等由随后的 loading 翻转重渲染补上
    const formRaw = toRaw(ruleForm.value);
    if (res.payload?.postId) formRaw.postId = res.payload.postId;
    if (res.payload?.postSlug) formRaw.postSlug = res.payload.postSlug;
    // 推进乐观锁基线，并把已保存内容登记为两个保存基线：
    // 服务端已清空工作草稿，自动保存不会对相同内容立刻再存一遍
    if (typeof res.payload?.version === "number") {
      postVersion.value = res.payload.version;
    }
    markExplicitSaved();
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
    // http 封装把非 2xx 以 axios error 抛出：409 时响应体里带 currentVersion
    const currentVersion = parseConflictVersion(error);
    if (currentVersion != null || isConflictError(error)) {
      return handleSaveConflict(
        payload,
        actionText,
        currentVersion ?? undefined,
        allowConflictRetry
      );
    }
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
    try {
      const res = await requestSave(buildSavePayload("draft"), "保存草稿");
      if (!res) return;
      message("已保存为草稿", { type: "success" });
      // URL 还停留在新增页（含服务端草稿已建号但尚未同步 URL 的情况）时，
      // 显式保存成功后把路由替换成编辑页：后续保存走更新，不再重复建文。
      // 路由按完整路径作 key，替换后编辑器会整个重建，喜报弹窗留在旧实例里显示不出来，
      // 这种情况只靠上面的成功提示
      if (!routePostId.value && publishedPostId.value) {
        router.replace({
          name: "内容编辑",
          params: { id: String(publishedPostId.value) }
        });
      } else {
        publishOutcome.value = "draft";
        postPublishCelebrationVisible.value = true;
      }
    } finally {
      // 不拨动 ruleForm.status：落库内容由 buildSavePayload("draft") 硬性
      // published=0 决定，单选框与按钮文案由 saveDraftLoading 驱动（见 submitLabel），
      // 作者的选择全程原样。任何程序性拨动都会触发表单监听置位待落盘标记，
      // 保存成功后的跳转离开守卫就会把已提交的内容写回 new 键
      saveDraftLoading.value = false;
    }
  });
};

// 「预览」：把当前内容写入服务端工作草稿（不触碰文章行，已上线的文章也不会被
// 改动或下线），再申请一次性预览令牌，用公开链接加令牌在新标签页打开——
// 服务端带令牌渲染时读工作草稿。因此预览对草稿、定时与已上线的文章都是无副作用的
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
    // 先把未保存的改动落到服务端工作草稿（新文章此时完成建号；内容没变则跳过），
    // 之后再挂起 previewLoading：自动保存的放行条件包含它，先挂起会把这次 flush 一并拦下
    const flushed = await flushServerDraft();
    previewLoading.value = true;
    try {
      const postId = serverPostId.value ?? ruleForm.value.postId;
      if (!flushed && !postId) {
        abandon("缺少文章 ID，无法生成预览链接");
        return;
      }
      // 新文章建号后把路由同步为编辑页（与显式保存一致，组件会重建）；
      // 预览链接由当前这次调用的闭包继续打开，不受组件重建影响
      if (!routePostId.value && postId) {
        router.replace({
          name: "内容编辑",
          params: { id: String(postId) }
        });
      }
      // 预览链接必须用文章行上的别名：表单里改过但未保存的别名只存在于工作草稿，
      // 用它拼链接会 404
      const slug =
        serverPostSlug.value || loadedSlug.value || ruleForm.value.postSlug;
      if (!postId || !slug) {
        abandon("缺少文章别名，无法生成预览链接");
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
      previewLoading.value = false;
    }
  });
};

// 「发布版本」恢复：恢复接口只回新版本号不回内容，成功后重新拉详情回填表单
//（发布状态字段由服务端保证不动）。随后清掉本地草稿并把两个保存基准对齐到
// 恢复后的内容，避免自动保存把刚恢复的内容当成未发布修改再存一遍
const handleServerRevisionRestore = async (revisionId: number) => {
  const postId = historyPostId.value;
  if (!postId || blockedByInlineStream()) return;
  try {
    const res = await restorePostRevision(postId, revisionId);
    if (res.code !== 200) {
      message(res.message || "恢复版本失败", { type: "error" });
      return;
    }
    if (typeof res.payload?.version === "number") {
      postVersion.value = res.payload.version;
    }
    const detailRes = await getPost(postId);
    if (detailRes.code === 200 && detailRes.payload) {
      const p = detailRes.payload;
      ruleForm.value.title = p.title || "";
      ruleForm.value.postContent = p.postContent || "";
      ruleForm.value.summary = p.summary || "";
      ruleForm.value.tags = Array.isArray(p.tags)
        ? p.tags.map((t: any) => t.tagName || t)
        : [];
      ruleForm.value.categoryId = p.categoryId;
      ruleForm.value.coverImage = p.coverImage || "";
      ruleForm.value.series = p.series || "";
      ruleForm.value.type = p.type ?? 1;
      ruleForm.value.postSlug = p.postSlug || ruleForm.value.postSlug;
    }
    await clearDraft();
    markExplicitSaved();
    message("已恢复此版本", { type: "success" });
  } catch (error: any) {
    message(`恢复版本失败: ${error?.message || error}`, { type: "error" });
  }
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

// 监听表单改动自动保存草稿（本地 IndexedDB + 服务端工作草稿两路）。
// 服务端一路是否真的发请求由 hook 内部的脏判断把关，这里只负责调度
watch(
  ruleForm,
  () => {
    if (suppressDraftPersist) return;
    // 序号只在这里递增：显式保存成功后据此区分"请求期间的新输入"与提交时的内容
    formChangeSeq++;
    markDraftDirty();
    persistDraftDebounced();
    markServerDraftDirty();
  },
  { deep: true }
);

// 离开保护：切到后台其它页面前，把尚未落盘的改动立即写入本地草稿，
// 并补一次服务端草稿保存（防抖窗口内的改动不因切页丢失）再放行；
// 关闭/刷新页签时，只有本地草稿或服务端草稿还有待写内容才触发浏览器原生提示
onBeforeRouteLeave(async () => {
  await flushDraftBeforeLeave();
  await flushServerDraft();
});

const onBeforeUnload = (event: BeforeUnloadEvent) => {
  if (!draftPending.value && !hasServerDirty.value) return;
  event.preventDefault();
  event.returnValue = "";
};

/**
 * 跳到文章编辑页。返回 false 表示跳转被拦下、组件还在，调用方按普通新增页继续
 */
const redirectToPost = async (postId: number): Promise<boolean> => {
  // 本实例随即被编辑页替换，它的表单随之作废。先挂起表单监听，并清掉待落盘标记：
  // 定去向要等一次取详情，这期间可能已经有输入把标记置位，离开守卫看到它就会把
  // 当前表单写回 new 键
  suppressDraftPersist = true;
  draftPending.value = false;
  let left = true;
  try {
    const failure = await router.replace({
      name: "内容编辑",
      params: { id: String(postId) }
    });
    left = !failure;
  } catch (e) {
    console.warn("[post-draft] 跳转编辑页失败", e);
    left = false;
  }
  // 没跳走时组件还在：恢复表单监听。跳走的情况本实例随即销毁，不再动这个值
  if (!left) suppressDraftPersist = false;
  return left;
};

/**
 * 新增页初始化时，给"本地草稿里记着服务端草稿身份"的草稿定去向。
 *
 * 身份只在新增页自动保存建号时随草稿记下，而新增页自己从不接回它，接回有两条路
 * 会出事：
 * - 「预览」在建号后跳到编辑页，这条路不清 post-draft:new；文章之后在编辑页发布，
 *   清掉的只是 post-draft:<id>。若新增页接回这份记录里的 id，作者写的是新文章，
 *   点「发布」却走更新通道，把那篇已发布的文章覆盖掉。
 * - 新增页→预览→编辑页继续写（未保存的修改进了工作草稿）→关页签→再进新增页：
 *   new 记录是预览前的旧快照，接回后自动保存立刻拿它覆盖工作草稿；较新的那份只在
 *   post-draft:<id> 里，之后进编辑页还会因"早于服务端时间"被静默丢弃。
 *
 * 所以没保存过的草稿只能交给它所属文章的编辑页：那里进入时先弹「继续编辑 / 丢弃
 * 修改」，再 tryRestoreDraft(工作草稿时间)，新旧对账已经做好，较新的本地内容最终会
 * 胜出。其余三种去向都不接 id：过时的静默删除，文章已删的去掉失效身份后照常提示
 * 恢复，取不到详情的原样保留。
 *
 * 返回 true 表示已经跳去编辑页，新增页不再初始化：formReady 保持 false，这个实例
 * 不会自动保存，也不会往 new 键落盘
 */
const settleServerDraft = async (): Promise<boolean> => {
  const info = await peekDraftServerInfo();
  if (!info) return false;

  let res: any = null;
  let error: unknown = null;
  try {
    res = await getPost(info.serverPostId);
  } catch (e) {
    error = e;
  }
  if (error) {
    console.warn("[post-draft] 读取草稿所属文章失败", error);
  }

  switch (resolveDraftTakeover(info, toDraftOwnerLookup(res, error))) {
    case "edit-page": {
      // 先挪后跳：草稿挪到 post-draft:<文章 id>（去掉 server），new 这份删掉，
      // 没来得及自动保存的输入由编辑页的恢复提示接手
      const movedTitle = await moveDraftToPost(info.serverPostId);
      if (movedTitle === null) return false;
      const left = await redirectToPost(info.serverPostId);
      if (!left) {
        // 跳转被拦下或失败：草稿已归属文章、new 已删，本实例按普通新增页继续。
        // 明确指路，避免作者对着空表单再建一篇；不把记录挪回 new——挪回去
        // 下次进入新增页又会走一遍接管
        message(
          `有一份没写完的草稿「${movedTitle}」已归属对应文章，可在文章列表里找到它继续编辑`,
          { type: "warning" }
        );
      }
      return left;
    }
    case "stale":
      // 文章已发布或在别处被显式保存过：本地这份已过时，静默删除，不弹提示
      await clearDraft();
      return false;
    case "post-gone":
      // 文章已不存在：本地草稿是这份内容仅存的副本，去掉失效的身份后照常提示恢复
      await dropDraftServerInfo();
      return false;
    default:
      // 取不到详情：记录原样保留，照常提示恢复；同样不接 id
      return false;
  }
};

// 初始化数据
const initData = async () => {
  // 新增页先给记着服务端草稿身份的本地草稿定去向：需要交给编辑页时直接跳走，后面
  // 的分类、标签、AI 状态都不必加载。新增页任何情况下都不自己接回文章 id，
  // 原因见 settleServerDraft
  if (!isEdit.value && (await settleServerDraft())) return;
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

        // 乐观锁基线与两个保存基准都先对齐线上内容：
        // 没动过的文章不应被视为"有未发布的修改"，自动保存也不会空跑
        postVersion.value = typeof p.version === "number" ? p.version : 0;
        // 已有文章也要登记数字 id：自动保存据此判断"是给这篇文章存工作草稿"还是
        // "新文章首次落库"。此前只在新建建号时赋值，从列表进入后改一个字就会被
        // 当成新文章，另存出一篇重复的草稿
        serverPostId.value = typeof p.postId === "number" ? p.postId : undefined;
        markExplicitSaved();

        // 检查服务端工作草稿：有未发布的修改时弹「继续编辑 / 丢弃修改」，
        // 继续会回填草稿内容并把自动保存基准对齐到草稿
        const draftInfo = await checkServerDraft(p.postId);
        // 本地草稿提示去重：发现服务端草稿时以草稿时间为界，早于它的本地草稿
        // 会被 tryRestoreDraft 静默丢弃，避免连弹两个恢复提示
        await tryRestoreDraft(
          draftInfo
            ? draftInfo.updateTime
              ? draftInfo.updateTime * 1000
              : undefined
            : p.lastModifiedTime
              ? p.lastModifiedTime * 1000
              : undefined
        );
      }
    } catch (e) {
      console.warn("获取文章详情失败", e);
    }
  } else {
    await tryRestoreDraft();
  }
  // 表单（含草稿恢复）就绪：从现在起才允许服务端自动保存
  formReady.value = true;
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
