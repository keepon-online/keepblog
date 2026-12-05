<template>
  <DropdownToolbar
    title="AI 助手"
    :visible="visible"
    :on-change="(v: boolean) => emit('update:visible', v)"
  >
    <template #trigger>
      <span class="ai-toolbar-trigger">✨ AI</span>
    </template>
    <template #overlay>
      <ul class="ai-menu-overlay">
        <!-- 自由指令输入框（Ask AI） -->
        <li class="ai-menu-custom-box" @click.stop>
          <div class="ai-custom-prompt-wrap">
            <el-input
              v-model="promptModel"
              size="small"
              placeholder="对选中内容提要求（Enter发送）"
              clearable
              :disabled="quotaExhausted"
              @keydown.enter.stop="onSend"
            >
              <template #suffix>
                <el-icon
                  class="ai-send-icon"
                  :class="{ active: !!customPrompt.trim() }"
                  @click.stop="onSend"
                >
                  <Promotion />
                </el-icon>
              </template>
            </el-input>
            <div class="ai-quick-tags">
              <span
                v-for="tag in aiQuickPromptTags"
                :key="tag"
                class="ai-quick-tag"
                @click.stop="onQuickTag(tag)"
              >
                {{ tag }}
              </span>
            </div>
          </div>
        </li>
        <li
          v-for="m in textMenu"
          :key="m.value"
          :class="{ disabled: quotaExhausted }"
          @click="emit('select', m)"
        >
          {{ m.label }}
        </li>
        <li class="ai-menu-divider" />
        <li class="ai-menu-section-header">
          <span class="ai-section-title">💻 代码块助手</span>
        </li>
        <li
          v-for="c in codeMenu"
          :key="c.value"
          :class="{ disabled: quotaExhausted }"
          @click="emit('select-code', c)"
        >
          {{ c.label }}
        </li>
        <li class="ai-menu-divider" />
        <li
          v-if="modelOptions.length > 1"
          class="ai-menu-models"
          @click.stop
        >
          <span class="ai-menu-quota">模型</span>
          <div class="ai-model-chips">
            <span
              v-for="mo in modelOptions"
              :key="mo.name"
              class="ai-model-chip"
              :class="{
                active: (currentModel || 'default') === mo.name
              }"
              :title="mo.model"
              @click="emit('update:currentModel', mo.name)"
            >
              {{ mo.name === "default" ? mo.model : mo.name }}
            </span>
          </div>
        </li>
        <li
          class="ai-menu-action"
          @click="emit('open-templates')"
        >
          自定义指令模板
        </li>
        <li v-if="quotaText" class="ai-menu-quota">
          {{ quotaText }}
        </li>
      </ul>
    </template>
  </DropdownToolbar>
</template>

<script setup lang="ts">
import { computed } from "vue";
import { DropdownToolbar } from "md-editor-v3";
import { Promotion } from "@element-plus/icons-vue";
import { aiQuickPromptTags } from "../hooks/useAiMenu";

const props = defineProps<{
  visible: boolean;
  customPrompt: string;
  textMenu: Array<{ label: string; value: string }>;
  codeMenu: Array<{ label: string; value: string }>;
  modelOptions: Array<{ name: string; model: string }>;
  currentModel: string;
  quotaExhausted: boolean;
  quotaText: string;
}>();

const emit = defineEmits<{
  (e: "update:visible", v: boolean): void;
  (e: "update:customPrompt", v: string): void;
  (e: "select", item: { label: string; value: string }): void;
  (e: "select-code", item: { label: string; value: string }): void;
  (e: "update:currentModel", name: string): void;
  (e: "open-templates"): void;
  (e: "send", prompt: string): void;
}>();

// 输入框经 props 单向持有：内容由父级 v-model 真正保存，这里只负责回传
const promptModel = computed({
  get: () => props.customPrompt,
  set: value => emit("update:customPrompt", value)
});

// Enter 与发送图标都把当前输入内容交回父级发起请求
const onSend = () => emit("send", props.customPrompt);

// 快捷标签：先回填输入框内容，再立即按该内容发送
const onQuickTag = (tag: string) => {
  emit("update:customPrompt", tag);
  emit("send", tag);
};
</script>

<style scoped lang="scss">
.ai-toolbar-trigger {
  font-weight: 600;
  color: var(--el-color-primary);
  cursor: pointer;
}

.ai-menu-overlay {
  list-style: none;
  padding: 6px 0;
  margin: 0;
  min-width: 240px;

  li {
    padding: 7px 14px;
    font-size: 13px;
    color: var(--el-text-color-primary);
    cursor: pointer;
    transition: background 0.15s ease;

    &:hover:not(.disabled):not(.ai-menu-custom-box):not(.ai-menu-section-header):not(.ai-menu-models) {
      background: var(--el-fill-color-light);
      color: var(--el-color-primary);
    }

    &.disabled {
      color: var(--el-text-color-disabled);
      cursor: not-allowed;
    }
  }

  .ai-menu-custom-box {
    padding: 8px 12px 10px;
    cursor: default;

    .ai-custom-prompt-wrap {
      display: flex;
      flex-direction: column;
      gap: 6px;

      .ai-send-icon {
        cursor: pointer;
        color: var(--el-text-color-placeholder);
        &.active {
          color: var(--el-color-primary);
        }
      }

      .ai-quick-tags {
        display: flex;
        flex-wrap: wrap;
        gap: 4px;

        .ai-quick-tag {
          font-size: 10px;
          padding: 1px 6px;
          border-radius: 3px;
          background: var(--el-fill-color);
          color: var(--el-text-color-secondary);
          cursor: pointer;

          &:hover {
            background: var(--el-color-primary-light-9);
            color: var(--el-color-primary);
          }
        }
      }
    }
  }

  .ai-menu-divider {
    height: 1px;
    padding: 0;
    margin: 4px 0;
    background: var(--el-border-color-extra-light);
  }

  .ai-menu-section-header {
    padding: 4px 14px;
    font-size: 11px;
    font-weight: 600;
    color: var(--el-text-color-placeholder);
    cursor: default;
  }

  .ai-menu-models {
    padding: 6px 14px;
    cursor: default;
    display: flex;
    align-items: center;
    justify-content: space-between;

    .ai-model-chips {
      display: flex;
      gap: 4px;

      .ai-model-chip {
        font-size: 10px;
        padding: 1px 6px;
        border-radius: 3px;
        background: var(--el-fill-color);
        color: var(--el-text-color-secondary);
        cursor: pointer;

        &.active {
          background: var(--el-color-primary-light-8);
          color: var(--el-color-primary);
          font-weight: 600;
        }
      }
    }
  }

  .ai-menu-action {
    font-size: 12px;
    color: var(--el-color-primary);
  }

  .ai-menu-quota {
    font-size: 11px;
    color: var(--el-text-color-placeholder);
    padding: 4px 14px;
    cursor: default;
  }
}
</style>
