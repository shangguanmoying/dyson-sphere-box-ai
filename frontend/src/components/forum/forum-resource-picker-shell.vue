<script setup lang="ts">
import {X} from '@lucide/vue'

// =============== 论坛资源选择统一无壳层指令面板 ===============
// 说明：统一承载视频、蓝图、模组与存档四个资源选择容器，彻底替代厚重的 card 弹窗与嵌套边框。
// 交互：顶部融合标题、下划线模式切换与关闭按钮；内容区由细线分割命令条、列表/表单与底部检视操作栏；支持 Esc 关闭。
// 边界：closeDisabled 为 true 时（如异步解析或本地文件选择期间）阻止遮罩点击与 Esc 关闭，防止状态撕裂。

export interface ResourcePickerTabItem {
  readonly key: string
  readonly label: string
  readonly count?: number
}

const props = withDefaults(defineProps<{
  readonly show: boolean
  readonly title: string
  readonly size?: 'standard' | 'compact' | 'wide'
  readonly tabs?: readonly ResourcePickerTabItem[]
  readonly activeTab?: string
  readonly closeDisabled?: boolean
}>(), {
  size: 'standard',
  tabs: undefined,
  activeTab: '',
  closeDisabled: false,
})

const emit = defineEmits<{
  (event: 'update:show', value: boolean): void
  (event: 'update:activeTab', key: string): void
}>()

function handleUpdateShow(next: boolean): void {
  if (!next && props.closeDisabled) return
  emit('update:show', next)
}
</script>

<template>
  <!-- ~ 论坛资源统一指令面板外壳 -->
  <!-- * 说明：采用单一 1px 轮廓与水平细线分层（顶栏 / 命令条 / 列表主体 / 检视条 / 底栏），契合编辑器与日夜深空主题 -->
  <!-- * 交互：透传 Naive UI Modal 遮罩、焦点管理与过渡；禁用态下锁定关闭 -->
  <!-- * 依赖：全局 --ds-* 色彩与字体 Token -->
  <!-- * 边界：窄视口下自适应至 94vw 并保持主内容内部滚动，不产生横向溢出 -->
  <n-modal
    :show="show"
    :auto-focus="false"
    :mask-closable="!closeDisabled"
    :close-on-esc="!closeDisabled"
    transform-origin="center"
    @update:show="handleUpdateShow"
  >
    <div
      class="ds-resource-picker"
      :class="`is-${size}`"
      role="dialog"
      aria-modal="true"
      :aria-label="title"
    >
      <!-- 顶部结构头：图标 + 标题 + 模式切换 + 关闭 -->
      <header class="picker-head">
        <div class="picker-head-lead">
          <span v-if="$slots.icon" class="picker-head-icon" aria-hidden="true">
            <slot name="icon" />
          </span>
          <h2 class="picker-head-title">{{ title }}</h2>
        </div>

        <template v-if="tabs && tabs.length > 0">
          <span class="picker-head-sep" aria-hidden="true" />
          <div class="picker-tabs" role="tablist" :aria-label="`${title}模式`">
            <button
              v-for="tab in tabs"
              :key="tab.key"
              type="button"
              role="tab"
              class="picker-tab"
              :class="{'is-active': activeTab === tab.key}"
              :aria-selected="activeTab === tab.key"
              @click="emit('update:activeTab', tab.key)"
            >
              <span>{{ tab.label }}</span>
              <span v-if="typeof tab.count === 'number' && tab.count > 0" class="picker-tab-count type-mono">
                {{ tab.count }}
              </span>
            </button>
          </div>
        </template>

        <div class="picker-head-tail">
          <slot name="header-extra" />
          <button
            type="button"
            class="picker-close-btn"
            title="关闭 (Esc)"
            aria-label="关闭弹窗"
            :disabled="closeDisabled"
            @click="handleUpdateShow(false)"
          >
            <X :size="15" :stroke-width="1.9" />
          </button>
        </div>
      </header>

      <!-- 命令检索条与路径细条插槽 -->
      <slot name="command" />
      <slot name="subbar" />

      <!-- 主内容区（文件浏览器列表 / 表单 / 视频预览） -->
      <div class="picker-body">
        <slot />
      </div>

      <!-- 底部检视条插槽 -->
      <slot name="inspector" />

      <!-- 底部停靠操作栏 -->
      <footer v-if="$slots['footer-left'] || $slots['footer-hint'] || $slots['footer-right']" class="picker-footer">
        <div class="picker-footer-left">
          <slot name="footer-left" />
        </div>
        <div v-if="$slots['footer-hint']" class="picker-footer-hint">
          <slot name="footer-hint" />
        </div>
        <div class="picker-footer-right">
          <slot name="footer-right" />
        </div>
      </footer>
    </div>
  </n-modal>
