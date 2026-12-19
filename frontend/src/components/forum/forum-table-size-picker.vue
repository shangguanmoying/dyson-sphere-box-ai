<script setup lang="ts">
import {computed, ref} from 'vue'

// =============== 表格尺寸选择器（网格可视化 + 行列输入） ===============
// 说明：随工具栏表格按钮的弹出层展示，鼠标悬停网格预览尺寸，点击直接插入；也可在下方输入行列数后确认。
// 边界：网格固定 10 × 10 便于快速点选，自定义输入上限 20；本组件只负责产出行列数，插入动作由父组件执行。

const GRID_ROWS = 10
const GRID_COLS = 10
const MAX_INPUT = 20

const props = defineProps<{
  readonly disabled?: boolean
}>()

const emit = defineEmits<{
  (event: 'select', size: {rows: number; cols: number}): void
}>()

const inputRows = ref<number | null>(3)
const inputCols = ref<number | null>(3)
const hover = ref<{rows: number; cols: number} | null>(null)

const cells = Array.from({length: GRID_ROWS * GRID_COLS}, (_, index) => ({
  key: index,
  row: Math.floor(index / GRID_COLS) + 1,
  col: (index % GRID_COLS) + 1,
}))

const previewRows = computed(() => hover.value?.rows ?? normalize(inputRows.value))
const previewCols = computed(() => hover.value?.cols ?? normalize(inputCols.value))

function normalize(value: number | null): number {
  if (!value || !Number.isFinite(value)) return 1
  return Math.min(MAX_INPUT, Math.max(1, Math.trunc(value)))
}

function isActive(cell: {row: number; col: number}): boolean {
  return cell.row <= previewRows.value && cell.col <= previewCols.value
}

function previewSize(rows: number, cols: number): void {
  if (props.disabled) return
  hover.value = {rows, cols}
}

function selectSize(rows: number, cols: number): void {
  if (props.disabled) return
  hover.value = null
  inputRows.value = rows
  inputCols.value = cols
  emit('select', {rows, cols})
}

function confirmInput(): void {
  if (props.disabled) return
  hover.value = null
  emit('select', {rows: normalize(inputRows.value), cols: normalize(inputCols.value)})
}
</script>

<template>
  <div class="table-size-picker">
    <div class="picker-head">
      <span>插入表格</span>
      <span class="picker-size">{{ previewRows }} 行 × {{ previewCols }} 列</span>
    </div>

    <div class="picker-grid" @mouseleave="hover = null">
      <button
        v-for="cell in cells"
        :key="cell.key"
        type="button"
        class="picker-cell"
        :class="{'is-active': isActive(cell)}"
        :disabled="disabled"
        tabindex="-1"
        :aria-label="`${cell.row} 行 ${cell.col} 列`"
        @mouseenter="previewSize(cell.row, cell.col)"
        @click="selectSize(cell.row, cell.col)"
      />
    </div>

    <div class="picker-divider" aria-hidden="true" />

    <div class="picker-custom">
      <n-input-number
        v-model:value="inputRows"
        :min="1"
        :max="MAX_INPUT"
        :show-button="false"
        :disabled="disabled"
        :input-props="{'aria-label': '行数'}"
        size="small"
        @keyup.enter="confirmInput"
      />
      <span class="picker-x" aria-hidden="true">×</span>
      <n-input-number
        v-model:value="inputCols"
        :min="1"
        :max="MAX_INPUT"
        :show-button="false"
        :disabled="disabled"
        :input-props="{'aria-label': '列数'}"
        size="small"
        @keyup.enter="confirmInput"
      />
      <n-button type="primary" size="small" :disabled="disabled" @click="confirmInput">
        插入
      </n-button>
    </div>
  </div>
</template>

<style scoped lang="scss">
.picker-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 6px;
  font-size: 12px;
  color: var(--ds-text-primary);
}

.picker-size {
  color: var(--ds-text-secondary);
  font-variant-numeric: tabular-nums;
}

.picker-grid {
  display: grid;
  grid-template-columns: repeat(10, 1fr);
  gap: 3px;
}

.picker-grid .picker-cell {
  width: 100%;
  aspect-ratio: 1;
  padding: 0;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  background: var(--ds-bg-panel);
  cursor: pointer;

  &.is-active {
    border-color: var(--ds-brand);
    background: var(--ds-active-bg);
  }
}

.picker-divider {
  height: 1px;
  margin: 10px 0;
  background: var(--ds-border-subtle);
}

.picker-custom {
  display: flex;
  align-items: center;
  gap: 6px;

  :deep(.n-input-number) {
    width: 60px;
  }
}

.picker-x {
  font-size: 12px;
  color: var(--ds-text-muted);
}

</style>
