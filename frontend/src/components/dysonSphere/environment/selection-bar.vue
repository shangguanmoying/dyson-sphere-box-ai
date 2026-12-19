<script setup lang="ts">
import {Trash2} from '@lucide/vue'
import {computed} from 'vue'

interface SelectionBarProps {
  /** 当前已勾选的资源数量 */
  readonly selectedCount: number
  /** 当前视图中可选的资源总数 */
  readonly totalCount: number
  /** 附加风险或范围说明，空字符串时不显示 */
  readonly hint?: string
  /** 是否正在执行批量删除 */
  readonly deleting?: boolean
}

const props = withDefaults(defineProps<SelectionBarProps>(), {
  hint: '',
  deleting: false,
})

const emit = defineEmits<{
  (event: 'toggle-all', checked: boolean): void
  (event: 'invert'): void
  (event: 'exit'): void
  (event: 'delete'): void
}>()

const isAllSelected = computed(() => props.totalCount > 0 && props.selectedCount === props.totalCount)
const isIndeterminate = computed(() => props.selectedCount > 0 && props.selectedCount < props.totalCount)
</script>

<template>
  <!-- ~ 批量多选操作条 -->
  <!-- * 说明：紧贴工具栏下方的全宽扁平上下文条，与界面安静扁平的视觉语言保持一致，不遮挡卡片区 -->
  <!-- * 交互：支持全选当前、反选、退出多选以及触发带二次确认的批量删除 -->
  <!-- * 依赖：依赖父页面传入选中计数与动作回调，状态展示使用等宽数字字体 -->
  <!-- * 边界：删除进行中禁用勾选与退出，避免并发改变本次目标集合 -->
  <div class="selection-bar" role="region" aria-label="批量多选操作栏">
    <div class="selection-bar-left">
      <n-checkbox
        size="small"
        :checked="isAllSelected"
        :indeterminate="isIndeterminate"
        :disabled="deleting || totalCount === 0"
        @update:checked="emit('toggle-all', $event)"
      >
        全选当前
      </n-checkbox>

      <span class="selection-bar-count">
        已选 <strong>{{ selectedCount }}</strong> / {{ totalCount }} 项
      </span>

      <span v-if="hint" class="selection-bar-hint">{{ hint }}</span>
    </div>

    <div class="selection-bar-actions">
      <n-button
        size="tiny"
        quaternary
        :disabled="deleting || totalCount === 0"
        @click="emit('invert')"
      >
        反选
      </n-button>
      <n-button
        size="tiny"
        quaternary
        :disabled="deleting"
        @click="emit('exit')"
      >
        退出多选
      </n-button>
      <n-button
        size="small"
        type="error"
        :disabled="selectedCount === 0 || deleting"
        :loading="deleting"
        @click="emit('delete')"
      >
        <template #icon><Trash2 :size="13" :stroke-width="1.9" /></template>
        删除所选 ({{ selectedCount }})
      </n-button>
    </div>
  </div>
</template>

<style scoped lang="scss">
.selection-bar {
  display: flex;
  min-height: 40px;
  flex-shrink: 0;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px 14px;
  padding: 6px var(--ds-page-padding-x);
  border-top: 1px solid var(--ds-border-subtle);
  border-bottom: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel-elevated);
}

.selection-bar-left {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
}

.selection-bar-count {
  color: var(--ds-text-secondary);
  font-family: var(--ds-font-display);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;

  strong {
    color: var(--ds-text-primary);
    font-weight: 700;
  }
}

.selection-bar-hint {
  color: var(--ds-text-muted);
  font-size: 12px;
}

.selection-bar-actions {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  gap: 6px;
}
</style>
