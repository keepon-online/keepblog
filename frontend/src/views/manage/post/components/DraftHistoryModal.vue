<template>
  <el-dialog
    :model-value="visible"
    title="⏳ 草稿时光机"
    width="900px"
    append-to-body
    class="draft-history-dialog"
    @close="$emit('update:visible', false)"
  >
    <el-tabs v-model="activeTab" class="history-tabs">
      <!-- 发布版本：服务端为每次显式保存/发布/恢复留下的修订记录，跨设备可靠 -->
      <el-tab-pane label="发布版本" name="server">
        <div
          v-if="!serverPostId || (serverList.length === 0 && !serverLoading)"
          class="history-empty"
        >
          <el-empty description="还没有发布版本，每次保存或发布后会在这里留下记录">
            <template #image>
              <div class="empty-icon-wrap">
                <el-icon class="text-4xl text-gray-300"><Clock /></el-icon>
              </div>
            </template>
          </el-empty>
        </div>

        <div v-else class="history-layout">
          <!-- 左侧版本列表 -->
          <div class="history-sidebar">
            <div class="sidebar-header">
              <span class="count-badge">共 {{ serverTotal }} 个版本</span>
            </div>
            <div v-if="serverLoading" v-loading="true" class="list-loading" />
            <div v-else class="history-list">
              <div
                v-for="rev in serverList"
                :key="rev.revisionId"
                class="history-item"
                :class="{ active: selectedServerId === rev.revisionId }"
                @click="selectServerRevision(rev)"
              >
                <div class="item-top">
                  <span class="item-time">{{ formatServerTime(rev.createTime) }}</span>
                  <el-tag size="small" :type="rev.kind === 'restore' ? 'warning' : 'primary'">
                    {{ rev.kind === "restore" ? "恢复" : "保存" }}
                  </el-tag>
                </div>
                <div class="item-title" :title="rev.title">
                  {{ rev.title || "无标题版本" }}
                </div>
                <div class="item-meta">
                  <span>{{ rev.wordCount ?? 0 }} 字</span>
                  <span>{{ rev.createBy || "—" }}</span>
                </div>
                <div class="item-actions">
                  <el-button
                    link
                    type="primary"
                    size="small"
                    @click.stop="selectServerRevision(rev)"
                  >
                    对比
                  </el-button>
                  <el-button
                    link
                    type="primary"
                    size="small"
                    @click.stop="confirmServerRestore(rev)"
                  >
                    恢复此版本
                  </el-button>
                  <el-button
                    link
                    type="danger"
                    size="small"
                    @click.stop="confirmServerDelete(rev)"
                  >
                    删除
                  </el-button>
                </div>
              </div>

              <div class="load-more-row">
                <el-button
                  v-if="hasMoreServer"
                  link
                  type="primary"
                  size="small"
                  :loading="serverLoadingMore"
                  @click="loadMoreServer"
                >
                  加载更多
                </el-button>
                <span v-else-if="serverList.length" class="load-more-end">
                  已加载全部 {{ serverTotal }} 个版本
                </span>
              </div>
            </div>
          </div>

          <!-- 右侧对比/详情展示区：复用本地快照同一套 Diff 渲染 -->
          <div v-if="detailLoading" class="history-preview-panel detail-loading">
            <el-skeleton :rows="8" animated />
          </div>
          <div v-else-if="serverDetail" class="history-preview-panel">
            <div class="preview-toolbar">
              <div class="view-switch">
                <el-radio-group v-model="serverCompareMode" size="small">
                  <el-radio-button label="diff">与当前正文 Diff</el-radio-button>
                  <el-radio-button label="raw">版本正文预览</el-radio-button>
                </el-radio-group>
              </div>
            </div>

            <div class="preview-content-box">
              <div v-if="serverCompareMode === 'diff'" class="diff-viewer">
                <div class="diff-legend-bar">
                  <span class="legend-badge legend-del">红色删除 (该版本有但当前已删)</span>
                  <span class="legend-badge legend-ins">绿色新增 (当前正文相比新增)</span>
                </div>
                <div class="diff-render-body">
                  <template v-for="(chunk, idx) in serverDiffChunks" :key="idx">
                    <del v-if="chunk.type === 'removed'" class="diff-chunk diff-del">{{ chunk.value }}</del>
                    <ins v-else-if="chunk.type === 'added'" class="diff-chunk diff-ins">{{ chunk.value }}</ins>
                    <span v-else class="diff-chunk diff-common">{{ chunk.value }}</span>
                  </template>
                </div>
              </div>

              <div v-else class="raw-viewer">
                <pre class="raw-code-block">{{ serverPayloadContent || '正文为空' }}</pre>
              </div>
            </div>
          </div>
          <div v-else class="history-preview-panel preview-placeholder">
            <el-empty description="选择左侧版本查看与当前正文的差异" :image-size="80" />
          </div>
        </div>
      </el-tab-pane>

      <!-- 本地快照：浏览器离线存储里的修订历史，行为与之前保持一致 -->
      <el-tab-pane label="本地快照" name="local">
        <div v-if="revisions.length === 0" class="history-empty">
          <el-empty description="暂无历史快照。编辑过程中或点击「保存草稿」时将自动记录版本快照。">
            <template #image>
              <div class="empty-icon-wrap">
                <el-icon class="text-4xl text-gray-300"><DocumentCopy /></el-icon>
              </div>
            </template>
          </el-empty>
        </div>

        <div v-else class="history-layout">
          <!-- 左侧版本时间轴列表 -->
          <div class="history-sidebar">
            <div class="sidebar-header">
              <span class="count-badge">共 {{ revisions.length }} 个版本</span>
              <el-button link type="danger" size="small" @click="$emit('clear-all')">
                清空所有快照
              </el-button>
            </div>
            <div class="history-list">
              <div
                v-for="(rev, idx) in revisions"
                :key="rev.id"
                class="history-item"
                :class="{ active: selectedId === rev.id }"
                @click="selectRevision(rev)"
              >
                <div class="item-top">
                  <span class="item-time">{{ formatTime(rev.timestamp) }}</span>
                  <span class="item-tag" :class="idx === 0 ? 'latest' : ''">
                    {{ idx === 0 ? '最新' : `#${revisions.length - idx}` }}
                  </span>
                </div>
                <div class="item-title" :title="rev.title">
                  {{ rev.title || "无标题草稿" }}
                </div>
                <div class="item-meta">
                  <span>{{ rev.wordCount }} 字</span>
                  <span v-if="calcDiffLen(rev) !== 0" :class="calcDiffLen(rev) > 0 ? 'len-up' : 'len-down'">
                    {{ calcDiffLen(rev) > 0 ? `+${calcDiffLen(rev)}` : calcDiffLen(rev) }}
                  </span>
                </div>
              </div>
            </div>
          </div>

          <!-- 右侧对比/详情展示区 -->
          <div v-if="currentSelected" class="history-preview-panel">
            <div class="preview-toolbar">
              <div class="view-switch">
                <el-radio-group v-model="compareMode" size="small">
                  <el-radio-button label="diff">与当前正文 Diff</el-radio-button>
                  <el-radio-button label="raw">快照正文预览</el-radio-button>
                </el-radio-group>
              </div>
              <div class="action-buttons">
                <el-button
                  type="danger"
                  plain
                  size="small"
                  @click="$emit('delete', currentSelected.id)"
                >
                  删除该快照
                </el-button>
                <el-button
                  type="primary"
                  size="small"
                  @click="confirmRestore(currentSelected)"
                >
                  恢复此版本
                </el-button>
              </div>
            </div>

            <div class="preview-content-box">
              <div v-if="compareMode === 'diff'" class="diff-viewer">
                <div class="diff-legend-bar">
                  <span class="legend-badge legend-del">红色删除 (该快照有但当前已删)</span>
                  <span class="legend-badge legend-ins">绿色新增 (当前正文相比新增)</span>
                </div>
                <div class="diff-render-body">
                  <template v-for="(chunk, idx) in diffChunks" :key="idx">
                    <del v-if="chunk.type === 'removed'" class="diff-chunk diff-del">{{ chunk.value }}</del>
                    <ins v-else-if="chunk.type === 'added'" class="diff-chunk diff-ins">{{ chunk.value }}</ins>
                    <span v-else class="diff-chunk diff-common">{{ chunk.value }}</span>
                  </template>
                </div>
              </div>

              <div v-else class="raw-viewer">
                <pre class="raw-code-block">{{ currentSelected.content || '正文为空' }}</pre>
              </div>
            </div>
          </div>
        </div>
      </el-tab-pane>
    </el-tabs>

    <template #footer>
      <div class="history-dialog-footer">
        <span v-if="activeTab === 'local'" class="footer-tip">
          💡 历史快照仅保存在当前浏览器的离线存储中，清理浏览器缓存时会被重置。
        </span>
        <span v-else class="footer-tip">
          💡 发布版本保存在服务端，恢复会覆盖文章当前内容但不影响发布状态。
        </span>
        <el-button @click="$emit('update:visible', false)">关闭</el-button>
      </div>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { ref, computed, watch } from "vue";
