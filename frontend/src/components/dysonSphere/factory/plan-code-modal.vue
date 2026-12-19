<script setup lang="ts">
import {Check, Copy, FileUp, RefreshCw} from '@lucide/vue'
import {computed, onBeforeUnmount, ref, watch} from 'vue'
import type {QuantWorkspace} from '../../../composables/dysonSphere/useQuantWorkspace'
import {isWorkspacePlanCode} from '../../../pages/services/dysonSphere/factory'

// =============== 量化方案分享编码弹窗 ===============
// 职责：展示与复制后端生成的紧凑方案编码（DSBPLAN:1:...），并提供同页导入编码并重新解析量化的入口。
// 边界：不自行编解码或修改工作区底层结构，所有校验与求解委托 useQuantWorkspace 与 Go factory 服务。

const props = defineProps<{w: QuantWorkspace}>()

const fileInput = ref<HTMLInputElement | null>(null)
const copied = ref(false)
let copiedTimer: number | undefined

const modeLabelMap: Record<number, string> = {
  1: '机器直连带',
  2: '物流配送器',
  3: '行星内物流塔',
  4: '星际物流塔',
}

const summaryChips = computed(() => {
  const chips: string[] = []
  if (props.w.targets.length) chips.push(`${props.w.targets.length} 项期望目标`)
  if (props.w.fixedSupplies.length) chips.push(`${props.w.fixedSupplies.length} 项定量输入`)
  if (props.w.pinnedRecipes.length) chips.push(`${props.w.pinnedRecipes.length} 条锁定产线`)
  if (props.w.extensions.length) chips.push(`${props.w.extensions.length} 项扩展配方`)
  if (props.w.deliverItemIds.length) chips.push(`${props.w.deliverItemIds.length} 项多级出口`)
  chips.push(props.w.density === 'dense' ? '超密度布局' : '普通布局')
  chips.push(modeLabelMap[props.w.mode] ?? '机器直连带')
  return chips
})

const trimmedImport = computed(() => props.w.planCodeImportText.replace(/^\uFEFF/, '').trim())
const importLooksLikePlan = computed(() => isWorkspacePlanCode(trimmedImport.value))
const importLooksLikeBlueprint = computed(() => trimmedImport.value.startsWith('BLUEPRINT:'))
const compactImportLength = computed(() => trimmedImport.value.replace(/\s+/g, '').length)

const switchTab = (tab: 'export' | 'import'): void => {
  if (props.w.planCodeTab === tab) return
  props.w.planCodeTab = tab
  props.w.planCodeError = null
  if (tab === 'export' && !props.w.planCodeText) {
    void props.w.encodePlanCode()
  }
}

const selectAllCode = (event: FocusEvent | MouseEvent): void => {
  const target = event.target as HTMLTextAreaElement | null
  if (target && typeof target.select === 'function') target.select()
}

const handleCopy = async (): Promise<void> => {
  if (!await props.w.copyPlanCode()) return
  copied.value = true
  window.clearTimeout(copiedTimer)
  copiedTimer = window.setTimeout(() => { copied.value = false }, 2000)
}

const handleImportFile = async (event: Event): Promise<void> => {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  if (file.size > 1024 * 1024) {
    props.w.planCodeError = {code: 'PLAN_E_TOO_LARGE', message: '方案编码文件超过 1 MiB'}
    return
  }
  props.w.planCodeError = null
  props.w.planCodeImportText = (await file.text()).trim()
}

const handoffToBlueprintImport = (): void => {
  props.w.importText = trimmedImport.value
  props.w.planCodeImportText = ''
  props.w.planCodeError = null
  props.w.planCodeVisible = false
  props.w.importVisible = true
}

watch(() => props.w.planCodeVisible, visible => {
  if (!visible) {
    copied.value = false
    window.clearTimeout(copiedTimer)
  }
})

onBeforeUnmount(() => window.clearTimeout(copiedTimer))
</script>

