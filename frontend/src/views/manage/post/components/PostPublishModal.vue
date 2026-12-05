<template>
  <el-dialog
    :model-value="visible"
    width="540px"
    append-to-body
    :show-close="false"
    :close-on-click-modal="false"
    :close-on-press-escape="false"
    class="post-celebrate-dialog"
  >
    <div class="celebrate-body">
      <div class="celebrate-badge" :class="`badge-${outcome}`">
        <el-icon class="badge-icon">
          <CircleCheckFilled v-if="outcome !== 'scheduled'" />
          <Clock v-else />
        </el-icon>
      </div>

      <h3 class="celebrate-title">{{ outcomeTitle }}</h3>
      <p class="celebrate-subtitle">{{ outcomeSubtitle }}</p>

      <div class="post-info-card">
        <div class="info-row title-row">
          <span class="info-label">文章标题：</span>
          <span class="info-value font-semibold">{{ postTitle || "无标题" }}</span>
        </div>
        <div v-if="outcome === 'scheduled'" class="info-row">
          <span class="info-label">上线时间：</span>
          <span class="info-value">{{ scheduledTime || "待定" }}</span>
        </div>
        <div v-if="outcome === 'published'" class="info-row link-row">
          <span class="info-label">访问链接：</span>
          <el-link
            type="primary"
            :href="publicUrl"
            target="_blank"
            class="info-link"
          >
            {{ publicUrl }}
          </el-link>
        </div>
        <div v-if="outcome === 'draft'" class="info-row draft-hint-row">
          <el-icon class="mr-2px"><InfoFilled /></el-icon>
          <span class="draft-hint">草稿仅后台管理员可见，发布后才有公开链接</span>
        </div>
      </div>

      <div v-if="outcome === 'published'" class="share-actions-row">
        <el-button
          type="primary"
          @click="openPublicPage"
        >
          <el-icon class="mr-4px"><View /></el-icon>
          查看文章
        </el-button>
        <el-button
          @click="copyShareLink"
        >
          <el-icon class="mr-4px"><DocumentCopy /></el-icon>
          复制文章链接
        </el-button>
      </div>

      <div class="dialog-foot-nav">
        <el-button text @click="$emit('continue-edit')">
          继续编辑
        </el-button>
        <span class="nav-divider">·</span>
        <el-button text @click="$emit('write-another')">
          再写一篇
        </el-button>
        <span class="nav-divider">·</span>
        <el-button text type="primary" @click="$emit('back-to-list')">
          返回文章列表
        </el-button>
      </div>
    </div>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed } from "vue";
import {
  CircleCheckFilled,
  Clock,
  InfoFilled,
  View,
  DocumentCopy
} from "@element-plus/icons-vue";
import { apiOrigin } from "@/utils/apiOrigin";
import { message } from "@/utils/message";

/** 保存结果：published 正常上线 / draft 草稿 / scheduled 定时（script setup 里只做本地类型，避免导出限制） */
type PublishOutcome = "published" | "draft" | "scheduled";

const props = defineProps<{
  visible: boolean;
  isEdit: boolean;
  outcome: PublishOutcome;
  /** 定时发布时的上线时间，已格式化好的字符串 */
  scheduledTime?: string;
  postId?: string | number;
  postTitle: string;
}>();

defineEmits<{
  (e: "continue-edit"): void;
  (e: "write-another"): void;
  (e: "back-to-list"): void;
}>();

const outcomeTitle = computed(() => {
  if (props.outcome === "draft") return "已保存为草稿";
  if (props.outcome === "scheduled") return "已定时发布";
  return props.isEdit ? "更新成功" : "发布成功";
});

const outcomeSubtitle = computed(() => {
  if (props.outcome === "draft") return "文章已存入后台草稿箱，随时可以继续完善后发布。";
  if (props.outcome === "scheduled") return "文章将按计划自动上线，到点即可供访客阅读。";
  return "您的博文现已就绪并同步至生产环境。";
});

const publicUrl = computed(() => `${apiOrigin()}/post/${props.postId || ""}`);

const openPublicPage = () => {
  window.open(publicUrl.value, "_blank", "noopener");
};

const copyShareLink = () => {
  navigator.clipboard.writeText(publicUrl.value);
  message("文章公开链接已复制到剪贴板", { type: "success" });
};
</script>

<style scoped lang="scss">
.post-celebrate-dialog {
  :deep(.el-dialog__header) {
    display: none;
  }
}

.celebrate-body {
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  padding: 20px 10px 10px;

  .celebrate-badge {
    width: 64px;
    height: 64px;
    border-radius: 50%;
    background: var(--el-color-success-light-9);
    display: flex;
    align-items: center;
    justify-content: center;
    margin-bottom: 16px;

    .badge-icon {
      font-size: 38px;
      color: var(--el-color-success);
    }

    &.badge-scheduled {
      background: var(--el-color-warning-light-9);

      .badge-icon {
        color: var(--el-color-warning);
      }
    }

    &.badge-draft {
      background: var(--el-color-info-light-9);

      .badge-icon {
        color: var(--el-color-info);
      }
    }
  }

  .celebrate-title {
    font-size: 18px;
    font-weight: 700;
    color: var(--el-text-color-primary);
    margin: 0 0 6px;
  }

  .celebrate-subtitle {
    font-size: 13px;
    color: var(--el-text-color-secondary);
    margin: 0 0 20px;
  }

  .post-info-card {
    width: 100%;
    background: var(--el-fill-color-light);
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 8px;
    padding: 12px 16px;
    margin-bottom: 20px;
    text-align: left;
    display: flex;
    flex-direction: column;
    gap: 8px;

    .info-row {
      display: flex;
      align-items: center;
      font-size: 13px;

      .info-label {
        color: var(--el-text-color-secondary);
        width: 72px;
        flex-shrink: 0;
      }

      .info-value {
        color: var(--el-text-color-primary);
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
      }

      .info-link {
        font-size: 12px;
        word-break: break-all;
      }

      .draft-hint {
        color: var(--el-text-color-secondary);
      }
    }
  }

  .share-actions-row {
    display: flex;
    gap: 12px;
    margin-bottom: 24px;
  }

  .dialog-foot-nav {
    display: flex;
    align-items: center;
    gap: 8px;
    border-top: 1px solid var(--el-border-color-extra-light);
    width: 100%;
    padding-top: 14px;
    justify-content: center;

    .nav-divider {
      color: var(--el-border-color);
      font-size: 12px;
    }
  }
}
</style>