import { DocumentCopy, Clock } from "@element-plus/icons-vue";
import dayjs from "dayjs";
import { computeDiff, type DiffChunk } from "@/utils/diff";
import { ElMessageBox } from "element-plus";
import { message } from "@/utils/message";
import {
  getRevisions,
  getRevision,
  deleteRevision as deleteRevisionApi,
  type PostRevisionMeta,
  type PostRevisionDetail
} from "@/api/post";
import type { DraftRevision } from "../hooks/useDraftHistory";

const props = defineProps<{
  visible: boolean;
  revisions: DraftRevision[];
  currentContent: string;
  /** 发布版本的目标文章数字 id：新文章尚无 id 时不拉取，页签显示空态 */
  serverPostId?: number;
}>();

const emit = defineEmits<{
  (e: "update:visible", val: boolean): void;
  (e: "restore", rev: DraftRevision): void;
  (e: "delete", id: string): void;
  (e: "clear-all"): void;
  (e: "server-restore", revisionId: number): void;
}>();

// 发布版本是主视图：服务端记录可靠且跨设备，本地快照只作离线补充
const activeTab = ref<"server" | "local">("server");

const selectedId = ref<string>("");
const compareMode = ref<"diff" | "raw">("diff");

const currentSelected = computed(() => {
  return props.revisions.find(r => r.id === selectedId.value) || props.revisions[0] || null;
});

