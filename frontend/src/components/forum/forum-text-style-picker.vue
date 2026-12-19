<script setup lang="ts">
import {ChevronDown, CircleOff} from '@lucide/vue'
import {nextTick, ref} from 'vue'
import {
  FORUM_TEXT_BACKGROUND_LABELS,
  FORUM_TEXT_COLOR_LABELS,
  FORUM_TEXT_GRADIENT_LABELS,
  type ForumTextStyle,
  type ForumTextStyleChange,
} from '../../utils/forum-text-style'

// 职责：在同一面板选择文字前景与高亮底色，样本沿用正文色板。
defineProps<{
  readonly value: ForumTextStyle
  readonly disabled?: boolean
  readonly placement?: 'top-start' | 'bottom-start'
}>()
const emit = defineEmits<{select: [change: ForumTextStyleChange]}>()
const open = ref(false)
const trigger = ref<HTMLButtonElement | null>(null)
const panel = ref<HTMLElement | null>(null)

function select(change: ForumTextStyleChange): void {
  open.value = false
  emit('select', change)
}

function close(): void {
  open.value = false
  trigger.value?.focus()
}

function focusOptions(event: MouseEvent): void {
  if (event.detail !== 0) return
  void nextTick(() => {
    if (open.value) panel.value?.querySelector<HTMLButtonElement>('button')?.focus()
  })
}
</script>

<template>
  <!-- ~ 字色、渐变与高亮底色面板。鼠标操作保留正文选区，键盘可聚焦所有按钮。 -->
  <n-popover
    v-model:show="open"
    trigger="click"
    :placement="placement ?? 'bottom-start'"
    :disabled="disabled"
    :show-arrow="false"
    :raw="true"
    :z-index="2100"
  >
    <template #trigger>
      <button
        ref="trigger"
        class="forum-style-trigger"
        type="button"
        :disabled="disabled"
        :aria-expanded="open"
        aria-haspopup="dialog"
        aria-label="文字颜色、渐变与背景"
        title="文字颜色、渐变与背景"
        @mousedown.prevent
        @click="focusOptions"
      >
        <span class="style-trigger-glyph" aria-hidden="true">
          A
          <span class="style-trigger-line" :data-forum-color="value.color" :data-forum-gradient="value.gradient" />
        </span>
        <ChevronDown :size="11" aria-hidden="true" />
      </button>
    </template>

    <div ref="panel" class="forum-style-options swatch-panel" role="dialog" aria-label="文字样式" @keydown.esc.stop.prevent="close">
      <section class="swatch-section" aria-label="文字颜色">
        <p>文字颜色</p>
        <div class="swatch-row">
          <button
            class="style-swatch"
            type="button"
            :aria-pressed="!value.color && !value.gradient"
            title="默认文字颜色"
            aria-label="默认文字颜色"
            @mousedown.prevent
            @click="select({color: undefined, gradient: undefined})"
          ><CircleOff :size="13" /></button>
          <button
            v-for="(label, color) in FORUM_TEXT_COLOR_LABELS"
            :key="color"
            class="style-swatch"
            type="button"
            :aria-pressed="value.color === color"
            :title="label"
            :aria-label="label"
            @mousedown.prevent
            @click="select({color})"
          ><span class="color-sample" :data-forum-color="color" /></button>
        </div>
      </section>

      <section class="swatch-section" aria-label="渐变文字">
        <p>渐变文字</p>
        <div class="swatch-row">
          <button
            v-for="(label, gradient) in FORUM_TEXT_GRADIENT_LABELS"
            :key="gradient"
            class="style-swatch"
            type="button"
            :aria-pressed="value.gradient === gradient"
            :title="label"
            :aria-label="label"
            @mousedown.prevent
            @click="select({gradient})"
          ><span class="forum-text-style-gradient gradient-sample" :data-forum-gradient="gradient">A</span></button>
        </div>
      </section>

      <section class="swatch-section" aria-label="字体背景">
        <p>字体背景</p>
        <div class="swatch-row">
          <button
            class="style-swatch"
            type="button"
            :aria-pressed="!value.background"
            title="无背景"
            aria-label="无背景"
            @mousedown.prevent
            @click="select({background: undefined})"
          ><CircleOff :size="13" /></button>
          <button
            v-for="(label, background) in FORUM_TEXT_BACKGROUND_LABELS"
            :key="background"
            class="style-swatch"
            type="button"
            :aria-pressed="value.background === background"
            :title="label"
            :aria-label="label"
            @mousedown.prevent
            @click="select({background})"
          ><span class="background-sample" :data-forum-bg="background" /></button>
        </div>
      </section>

      <button class="style-clear" type="button" @mousedown.prevent @click="select(null)">清除文字样式</button>
    </div>
  </n-popover>
</template>

<style scoped lang="scss">
.style-trigger-glyph {
  display: grid;
  gap: 1px;
  font-size: 14px;
  font-weight: 700;
  line-height: 1;
}

.style-trigger-line {
  width: 13px;
  height: 2px;
  border-radius: 2px;
  background: var(--forum-text-gradient, var(--forum-text-color, currentColor));
}

.swatch-panel { padding: 8px; }
.swatch-section + .swatch-section { margin-top: 8px; }
.swatch-section p {
  margin: 0 2px 4px;
  color: var(--ds-text-secondary);
  font-size: 12px;
}

.swatch-row { display: flex; gap: 2px; }

.style-swatch {
  display: grid;
  width: 23px;
  height: 23px;
  place-items: center;
  border: 1px solid transparent;
  border-radius: 4px;
  color: var(--ds-text-secondary);
}

.style-swatch[aria-pressed='true'] { border-color: var(--ds-brand); }

.color-sample,
.background-sample {
  width: 13px;
  height: 13px;
  border-radius: 2px;
}

.color-sample { background-color: var(--forum-text-color); }
.background-sample {
  background-color: var(--forum-text-bg);
  border: 1px solid var(--ds-border-default);
}

.gradient-sample { font-size: 15px; font-weight: 700; line-height: 1; }
.style-clear {
  width: 100%;
  margin-top: 8px;
  padding: 5px 6px 3px;
  border-top: 1px solid var(--ds-border-subtle);
  color: var(--ds-text-secondary);
  text-align: left;
  font-size: 12px;
}
</style>