<template>
  <!-- ~ 量化方案分享编码弹窗 -->
  <!-- * 说明：双页签统一承载「导出分享编码」与「导入方案编码」，简化原繁杂 JSON 导出体验 -->
  <!-- * 交互：点击导出自动生成紧凑 DSBPLAN:1:... 编码并支持一键复制；切至导入页粘贴编码即可重新解析量化 -->
  <n-modal v-model:show="w.planCodeVisible" preset="card" class="plan-code-modal" style="width: min(600px, 92vw)">
    <template #header>
      <div class="modal-head">
        <span>方案编码</span>
        <div class="tab-seg" role="tablist" aria-label="方案编码操作">
          <button type="button" role="tab" :class="{'is-active': w.planCodeTab === 'export'}" :aria-selected="w.planCodeTab === 'export'" @click="switchTab('export')">导出分享</button>
          <button type="button" role="tab" :class="{'is-active': w.planCodeTab === 'import'}" :aria-selected="w.planCodeTab === 'import'" @click="switchTab('import')">导入编码</button>
        </div>
      </div>
    </template>

    <!-- 导出分享页 -->
    <div v-if="w.planCodeTab === 'export'" class="tab-body">
      <p class="desc">仅保存量化输入与布局参数（不含冗长中间计算结果），可复制整段编码分享，对方在本页导入即可完整还原并重新求解。</p>
      <div class="summary-bar">
        <!-- 摘要随量化输入更新，方案名称仍由编码单独保存。 -->
        <span class="summary-name" :title="w.autoName">{{ w.autoName }}</span>
        <span v-for="chip in summaryChips" :key="chip" class="summary-chip">{{ chip }}</span>
        <span v-if="w.planCodeText" class="summary-chip is-accent type-display">{{ w.planCodeText.length }} 字符</span>
      </div>
      <div class="code-box">
        <n-input
          :value="w.planCodeText"
          type="textarea"
          readonly
          :rows="5"
          class="type-mono"
          :placeholder="w.planCodeEncoding ? '正在校验并生成紧凑方案编码…' : '暂无可用方案编码'"
          @focus="selectAllCode"
          @click="selectAllCode"
        />
      </div>
      <n-alert v-if="w.planCodeError" type="error" :bordered="false" class="code-alert">
        {{ w.planCodeError.message }}
        <template v-if="w.planCodeError.suggestion">（{{ w.planCodeError.suggestion }}）</template>
      </n-alert>
      <div class="modal-actions">
        <n-button size="small" quaternary :loading="w.planCodeEncoding" @click="w.encodePlanCode">
          <template #icon><RefreshCw :size="14" /></template>重新生成
        </n-button>
        <n-button size="small" type="primary" :disabled="!w.planCodeText || w.planCodeEncoding" @click="handleCopy">
          <template #icon><Check v-if="copied" :size="14" /><Copy v-else :size="14" /></template>
          {{ copied ? '已复制编码' : '复制方案编码' }}
        </n-button>
      </div>
    </div>

    <!-- 导入编码页 -->
    <div v-else class="tab-body">
      <p class="desc">粘贴 <code>DSBPLAN:1:...</code> 方案编码，自动恢复目标产量、配方/设备/喷涂覆盖、外供与布局参数，并立即重新求解量化图。</p>
      <n-input
        v-model:value="w.planCodeImportText"
        type="textarea"
        :rows="5"
        class="type-mono"
        placeholder="粘贴 DSBPLAN:1:... 方案编码（支持包含换行或空格）"
        @update:value="w.planCodeError = null"
      />
      <div v-if="trimmedImport" class="detect-bar">
        <span v-if="importLooksLikePlan" class="detect-pill is-ok">已识别方案编码 · {{ compactImportLength }} 字符</span>
        <template v-else-if="importLooksLikeBlueprint">
          <span class="detect-pill is-warn">检测到游戏蓝图串（BLUEPRINT:），请使用蓝图反算导入</span>
          <n-button size="tiny" quaternary type="primary" @click="handoffToBlueprintImport">转去导入反算</n-button>
        </template>
        <span v-else class="detect-pill is-muted">编码应以 DSBPLAN:1: 开头</span>
      </div>
      <n-alert v-if="w.planCodeError" type="error" :bordered="false" class="code-alert">
        {{ w.planCodeError.message }}
        <template v-if="w.planCodeError.suggestion">（{{ w.planCodeError.suggestion }}）</template>
      </n-alert>
      <div class="modal-actions">
        <div class="left-actions">
          <input ref="fileInput" type="file" accept=".txt" hidden @change="handleImportFile" />
          <n-button size="small" quaternary @click="fileInput?.click()">
            <template #icon><FileUp :size="14" /></template>从文本读取
          </n-button>
          <n-button v-if="w.planCodeImportText" size="small" quaternary @click="w.planCodeImportText = ''; w.planCodeError = null">清空</n-button>
        </div>
        <n-button size="small" type="primary" :loading="w.planCodeDecoding" :disabled="!trimmedImport || importLooksLikeBlueprint || w.planCodeDecoding" @click="w.importPlanCode(w.planCodeImportText, 'plan-modal')">
          导入并解析量化
        </n-button>
      </div>
    </div>
  </n-modal>
</template>

<style scoped lang="scss">
.modal-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding-right: 12px; }
.tab-seg { display: inline-flex; gap: 2px; padding: 2px; border: 1px solid var(--ds-border-subtle); border-radius: 2px; background: var(--ds-bg-shell); }
.tab-seg button { height: 24px; padding: 0 10px; border: 0; border-radius: 2px; background: transparent; color: var(--ds-text-muted); font-size: 12px; cursor: pointer; transition: background-color 140ms, color 140ms; }
.tab-seg button:hover { color: var(--ds-text-primary); }
.tab-seg button.is-active { background: var(--ds-bg-panel-elevated); color: var(--ds-text-primary); font-weight: 600; box-shadow: inset 0 0 0 1px var(--ds-border-default); }

.tab-body { display: flex; flex-direction: column; gap: 10px; }
.desc { margin: 0; color: var(--ds-text-muted); font-size: 12px; line-height: 1.55; }
.desc code { padding: 1px 4px; border-radius: 2px; background: var(--ds-hover-bg); color: var(--ds-text-secondary); font-family: var(--ds-font-mono); font-size: 11px; }

.summary-bar { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.summary-name { max-width: 240px; overflow: hidden; color: var(--ds-text-primary); font-size: 12px; font-weight: 600; text-overflow: ellipsis; white-space: nowrap; }
.summary-chip { padding: 1px 6px; border: 1px solid var(--ds-border-subtle); border-radius: 2px; background: var(--ds-hover-bg); color: var(--ds-text-secondary); font-size: 11px; line-height: 18px; }
.summary-chip.is-accent { border-color: color-mix(in srgb, var(--ds-brand) 45%, transparent); background: color-mix(in srgb, var(--ds-brand) 10%, transparent); color: var(--ds-brand); }

.code-box :deep(textarea) { word-break: break-all; }
.detect-bar { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.detect-pill { font-size: 11.5px; line-height: 1.4; }
.detect-pill.is-ok { color: var(--ds-success); }
.detect-pill.is-warn { color: var(--ds-warning); }
.detect-pill.is-muted { color: var(--ds-text-muted); }

.code-alert { font-size: 12px; }
.modal-actions { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-top: 2px; }
.left-actions { display: flex; align-items: center; gap: 4px; }
</style>