watch(
  () => props.revisions,
  newRevs => {
    if (newRevs.length > 0 && (!selectedId.value || !newRevs.some(r => r.id === selectedId.value))) {
      selectedId.value = newRevs[0].id;
    }
  },
  { immediate: true }
);

const selectRevision = (rev: DraftRevision) => {
  selectedId.value = rev.id;
};

const formatTime = (ts: number) => {
  const diff = Date.now() - ts;
  if (diff < 60000) return "刚刚";
  if (diff < 3600000) return `${Math.floor(diff / 60000)} 分钟前`;
  if (diff < 86400000) return `${Math.floor(diff / 3600000)} 小时前`;
  const d = new Date(ts);
  return `${d.getMonth() + 1}/${d.getDate()} ${d.getHours().toString().padStart(2, '0')}:${d.getMinutes().toString().padStart(2, '0')}`;
};

const calcDiffLen = (rev: DraftRevision) => {
  return (rev.wordCount || 0) - (props.currentContent?.length || 0);
};

const diffChunks = computed<DiffChunk[]>(() => {
  if (!currentSelected.value) return [];
  // old is snapshot revision content, new is current editor content
  return computeDiff(currentSelected.value.content || "", props.currentContent || "");
});

const confirmRestore = (rev: DraftRevision) => {
  ElMessageBox.confirm(
    `确定要将当前编辑器内容恢复为快照版本「${rev.title}」吗？未保存的临时改动将被覆盖。`,
    "恢复快照确认",
    {
      confirmButtonText: "确认恢复",
      cancelButtonText: "取消",
      type: "warning"
    }
  ).then(() => {
    emit("restore", rev);
  }).catch(() => {});
};

// ==================== 发布版本（服务端修订） ====================
const PAGE_SIZE = 20;
const serverList = ref<PostRevisionMeta[]>([]);
const serverTotal = ref(0);
const serverPageNum = ref(1);
const serverLoading = ref(false);
const serverLoadingMore = ref(false);
const detailLoading = ref(false);
const selectedServerId = ref<number | null>(null);
const serverDetail = ref<PostRevisionDetail | null>(null);
const serverCompareMode = ref<"diff" | "raw">("diff");

const hasMoreServer = computed(() => serverList.value.length < serverTotal.value);

