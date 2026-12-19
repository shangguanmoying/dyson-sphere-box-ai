<script setup lang="ts">
import {Check, ChevronDown} from '@lucide/vue'
import {nextTick, ref} from 'vue'
import {FORUM_TEXT_FONT_LABELS, type ForumTextStyle} from '../../utils/forum-text-style'

// 职责：提供按字族分类的 10 套实时预览，省略值表示继承默认黑体。
defineProps<{
  readonly value: ForumTextStyle['fontFamily']
  readonly disabled?: boolean
  readonly placement?: 'top-start' | 'bottom-start'
}>()
const emit = defineEmits<{select: [font: ForumTextStyle['fontFamily']]}>()
const open = ref(false)
const trigger = ref<HTMLButtonElement | null>(null)
const panel = ref<HTMLElement | null>(null)
const fontGroups = [
  {label: '经典文档', options: [undefined, 'serif', 'kai', 'fangsong', 'rounded', 'mono']},
  {label: '未来专题', options: ['scifi', 'cyber', 'mecha', 'pixel']},
] as const

function select(font: ForumTextStyle['fontFamily']): void {
  open.value = false
  emit('select', font)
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
  <!-- ~ 字族下拉。用协议字体同时呈现中文名称和拉丁字形示例。 -->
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
        class="forum-style-trigger font-trigger"
        type="button"
        :disabled="disabled"
        :aria-expanded="open"
        aria-haspopup="dialog"
        :aria-label="`选择字体，当前${value ? FORUM_TEXT_FONT_LABELS[value] : '默认黑体'}`"
        title="选择字体"
        @mousedown.prevent
        @click="focusOptions"
      >
        <span>{{ value ? FORUM_TEXT_FONT_LABELS[value] : '默认黑体' }}</span>
        <ChevronDown :size="11" aria-hidden="true" />
      </button>
    </template>

    <div ref="panel" class="forum-style-options font-panel" role="dialog" aria-label="选择字体" @keydown.esc.stop.prevent="close">
      <section v-for="group in fontGroups" :key="group.label" class="font-group" :aria-label="group.label">
        <p>{{ group.label }}</p>
        <button
          v-for="font in group.options"
          :key="font ?? 'default'"
          class="font-option"
          type="button"
          :aria-pressed="value === font"
          @mousedown.prevent
          @click="select(font)"
        >
          <span class="font-example" :data-forum-font="font">
            <span>{{ font ? FORUM_TEXT_FONT_LABELS[font] : '默认黑体' }}</span>
            <span class="font-latin" aria-hidden="true">Aa</span>
          </span>
          <Check v-if="value === font" :size="13" class="font-check" aria-hidden="true" />
        </button>
      </section>
    </div>
  </n-popover>
</template>

<style scoped lang="scss">
.font-trigger {
  min-width: 76px;
  justify-content: space-between;
  padding-inline: 6px;
  font-size: 12px;
}

.font-panel {
  width: 172px;
  max-height: min(360px, 75vh);
  overflow-y: auto;
  padding: 5px;
}

.font-group + .font-group {
  margin-top: 4px;
  padding-top: 4px;
  border-top: 1px solid var(--ds-border-subtle);
}

.font-group p {
  margin: 1px 6px 3px;
  color: var(--ds-text-secondary);
  font-size: 11px;
}

.font-option {
  display: grid;
  grid-template-columns: 1fr 13px;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-height: 26px;
  padding: 2px 6px;
  border-radius: 4px;
  text-align: left;
  font-size: 13px;
}

.font-option[aria-pressed='true'] { background-color: var(--ds-active-bg); }
.font-example { display: flex; justify-content: space-between; align-items: baseline; }
.font-latin { color: var(--ds-text-secondary); }
.font-check { color: var(--ds-brand); }
</style>