</template>

<style scoped lang="scss">
.ds-resource-picker {
  display: flex;
  flex-direction: column;
  width: min(94vw, 640px);
  max-height: min(84vh, 620px);
  border: 1px solid var(--ds-border-default);
  border-radius: 6px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-primary);
  box-shadow: 0 20px 48px rgb(0 0 0 / 0.16), 0 2px 8px rgb(0 0 0 / 0.06);
  overflow: hidden;
  outline: none;

  &.is-compact {
    width: min(94vw, 520px);
  }

  &.is-wide {
    width: min(94vw, 760px);
    max-height: min(88vh, 700px);
  }
}

:root[data-theme='dark'] .ds-resource-picker {
  box-shadow: 0 24px 64px rgb(0 0 0 / 0.56), 0 2px 10px rgb(0 0 0 / 0.28);
}

.picker-head {
  display: flex;
  align-items: stretch;
  gap: 12px;
  height: 44px;
  padding: 0 10px 0 16px;
  border-bottom: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel-elevated);
  flex-shrink: 0;
  user-select: none;
}

.picker-head-lead {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  flex-shrink: 0;
}

.picker-head-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--ds-text-secondary);
}

.picker-head-title {
  margin: 0;
  font-size: 13.5px;
  font-weight: 700;
  line-height: 1;
  color: var(--ds-text-primary);
}

.picker-head-sep {
  align-self: center;
  width: 1px;
  height: 14px;
  background: var(--ds-border-default);
  flex-shrink: 0;
}

.picker-tabs {
  display: inline-flex;
  align-items: stretch;
  gap: 4px;
  min-width: 0;
}

.picker-tab {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 0 8px;
  border: none;
  background: transparent;
  color: var(--ds-text-muted);
  font: inherit;
  font-size: 12.5px;
  font-weight: 500;
  cursor: pointer;
  white-space: nowrap;
  transition: color 130ms ease;

  &:hover {
    color: var(--ds-text-primary);
  }

  &.is-active {
    color: var(--ds-text-primary);
    font-weight: 600;

    &::after {
      content: '';
      position: absolute;
      left: 6px;
      right: 6px;
      bottom: 0;
      height: 2px;
      border-radius: 1px 1px 0 0;
      background: var(--ds-brand);
    }
  }
}

.picker-tab-count {
  font-size: 11px;
  font-weight: 500;
  color: var(--ds-text-muted);
  font-variant-numeric: tabular-nums;
}

.picker-head-tail {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
  flex-shrink: 0;
}

.picker-close-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  padding: 0;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
  transition: background-color 130ms ease, color 130ms ease;

  &:hover:not(:disabled) {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &:focus-visible {
    outline: 1.5px solid var(--ds-brand);
    outline-offset: -1.5px;
  }

  &:disabled {
    opacity: 0.4;
    cursor: not-allowed;
  }
}

.picker-body {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  overflow: hidden;
}

.picker-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  min-height: 46px;
  padding: 8px 14px;
  border-top: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel-elevated);
  flex-shrink: 0;
  user-select: none;
}

.picker-footer-left,
.picker-footer-right {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.picker-footer-hint {
  display: inline-flex;
  align-items: center;
  margin-right: auto;
  margin-left: 6px;
}

@media (max-width: 560px) {
  .picker-head {
    gap: 8px;
    padding: 0 8px 0 12px;
  }

  .picker-footer {
    flex-wrap: wrap;
    padding: 8px 12px;
  }

  .picker-footer-hint {
    display: none;
  }

  .picker-footer-right {
    margin-left: auto;
  }
}
</style>