const formatServerTime = (seconds?: number) =>
  seconds ? dayjs.unix(seconds).format("YYYY-MM-DD HH:mm") : "—";

// 每次打开弹窗都重新拉第一页：保存/发布后列表可能已经变化
watch(
  () => props.visible,
  visible => {
    if (!visible) return;
    activeTab.value = "server";
    selectedServerId.value = null;
    serverDetail.value = null;
    serverList.value = [];
    serverTotal.value = 0;
    if (props.serverPostId) loadServerPage(true);
  }
);

const loadServerPage = async (reset: boolean) => {
  if (!props.serverPostId) return;
  serverPageNum.value = reset ? 1 : serverPageNum.value + 1;
  const loadingRef = reset ? serverLoading : serverLoadingMore;
  loadingRef.value = true;
  try {
    const res = await getRevisions(
      props.serverPostId,
      serverPageNum.value,
      PAGE_SIZE
    );
    if (res.code !== 200) {
      message(res.message || "加载发布版本失败", { type: "error" });
      return;
    }
    const list = Array.isArray(res.payload?.list) ? res.payload.list : [];
    serverList.value = reset ? list : [...serverList.value, ...list];
    serverTotal.value = res.payload?.total ?? serverList.value.length;
  } catch (error: any) {
    message(error?.message || "加载发布版本失败", { type: "error" });
  } finally {
    loadingRef.value = false;
  }
};

const loadMoreServer = () => loadServerPage(false);

const selectServerRevision = async (rev: PostRevisionMeta) => {
  if (!props.serverPostId || detailLoading.value) return;
  selectedServerId.value = rev.revisionId;
  serverCompareMode.value = "diff";
  detailLoading.value = true;
  try {
    const res = await getRevision(props.serverPostId, rev.revisionId);
    if (res.code !== 200 || !res.payload) {
      message(res.message || "加载版本内容失败", { type: "error" });
      return;
    }
    serverDetail.value = res.payload;
  } catch (error: any) {
    message(error?.message || "加载版本内容失败", { type: "error" });
  } finally {
    detailLoading.value = false;
  }
};

const serverPayloadContent = computed(
  () => serverDetail.value?.payload?.postContent || ""
);

const serverDiffChunks = computed<DiffChunk[]>(() => {
  if (!serverDetail.value) return [];
  // old 为该发布版本内容，new 为当前编辑器正文，与本地快照的 Diff 方向一致
  return computeDiff(serverPayloadContent.value, props.currentContent || "");
});

const confirmServerRestore = (rev: PostRevisionMeta) => {
  ElMessageBox.confirm(
    "将用该版本的内容覆盖文章当前内容（不影响发布状态），并留下一条恢复记录。",
    "恢复此版本",
    {
      confirmButtonText: "确认恢复",
      cancelButtonText: "取消",
      type: "warning"
    }
  )
    .then(() => emit("server-restore", rev.revisionId))
    .catch(() => {});
};

const confirmServerDelete = (rev: PostRevisionMeta) => {
  ElMessageBox.confirm("确定删除该发布版本吗？删除后不可恢复。", "删除版本", {
    confirmButtonText: "确认删除",
    cancelButtonText: "取消",
    type: "warning"
  })
    .then(async () => {
      if (!props.serverPostId) return;
      try {
        const res = await deleteRevisionApi(props.serverPostId, rev.revisionId);
        if (res.code !== 200) {
          message(res.message || "删除失败", { type: "error" });
          return;
        }
        serverList.value = serverList.value.filter(
          r => r.revisionId !== rev.revisionId
        );
        serverTotal.value = Math.max(0, serverTotal.value - 1);
        if (selectedServerId.value === rev.revisionId) {
          selectedServerId.value = null;
          serverDetail.value = null;
        }
        message("已删除该版本", { type: "info" });
      } catch (error: any) {
        message(error?.message || "删除失败", { type: "error" });
      }
    })
    .catch(() => {});
};
</script>

<style scoped lang="scss">
.history-tabs {
  :deep(.el-tabs__content) {
    overflow: visible;
  }
}

.history-layout {
  display: flex;
  height: 520px;
  gap: 16px;
}

.history-sidebar {
  width: 260px;
  border-right: 1px solid var(--el-border-color-lighter);
  display: flex;
  flex-direction: column;
  flex-shrink: 0;
}

.sidebar-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding-bottom: 8px;
  margin-right: 12px;
  border-bottom: 1px solid var(--el-border-color-extra-light);

  .count-badge {
    font-size: 12px;
    font-weight: 600;
    color: var(--el-text-color-secondary);
  }
}

.history-list {
  flex: 1;
  overflow-y: auto;
  padding-right: 8px;
  margin-top: 8px;
}

.list-loading {
  flex: 1;
  margin-top: 8px;
  min-height: 120px;
}

.history-item {
  padding: 10px 12px;
  border-radius: 6px;
  background: var(--el-fill-color-light);
  margin-bottom: 8px;
  cursor: pointer;
  border: 1px solid transparent;
  transition: all 0.2s ease;

  &:hover {
    border-color: var(--el-color-primary-light-5);
    background: var(--el-fill-color);
  }

  &.active {
    border-color: var(--el-color-primary);
    background: var(--el-color-primary-light-9);
  }

  .item-top {
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: 11px;
    color: var(--el-text-color-placeholder);
    margin-bottom: 4px;

    .item-tag {
      padding: 0 4px;
      border-radius: 3px;
      background: var(--el-fill-color-darker);
      color: var(--el-text-color-secondary);

      &.latest {
        background: var(--el-color-success-light-8);
        color: var(--el-color-success);
        font-weight: 600;
      }
    }
  }

  .item-title {
    font-size: 13px;
    font-weight: 500;
    color: var(--el-text-color-primary);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    margin-bottom: 4px;
  }

  .item-meta {
    display: flex;
    justify-content: space-between;
    font-size: 11px;
    color: var(--el-text-color-secondary);

    .len-up {
      color: var(--el-color-success);
      font-weight: 600;
    }

    .len-down {
      color: var(--el-color-danger);
      font-weight: 600;
    }
  }

  .item-actions {
    display: flex;
    align-items: center;
    margin-top: 4px;

    .el-button + .el-button {
      margin-left: 0;
    }
  }
}

.load-more-row {
  display: flex;
  justify-content: center;
  padding: 4px 0 8px;

  .load-more-end {
    font-size: 11px;
    color: var(--el-text-color-placeholder);
  }
}

.history-preview-panel {
  flex: 1;
  display: flex;
  flex-direction: column;
  overflow: hidden;

  &.detail-loading {
    justify-content: center;
  }

  &.preview-placeholder {
    justify-content: center;
  }
}

.preview-toolbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding-bottom: 10px;
  border-bottom: 1px solid var(--el-border-color-lighter);
}

.preview-content-box {
  flex: 1;
  overflow-y: auto;
  padding-top: 10px;
}

.diff-legend-bar {
  display: flex;
  gap: 12px;
  font-size: 12px;
  margin-bottom: 10px;

  .legend-badge {
    padding: 2px 8px;
    border-radius: 4px;

    &.legend-del {
      background: rgba(239, 68, 68, 0.15);
      color: #dc2626;
    }

    &.legend-ins {
      background: rgba(34, 197, 94, 0.15);
      color: #16a34a;
    }
  }
}

.diff-render-body {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 13px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-all;
  background: var(--el-fill-color-blank);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 6px;
  padding: 12px;
  max-height: 420px;
  overflow-y: auto;

  .diff-chunk {
    &.diff-del {
      background: rgba(239, 68, 68, 0.18);
      color: #b91c1c;
      text-decoration: line-through;
    }

    &.diff-ins {
      background: rgba(34, 197, 94, 0.18);
      color: #15803d;
      text-decoration: none;
    }

    &.diff-common {
      color: var(--el-text-color-regular);
    }
  }
}

.raw-code-block {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 13px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-all;
  background: var(--el-fill-color-blank);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 6px;
  padding: 12px;
  max-height: 440px;
  overflow-y: auto;
  margin: 0;
  color: var(--el-text-color-primary);
}

.history-empty {
  padding: 40px 0;
}

.empty-icon-wrap {
  display: flex;
  justify-content: center;
  align-items: center;
  width: 120px;
  height: 120px;
}

.history-dialog-footer {
  display: flex;
  justify-content: space-between;
  align-items: center;

  .footer-tip {
    font-size: 12px;
    color: var(--el-text-color-placeholder);
  }
}
</style>
