<script setup lang="ts">
import {Handle, Position} from '@vue-flow/core'
import {ChevronDown, Crosshair, Lock, PackageOpen, Plus, RefreshCw, Trash2, Unlock} from '@lucide/vue'
import {computed, h, type VNodeChild} from 'vue'
import type {DropdownOption} from 'naive-ui'
import type {quant} from '../../../../wailsjs/go/models'
import {exactSelfRecycleRates, exactSpareRate, exactToInputText, formatExactTooltip, formatRatDisplay, isPositiveExactValue, parseExactOrNumber, ratToNumber} from '../../../pages/services/dysonSphere/factory-exact'
import type {FlowNodeData} from '../../../pages/services/dysonSphere/factory-graph'
import ItemIcon from './item-icon.vue'

// =============== 节点交互上下文 ===============
// 说明：编辑配置、精确格式化、扩展面板开启与拖线触发器由画布统一注入；节点只负责渲染读数、端口与内嵌操作坞。
export interface FactoryNodeContext {
  format: (value: number) => string
  formatExact: (exact: quant.ExactNumber | undefined, fallback?: number) => string
  recipeOptions: (itemId: number) => {label: string; value: number; icon?: string}[]
  recipeChoice: (itemId: number) => number
  buildingOptions: (itemId: number, recipeId?: number) => {label: string; value: number; icon?: string}[]
  sprayOptions: (itemId: number, recipeId?: number) => {label: string; value: number; icon?: string}[]
  pointOptions: {label: string; value: number; icon?: string}[]
  override: (itemId: number, recipeId?: number) => {building: number; productionMode: number; increasePoints: number}
  itemName: (id: number) => string
  setRecipe: (itemId: number, choice: number) => void
  setOverride: (itemId: number, patch: Partial<{building: number; productionMode: number; increasePoints: number}>, recipeId?: number) => void
  setTargetRate: (itemId: number, rate: number) => void
  addTargetItem: (itemId: number, rate?: number, rateExact?: string) => void
  removeTarget: (itemId: number) => void
  canRemoveTarget: boolean
  isTarget: (itemId: number) => boolean
  setExternal: (itemId: number, external: boolean) => void
  isExternal: (itemId: number) => boolean
  setFixedSupply: (itemId: number, rate: number, mode: 'exact' | 'cap', rateExact?: string) => void
  removeFixedSupply: (itemId: number) => void
  updateSeedInput: (itemId: number, patch: {ratePerMinute?: number; mode?: 'exact' | 'cap'}) => void
  removeSeedInput: (itemId: number) => void
  pinRecipe: (recipeId: number, mainItemId: number, machineCount: number) => void
  updatePinnedRecipe: (recipeId: number, machineCount: number) => void
  unpinRecipe: (recipeId: number) => void
  removeExtension: (recipeId: number) => void
  promoteDerivedTarget: (itemId: number) => void
  convertTargetToSeedInput: (itemId: number) => void
  openExtendMenu: (nodeId: string, event: MouseEvent, itemId?: number) => void
  startExtendDrag: (nodeId: string, itemId: number, event: MouseEvent) => void
  activeMenuNodeId: string | null
  zoneOf: (productionIndex: number | undefined) => {key: string; color: string; label: string} | undefined
  activeZone: string | null
  locked: boolean
}

const props = defineProps<{id: string; data: FlowNodeData; selected: boolean; context: FactoryNodeContext}>()
const production = computed(() => props.data.production)
const recipeId = computed(() => production.value?.recipeId)
const override = computed(() => props.context.override(props.data.itemId, recipeId.value))
const recipeOptions = computed(() => props.context.recipeOptions(props.data.itemId))
const buildingOptions = computed(() => props.context.buildingOptions(props.data.itemId, recipeId.value))
const sprayOptions = computed(() => props.context.sprayOptions(props.data.itemId, recipeId.value))
const sprayLabel = computed(() => sprayOptions.value.find(option => option.value === override.value.productionMode)?.label ?? '不喷涂')
const pointLabel = computed(() => props.context.pointOptions.find(option => option.value === override.value.increasePoints)?.label ?? '默认')
const selfRecycles = computed(() => exactSelfRecycleRates(production.value))
const isOpen = computed(() => props.context.activeMenuNodeId === props.id)

// 分区：多目标时节点左侧色条与顶部标签显示所属目标分区；聚焦某分区时其它节点变淡。
const zone = computed(() => props.context.zoneOf(props.data.productionIndex))
const dimmed = computed(() => Boolean(props.context.activeZone && zone.value && zone.value.key !== props.context.activeZone))

// =============== 下拉菜单选项构造（Naive UI Dropdown） ===============
// 说明：产线内嵌设备、喷涂、点数与多配方切换统一采用扁平文字触发 + Naive UI 图标下拉，消除厚重表单框。
const toDropdownOptions = (list: {label: string; value: number; icon?: string}[]): DropdownOption[] =>
  list.map(opt => ({
    key: opt.value,
    label: opt.label,
    icon: opt.icon ? (): VNodeChild => h(ItemIcon, {name: opt.icon!, size: 15}) : undefined,
  }))

const recipeDropdownOptions = computed(() => toDropdownOptions(recipeOptions.value))
const buildingDropdownOptions = computed(() => toDropdownOptions(buildingOptions.value))
const sprayDropdownOptions = computed(() => toDropdownOptions(sprayOptions.value))
const pointDropdownOptions = computed(() => toDropdownOptions(props.context.pointOptions))
const canSwitchRecipe = computed(() => props.data.kind === 'production' && recipeOptions.value.length > 1 && !props.data.isExtension && !props.data.pinnedRecipe)

// =============== 精确负载与可复用余量计算 ===============
// 说明：纯 BigInt 核算满负荷与期望净流差值，用于驱动 2px 负载分隔线与底栏余量读数。
const spareRat = computed(() =>
  props.data.kind === 'production'
    ? exactSpareRate(props.data.capacity, props.data.expectedExact, props.data.expectedRate, props.data.itemId, props.data.itemId)
    : null,
)
const spareText = computed(() => spareRat.value ? formatRatDisplay(spareRat.value, 2) : '')
const loadRatio = computed(() => {
  if (props.data.kind !== 'production' || !props.data.capacity) return 1
  const utilRat = parseExactOrNumber(props.data.capacity.utilizationExact, props.data.capacity.utilization)
  const numeric = utilRat ? ratToNumber(utilRat) : props.data.capacity.utilization
  if (!Number.isFinite(numeric)) return 1
  return Math.min(1, Math.max(0, numeric))
})
const loadPercent = computed(() => Math.round(loadRatio.value * 100))

// =============== 卡片标题、副读数与操作坞语义 ===============
const kindText = computed(() => {
  if (props.data.isSeedInput) return '原输入起点'
  if (props.data.kind === 'source') {
    if (props.data.fixedSupply?.mode === 'exact') return '定量原输入'
    if (props.data.fixedSupply?.mode === 'cap') return '限量配额'
    return props.data.externalSource ? '指定外供' : '外部原料'
  }
  if (props.data.kind === 'target') {
    if (props.data.derivedTarget && !props.data.hasExplicitTarget) return '正算产出'
    if (props.data.derivedTarget && props.data.hasExplicitTarget) return '目标 + 正算'
    return '目标'
  }
  if (props.data.kind === 'leftover') return '持续过剩'
  if (props.data.isExtension) return '扩展产线'
  return '产线'
})

const showRecipeSubtitle = computed(() => Boolean(props.data.recipeName && props.data.recipeName !== props.data.title))
const rateCapText = computed(() => {
  if (props.data.kind === 'production') {
    return props.data.capacity ? `满载 ${props.context.formatExact(props.data.capacity.outputPerMinuteExact, props.data.capacity.outputPerMinute)}` : '—'
  }
  if (props.data.kind === 'source') {
    if (props.data.fixedSupply?.mode === 'exact') return '吃满'
    if (props.data.fixedSupply?.mode === 'cap') return '配额'
    return '按需'
  }
  if (props.data.kind === 'target') return '交付'
  return '剩余'
})

const rateTooltip = computed(() => {
  const exactHint = formatExactTooltip(props.data.expectedExact)
  if (props.data.kind === 'production') {
    const capHint = props.data.capacity?.outputPerMinuteExact ? ` · 配置满负荷 ${formatExactTooltip(props.data.capacity.outputPerMinuteExact)}` : ''
    return `${exactHint || '期望净流'}${capHint}。蓝图机器带按本行整数设备配置速率标注；边界与跨产线分配保留期望净流。`
  }
  return exactHint || '规划期望流量'
})

const extendActionLabel = computed(() => {
  if (props.data.kind === 'leftover') return '消化'
  if (props.data.kind === 'target') return '接续'
  return '扩展'
})

const hasAnchor = computed(() =>
  Boolean(props.data.fixedSupply)
  || Boolean(props.data.pinnedRecipe)
  || (props.data.kind === 'target' && Boolean(props.data.hasExplicitTarget)),
)

const isTargetItem = computed(() => props.context.isTarget(props.data.itemId))

// 普通原输入锁定定量时保留无损分数，避免 10^-324 等极小速率退化。
const lockSourceExact = (): void => {
  const exactText = isPositiveExactValue(props.data.expectedExact, props.data.expectedRate)
    ? exactToInputText(props.data.expectedExact)
    : undefined
  const rate = exactText ? props.data.expectedRate : (props.data.expectedRate > 0 ? props.data.expectedRate : 60)
  props.context.setFixedSupply(props.data.itemId, rate, 'exact', exactText)
}

const onTogglePin = (): void => {
  if (!production.value) return
  if (props.data.pinnedRecipe) props.context.unpinRecipe(production.value.recipeId)
  else props.context.pinRecipe(production.value.recipeId, production.value.mainItemId, production.value.machineCount)
}

const onAddAsTarget = (): void => {
  const exactText = exactToInputText(props.data.expectedExact)
  props.context.addTargetItem(props.data.itemId, props.data.expectedRate, exactText)
}

const onExtendMouseDown = (event: MouseEvent, itemId = props.data.itemId): void => {
  if (props.context.locked || event.button !== 0) return
  props.context.startExtendDrag(props.id, itemId, event)
}
</script>

<template>
  <!-- ~ 量化节点卡片 -->
  <!-- * 说明：采用上下分舱切角设计：标题与核心速率 → 扁平内联参数行 → 2px 负载分隔线 → 左右端口 → 底部内嵌操作坞（右下直角为扩展） -->
  <!-- * 交互：静息态仅显示负载与余量读数；悬停或选中时底部平滑切换为快捷操作；右下角「+」及输出端口均支持轻点或向右拖线扩展 -->
  <!-- * 依赖：画布注入的 FactoryNodeContext；数值来自 Go 全有理数精确求解快照 -->
  <!-- * 边界：状态读数层禁用指针事件，不遮挡操作按钮；所有内嵌控件带 nodrag 防止触发 Vue Flow 节点拖动 -->
  <div
    class="fnode"
    :class="[
      `is-${data.kind}`,
      {
        'is-selected': selected,
        'is-open': isOpen,
        'is-related': data.related,
        'is-dimmed': dimmed || data.dimmed,
        'is-anchor': hasAnchor,
        'is-seed': data.isSeedInput,
        'is-derived': data.derivedTarget && !data.hasExplicitTarget,
      },
    ]"
    :style="zone ? {'--accent': zone.color} : undefined"
    :data-production="data.productionIndex"
    :data-zone="zone?.key"
  >
    <!-- 标题区：右上切角保持完整，不放置按钮 -->
    <header class="fnode-head">
      <span class="fnode-icon"><ItemIcon :name="data.title" :size="data.kind === 'production' ? 22 : 18" /></span>
      <div class="fnode-title">
        <span class="fnode-kind">
          <Lock v-if="data.pinnedRecipe || data.fixedSupply" :size="10" class="kind-icon" />
          {{ kindText }}<template v-if="zone"> · {{ zone.label }}</template><span v-if="data.pinnedRecipe" class="is-pin"> · 已锁定</span>
        </span>
        <n-dropdown
          v-if="canSwitchRecipe"
          trigger="click"
          size="small"
          :disabled="context.locked"
          :options="recipeDropdownOptions"
          @select="value => context.setRecipe(data.itemId, Number(value))"
        >
          <button type="button" class="title-pick nodrag" :disabled="context.locked" :title="`切换 ${data.title} 配方`" @click.stop>
            <strong>{{ showRecipeSubtitle ? data.recipeName : data.title }}</strong>
            <ChevronDown :size="11" class="chev" />
          </button>
        </n-dropdown>
        <strong v-else>{{ showRecipeSubtitle ? data.recipeName : data.title }}</strong>
        <span v-if="showRecipeSubtitle" class="fnode-subtitle">主产物：{{ data.title }}</span>
      </div>
      <div class="fnode-rate" :title="rateTooltip">
        <span class="rate-now type-display">{{ context.formatExact(data.expectedExact, data.expectedRate) }}<small>/min</small></span>
        <span class="rate-cap type-display">{{ rateCapText }}</span>
      </div>
    </header>

    <!-- 产线参数行：设备与喷涂为可点击扁平文字，消除两行厚重下拉表单 -->
    <template v-if="data.kind === 'production' && production">
      <div class="fnode-meta nodrag nowheel">
        <n-dropdown
          v-if="buildingOptions.length > 1"
          trigger="click"
          size="small"
          :disabled="context.locked"
          :options="buildingDropdownOptions"
          @select="value => context.setOverride(data.itemId, {building: Number(value)}, production!.recipeId)"
        >
          <button type="button" class="meta-pick" :disabled="context.locked" title="切换生产设备" @click.stop>
            <b>{{ production.machineCount }}</b>×<span>{{ context.itemName(production.machineId) }}</span>
            <ChevronDown :size="10" class="chev" />
          </button>
        </n-dropdown>
        <span v-else class="meta-static"><b>{{ production.machineCount }}</b>×<span>{{ context.itemName(production.machineId) }}</span></span>

        <span class="meta-sep" aria-hidden="true" />

        <n-dropdown
          trigger="click"
          size="small"
          :disabled="context.locked"
          :options="sprayDropdownOptions"
          @select="value => context.setOverride(data.itemId, {productionMode: Number(value)}, production!.recipeId)"
        >
          <button type="button" class="meta-pick" :class="{'is-on': override.productionMode > 0}" :disabled="context.locked" title="切换喷涂模式" @click.stop>
            <span>{{ sprayLabel }}</span>
            <ChevronDown :size="10" class="chev" />
          </button>
        </n-dropdown>

        <n-dropdown
          v-if="override.productionMode > 0"
          trigger="click"
          size="small"
          :disabled="context.locked"
          :options="pointDropdownOptions"
          @select="value => context.setOverride(data.itemId, {increasePoints: Number(value)}, production!.recipeId)"
        >
          <button type="button" class="meta-pick is-on is-compact" :disabled="context.locked" title="切换喷涂点数" @click.stop>
            <span>{{ pointLabel }}</span>
          </button>
        </n-dropdown>

        <span class="meta-power type-display" :title="formatExactTooltip(production.powerMwExact, ' MW') || '按期望速率折算的工作功率'">{{ context.formatExact(production.powerMwExact, production.powerMw) }} MW</span>
      </div>

      <!-- 锁定台数微调条（仅当本产线已锁定时出现） -->
      <div v-if="data.pinnedRecipe" class="fnode-substrip nodrag nowheel">
        <span class="substrip-label"><Lock :size="10" />锁定满负荷</span>
        <n-input-number
          size="tiny"
          class="substrip-input"
          :value="data.pinnedRecipe.machineCount ?? production.machineCount"
          :min="1"
          :max="1000000"
          :precision="0"
          :show-button="false"
          :disabled="context.locked"
          aria-label="锁定整数台数"
          @update:value="value => value && context.updatePinnedRecipe(production!.recipeId, value)"
        ><template #suffix>台</template></n-input-number>
      </div>

      <!-- 本地自回流提示条（仅自循环配方出现；参与多级优先分配时标注 L1 层级） -->
      <div v-if="selfRecycles.length" class="fnode-substrip is-recycle">
        <RefreshCw :size="10" />
        <em v-if="data.hasCascadeEdges" class="recycle-tier type-display" title="L1 机器排内毛流自回流">L1</em>
        <span v-for="entry in selfRecycles" :key="entry.itemId" :title="`内部回流精确分数：${entry.fraction}/min`">自回流 {{ entry.name }} {{ entry.decimal }}/min</span>
      </div>

      <!-- 2px 负载分隔线：主色为已用负载，黄色（--ds-warning）为未吃满余量 -->
      <div class="fnode-meter" :title="`负载 ${loadPercent}%${spareText ? ` · 可复用余量 ${spareText}/min` : ' · 满载'}`">
        <i v-if="spareRat" class="meter-spare" />
        <i class="meter-fill" :style="{transform: `scaleX(${loadRatio.toFixed(4)})`}" />
      </div>
    </template>

    <!-- 目标 / 定量原输入内联速率微调（非产线节点仅在有显式可编辑速率时出现） -->
    <template v-else>
      <div v-if="data.kind === 'target' && data.hasExplicitTarget" class="fnode-inline-edit nodrag nowheel">
        <n-input-number
          size="tiny"
          class="inline-rate-input"
          :value="data.expectedRate"
          :min="0.000001"
          :max="1000000000"
          :show-button="false"
          :disabled="context.locked"
          aria-label="期望目标产量"
          @update:value="value => value && context.setTargetRate(data.itemId, value)"
        ><template #suffix>/min</template></n-input-number>
      </div>
      <div v-else-if="data.kind === 'source' && data.isSeedInput && data.fixedSupply" class="fnode-inline-edit nodrag nowheel">
        <n-input-number
          size="tiny"
          class="inline-rate-input"
          :value="data.fixedSupply.ratePerMinute"
          :min="0.000001"
          :max="1000000000"
          :show-button="false"
          :disabled="context.locked"
          aria-label="原输入供给量"
          @update:value="value => value && context.updateSeedInput(data.itemId, {ratePerMinute: value})"
        ><template #suffix>/min</template></n-input-number>
      </div>
      <div v-else-if="data.kind === 'source' && data.fixedSupply" class="fnode-inline-edit nodrag nowheel">
        <n-input-number
          size="tiny"
          class="inline-rate-input"
          :value="data.fixedSupply.ratePerMinute"
          :min="data.fixedSupply.mode === 'cap' ? 0 : 0.000001"
          :max="1000000000"
          :show-button="false"
          :disabled="context.locked"
          aria-label="定量原输入速率"
          @update:value="value => value !== null && context.setFixedSupply(data.itemId, value, data.fixedSupply!.mode)"
        ><template #suffix>/min</template></n-input-number>
      </div>
      <div class="fnode-divider" />
    </template>

    <!-- 端口舱：左侧输入、右侧输出；输出端口本身支持直接向右拖线扩展该具体产物 -->
    <div class="fnode-ports" title="端口为精确期望净流量 /min；输出口可向右拖线直接扩展">
      <div class="port-col is-in">
        <div v-for="port in data.inputs" :key="port.id" class="port-row" :title="formatExactTooltip(port.exact)">
          <Handle :id="port.id" type="target" :position="Position.Left" class="port-handle" :connectable="false" />
          <ItemIcon :name="port.name" :size="15" /><span class="port-name">{{ port.name }}</span><span class="port-rate type-display">{{ context.formatExact(port.exact, port.rate) }}</span>
        </div>
      </div>
      <div class="port-col is-out">
        <div
          v-for="port in data.outputs"
          :key="port.id"
          class="port-row is-drag nodrag"
          :title="`${formatExactTooltip(port.exact) || port.name}${port.deliverDeclared ? ' · 已声明多级优先出口' : ''}（轻点或向右拖出扩展下游）`"
          @mousedown.stop="e => onExtendMouseDown(e, port.itemId)"
        >
          <i v-if="data.kind === 'production' && data.outputs.length > 1 && port.deliverDeclared" class="port-deliver-dot" aria-label="已声明多级优先出口" title="已声明多级优先出口" />
          <span class="port-rate type-display">{{ context.formatExact(port.exact, port.rate) }}</span><span class="port-name">{{ port.name }}</span><ItemIcon :name="port.name" :size="15" />
          <Handle :id="port.id" type="source" :position="Position.Right" class="port-handle" :connectable="false" />
        </div>
      </div>
    </div>

    <!-- 底部内嵌操作坞：静息态显示负载/状态读数，悬停或选中时切换为操作；右下直角为扩展触发块 -->
    <footer class="fnode-dock nodrag">
      <div class="dock-left">
        <span class="dock-status">
          <template v-if="data.kind === 'production' && production">
            <template v-if="spareRat">负载 {{ loadPercent }}% · <em>余量 {{ spareText }}/min</em></template>
            <template v-else>满载 · {{ production.machineCount }} 台</template>
          </template>
          <template v-else-if="data.kind === 'source'">
            <template v-if="data.isSeedInput">待扩展 · 点右下角添加下游</template>
            <template v-else-if="data.fixedSupply?.mode === 'exact'">定量吃满 · 正向驱动</template>
            <template v-else-if="data.fixedSupply?.mode === 'cap'">限量配额 · 不足补产</template>
            <template v-else>{{ data.externalSource ? '指定外供' : '按需供给' }}</template>
          </template>
          <template v-else-if="data.kind === 'target'">
            {{ data.derivedTarget && !data.hasExplicitTarget ? '由上游正向推算' : '交付目标' }}
          </template>
          <template v-else>
            <em class="is-err">持续过剩，可能阻塞联产</em>
          </template>
        </span>

        <div class="dock-actions">
          <template v-if="data.kind === 'production' && production">
            <button type="button" class="dock-act" :class="{'is-on': Boolean(data.pinnedRecipe)}" :disabled="context.locked" :title="data.pinnedRecipe ? '取消台数锁定' : `锁定当前 ${production.machineCount} 台满负荷`" @click.stop="onTogglePin">
              <Unlock v-if="data.pinnedRecipe" :size="11" /><Lock v-else :size="11" />{{ data.pinnedRecipe ? '解锁' : '锁定' }}
            </button>
            <button type="button" class="dock-act" :class="{'is-on': isTargetItem}" :disabled="context.locked" :title="`将 ${data.title} 设为交付目标`" @click.stop="onAddAsTarget">
              <Crosshair :size="11" />设为目标
            </button>
            <button v-if="data.isExtension" type="button" class="dock-act is-danger" :disabled="context.locked" title="移除此扩展产线" @click.stop="context.removeExtension(production.recipeId)">
              <Trash2 :size="11" />移除
            </button>
            <button v-else type="button" class="dock-act" :disabled="context.locked" title="改为外部供应" @click.stop="context.setExternal(data.itemId, true)">
              <PackageOpen :size="11" />外供
            </button>
          </template>

          <template v-else-if="data.kind === 'target'">
            <button v-if="data.derivedTarget && !data.hasExplicitTarget" type="button" class="dock-act" :disabled="context.locked" @click.stop="context.promoteDerivedTarget(data.itemId)">
              <Crosshair :size="11" />转为目标
            </button>
            <button type="button" class="dock-act" :disabled="context.locked" title="截断上游转为原输入起点" @click.stop="context.convertTargetToSeedInput(data.itemId)">
              <PackageOpen :size="11" />转原输入
            </button>
            <button v-if="data.hasExplicitTarget && context.canRemoveTarget" type="button" class="dock-act is-danger" :disabled="context.locked" @click.stop="context.removeTarget(data.itemId)">
              <Trash2 :size="11" />移除
            </button>
          </template>

          <template v-else-if="data.kind === 'source'">
            <template v-if="data.isSeedInput && data.fixedSupply">
              <button type="button" class="dock-act" :disabled="context.locked" @click.stop="context.updateSeedInput(data.itemId, {mode: data.fixedSupply.mode === 'exact' ? 'cap' : 'exact'})">
                <RefreshCw :size="11" />{{ data.fixedSupply.mode === 'exact' ? '切配额' : '切吃满' }}
              </button>
              <button type="button" class="dock-act is-danger" :disabled="context.locked" @click.stop="context.removeSeedInput(data.itemId)">
                <Trash2 :size="11" />移除
              </button>
            </template>
            <template v-else-if="data.fixedSupply">
              <button type="button" class="dock-act" :disabled="context.locked" @click.stop="context.setFixedSupply(data.itemId, data.fixedSupply.ratePerMinute, data.fixedSupply.mode === 'exact' ? 'cap' : 'exact', data.fixedSupply.rateExact)">
                <RefreshCw :size="11" />{{ data.fixedSupply.mode === 'exact' ? '切配额' : '切吃满' }}
              </button>
              <button type="button" class="dock-act" :disabled="context.locked" @click.stop="context.removeFixedSupply(data.itemId)">
                <Unlock :size="11" />解锁
              </button>
            </template>
            <template v-else>
              <button type="button" class="dock-act" :disabled="context.locked" title="锁定为定量原输入（正向吃满）" @click.stop="lockSourceExact">
                <Lock :size="11" />锁定量
              </button>
              <button v-if="context.isExternal(data.itemId)" type="button" class="dock-act" :disabled="context.locked" @click.stop="context.setExternal(data.itemId, false)">
                <RefreshCw :size="11" />本地生产
              </button>
            </template>
          </template>

          <template v-else>
            <button type="button" class="dock-act" :disabled="context.locked" @click.stop="onAddAsTarget">
              <Crosshair :size="11" />列为目标
            </button>
          </template>
        </div>
      </div>

      <button
        type="button"
        class="dock-extend"
        :disabled="context.locked"
        :aria-label="`${data.title} 向后扩展配方`"
        title="点击打开扩展面板，或向右拖线到空白处松手"
        @mousedown.stop="e => onExtendMouseDown(e)"
      >
        <span class="extend-label">{{ extendActionLabel }}</span>
        <span class="extend-glyph"><Plus :size="13" /></span>
      </button>
    </footer>
  </div>
</template>

<style scoped lang="scss">
// =============== 切角卡片外壳 ===============
// 说明：右上与左下 10px 切角，右下保留直角作为「扩展」触发块；所有颜色复用全局 --ds-* Token，自动适配日夜主题。
.fnode {
  --chamfer: 10px;
  --accent: var(--ds-brand);
  --ease-out: cubic-bezier(0.23, 1, 0.32, 1);
  --ease-in-out: cubic-bezier(0.77, 0, 0.175, 1);
  --recess-bg: color-mix(in srgb, var(--ds-bg-panel) 78%, var(--ds-bg-shell));
  position: relative;
  width: 252px;
  color: var(--ds-text-primary);
  font-size: 12px;
  isolation: isolate;
  transition: opacity 160ms ease, filter 200ms ease;
}
.fnode::before,
.fnode::after {
  content: '';
  position: absolute;
  z-index: -1;
  clip-path: polygon(0 0, calc(100% - var(--chamfer)) 0, 100% var(--chamfer), 100% 100%, var(--chamfer) 100%, 0 calc(100% - var(--chamfer)));
}
.fnode::before { inset: 0; background: var(--ds-border-default); transition: background-color 150ms ease; }
.fnode::after { inset: 1px; background: var(--ds-bg-panel-elevated); }
.fnode.is-source,
.fnode.is-target,
.fnode.is-leftover { width: 224px; }
.fnode.is-source { --accent: var(--ds-success); }
.fnode.is-target { --accent: var(--ds-warning); }
.fnode.is-target.is-derived { --accent: var(--ds-success); }
.fnode.is-leftover { --accent: var(--ds-error); }
.fnode.is-anchor::before { background: color-mix(in srgb, var(--accent) 55%, var(--ds-border-default)); }
.fnode.is-seed::before { background: var(--ds-success); }
.fnode.is-related::before { background: color-mix(in srgb, var(--ds-brand) 68%, var(--ds-border-default)); }
.fnode.is-related::after { background: color-mix(in srgb, var(--ds-bg-panel-elevated) 94%, var(--ds-brand)); }
.fnode.is-selected::before,
.fnode.is-open::before { background: color-mix(in srgb, var(--ds-brand) 78%, transparent); }
.fnode.is-selected,
.fnode.is-open { filter: drop-shadow(0 0 12px color-mix(in srgb, var(--ds-brand) 14%, transparent)); }
.fnode.is-dimmed { opacity: .34; }

// =============== 标题与主速率 ===============
.fnode-head { position: relative; display: flex; align-items: center; gap: 9px; padding: 10px 12px 6px 12px; }
.fnode-head::before { content: ''; position: absolute; top: 11px; bottom: 7px; left: 1px; width: 2px; background: var(--accent); }
.fnode-icon { display: inline-flex; width: 30px; height: 30px; flex: 0 0 auto; align-items: center; justify-content: center; border-radius: 2px; background: var(--recess-bg); box-shadow: inset 0 0 0 1px var(--ds-border-subtle); }
.fnode-title { display: flex; min-width: 0; flex: 1; flex-direction: column; gap: 1px; }
.fnode-kind { display: inline-flex; align-items: center; gap: 3px; overflow: hidden; color: var(--ds-text-muted); font-size: 10px; white-space: nowrap; text-overflow: ellipsis; }
.kind-icon { flex: 0 0 auto; color: var(--accent); }
.fnode-kind .is-pin { color: var(--ds-brand); }
.fnode-title strong { overflow: hidden; font-size: 13px; font-weight: 600; line-height: 1.3; text-overflow: ellipsis; white-space: nowrap; }
.title-pick { display: inline-flex; max-width: 100%; align-items: center; gap: 3px; margin-left: -4px; padding: 0 4px; border: 0; border-radius: 2px; background: transparent; color: var(--ds-text-primary); text-align: left; cursor: pointer; transition: background-color 130ms ease; }
.title-pick .chev { flex: 0 0 auto; color: var(--ds-text-muted); opacity: 0; transition: opacity 130ms ease; }
.title-pick:disabled { cursor: not-allowed; }
.fnode-subtitle { overflow: hidden; color: var(--ds-text-muted); font-size: 10px; text-overflow: ellipsis; white-space: nowrap; }
.fnode-rate { display: flex; flex: 0 0 auto; flex-direction: column; align-items: flex-end; line-height: 1.15; white-space: nowrap; }
.rate-now { color: var(--accent); font-size: 14.5px; font-weight: 700; }
.rate-now small { margin-left: 1px; color: var(--ds-text-muted); font-size: 10px; font-weight: 400; }
.rate-cap { color: var(--ds-text-muted); font-size: 10px; }

// =============== 扁平内联参数行 ===============
.fnode-meta { display: flex; align-items: center; gap: 2px; padding: 0 8px 8px 7px; }
.meta-pick,
.meta-static { display: inline-flex; height: 22px; min-width: 0; align-items: center; gap: 4px; padding: 0 5px; border: 0; border-radius: 2px; background: transparent; color: var(--ds-text-secondary); font-size: 11px; }
.meta-pick { cursor: pointer; transition: background-color 130ms ease, color 130ms ease; }
.meta-pick:disabled { cursor: not-allowed; opacity: .55; }
.meta-pick b,
.meta-static b { color: var(--ds-text-primary); font-family: var(--ds-font-display); font-size: 13px; font-weight: 700; }
.meta-pick span,
.meta-static span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.meta-pick .chev { flex: 0 0 auto; color: var(--ds-text-muted); opacity: 0; transition: opacity 130ms ease; }
.meta-pick.is-on { color: var(--ds-brand); }
.meta-pick.is-compact { padding: 0 4px; font-size: 10.5px; }
.meta-sep { width: 1px; height: 10px; flex: 0 0 auto; background: var(--ds-border-subtle); }
.meta-power { margin-left: auto; padding-right: 4px; flex: 0 0 auto; color: var(--ds-text-muted); font-size: 10.5px; white-space: nowrap; }

// 条件附带条（锁定台数输入 / 自回流提示 / 非产线速率微调）
.fnode-substrip { display: flex; align-items: center; gap: 6px; padding: 3px 10px 6px 12px; color: var(--ds-text-secondary); font-size: 10.5px; }
.fnode-substrip.is-recycle { flex-wrap: wrap; color: var(--ds-text-muted); font-size: 10px; }
.recycle-tier { padding: 0 4px; border: 1px solid color-mix(in srgb, var(--ds-brand) 45%, transparent); border-radius: 2px; background: color-mix(in srgb, var(--ds-brand) 12%, transparent); color: var(--ds-brand); font-size: 9px; font-style: normal; font-weight: 700; line-height: 13px; }
.substrip-label { display: inline-flex; align-items: center; gap: 3px; white-space: nowrap; color: var(--ds-brand); }
.substrip-input { width: 84px; flex: 1; }
.fnode-inline-edit { padding: 0 10px 7px 12px; }
.inline-rate-input { width: 100%; }

// =============== 2px 负载分隔线 ===============
.fnode-meter { position: relative; height: 2px; margin: 0 1px; background: var(--ds-border-subtle); overflow: hidden; }
.meter-spare { position: absolute; inset: 0; background: color-mix(in srgb, var(--ds-warning) 85%, transparent); }
.meter-fill { position: absolute; inset: 0; transform-origin: left center; background: var(--ds-brand); transition: transform 300ms var(--ease-in-out); }
.fnode-divider { height: 1px; margin: 0 1px; background: var(--ds-border-subtle); }

// =============== 端口舱 ===============
.fnode-ports { display: flex; justify-content: space-between; gap: 6px; padding: 6px 0; }
.port-col { display: flex; min-width: 0; flex: 1; flex-direction: column; }
.port-col.is-out { align-items: flex-end; }
.port-row { position: relative; display: flex; height: 22px; max-width: 100%; align-items: center; gap: 5px; padding: 0 12px; }
.port-name { min-width: 0; overflow: hidden; color: var(--ds-text-secondary); font-size: 11px; text-overflow: ellipsis; white-space: nowrap; }
.port-rate { flex: 0 0 auto; color: var(--ds-text-primary); font-size: 11px; }
.port-deliver-dot { flex: 0 0 auto; width: 6px; height: 6px; border-radius: 50%; background: var(--ds-success); box-shadow: 0 0 0 1px var(--ds-success-border); }
.port-handle { width: 7px !important; height: 7px !important; min-width: 0 !important; min-height: 0 !important; border: 1px solid var(--ds-bg-panel-elevated) !important; border-radius: 1px !important; background: var(--ds-text-muted) !important; transition: background-color 140ms ease, box-shadow 140ms ease; }
.port-col.is-in .port-handle { left: -4px !important; }
.port-col.is-out .port-handle { right: -4px !important; }
.port-row.is-drag { cursor: crosshair; }

// =============== 底部内嵌操作坞 ===============
// 边界：dock-status 禁用 pointer-events 且 dock-actions 占满 28px 全高，防止淡出上移文字或内缩高度造成上沿点不中。
.fnode-dock { position: relative; display: flex; height: 28px; align-items: stretch; border-top: 1px solid var(--ds-border-subtle); }
.dock-left { position: relative; display: grid; min-width: 0; flex: 1; padding-left: 12px; }
.dock-status,
.dock-actions { grid-area: 1 / 1; min-width: 0; }
.dock-status { align-self: center; overflow: hidden; color: var(--ds-text-muted); font-size: 10.5px; text-overflow: ellipsis; white-space: nowrap; pointer-events: none; transition: opacity 150ms var(--ease-out), transform 150ms var(--ease-out), filter 150ms var(--ease-out); }
.dock-status em { color: var(--ds-warning); font-style: normal; }
.dock-status em.is-err { color: var(--ds-error); }
.dock-actions { position: relative; z-index: 1; display: flex; align-self: stretch; align-items: stretch; gap: 1px; margin-left: -6px; opacity: 0; transform: translateY(3px); pointer-events: none; transition: opacity 160ms var(--ease-out), transform 160ms var(--ease-out); }
.dock-act { position: relative; display: inline-flex; align-items: center; gap: 4px; padding: 0 6px; border: 0; background: transparent; color: var(--ds-text-secondary); font-size: 10.5px; white-space: nowrap; cursor: pointer; transition: color 120ms ease, transform 100ms var(--ease-out); }
.dock-act::before { content: ''; position: absolute; inset: 3px 0; z-index: -1; border-radius: 2px; background: transparent; transition: background-color 120ms ease; }
.dock-act:hover:not(:disabled) { color: var(--ds-text-primary); }
.dock-act:hover:not(:disabled)::before { background: var(--ds-hover-bg); }
.dock-act:active:not(:disabled) { transform: scale(0.96); }
.dock-act:disabled { cursor: not-allowed; opacity: .45; }
.dock-act.is-on { color: var(--ds-brand); }
.dock-act.is-danger { color: var(--ds-error); }
.dock-act.is-danger:hover:not(:disabled) { color: var(--ds-error); }
.dock-act.is-danger:hover:not(:disabled)::before { background: var(--ds-error-bg); }

// 右下角「扩展」角块：按钮本体为完整方块不裁切点击区，左上 6px 切角仅绘制在 ::before 底色上。
.dock-extend { position: relative; z-index: 1; display: flex; align-items: stretch; gap: 7px; padding: 0; border: 0; background: transparent; cursor: crosshair; }
.dock-extend:disabled { cursor: not-allowed; opacity: .45; }
.extend-label { align-self: center; color: var(--ds-text-secondary); font-size: 11px; white-space: nowrap; opacity: 0; transform: translateX(4px); transition: opacity 160ms var(--ease-out), transform 160ms var(--ease-out), color 120ms ease; }
.extend-glyph { position: relative; display: grid; width: 32px; place-items: center; color: var(--ds-brand); transition: color 140ms ease, transform 110ms var(--ease-out); }
.extend-glyph::before { content: ''; position: absolute; inset: 0; z-index: -1; background: var(--recess-bg); clip-path: polygon(6px 0, 100% 0, 100% 100%, 0 100%, 0 6px); transition: background-color 140ms ease; }
.extend-glyph :deep(svg) { transition: transform 200ms var(--ease-out); }
.dock-extend:active:not(:disabled) .extend-glyph { transform: scale(0.94); }
.fnode.is-open .extend-glyph { color: var(--ds-brand-contrast-text); }
.fnode.is-open .extend-glyph::before { background: var(--ds-brand); }
.fnode.is-open .extend-glyph :deep(svg) { transform: rotate(45deg); }

// 选中 / 展开态与精确指针悬停态
.fnode.is-selected .dock-status,
.fnode.is-open .dock-status,
.fnode.is-seed .dock-status { opacity: 0; transform: translateY(-3px); filter: blur(2px); }
.fnode.is-selected .dock-actions,
.fnode.is-open .dock-actions,
.fnode.is-seed .dock-actions { opacity: 1; transform: none; pointer-events: auto; }
.fnode.is-selected .extend-label,
.fnode.is-open .extend-label,
.fnode.is-seed .extend-label { opacity: 1; transform: none; }

@media (hover: hover) and (pointer: fine) {
  .fnode:hover::before { background: var(--ds-border-strong); }
  .fnode.is-selected:hover::before,
  .fnode.is-open:hover::before { background: color-mix(in srgb, var(--ds-brand) 78%, transparent); }
  .fnode:hover .dock-status { opacity: 0; transform: translateY(-3px); filter: blur(2px); }
  .fnode:hover .dock-actions { opacity: 1; transform: none; pointer-events: auto; }
  .fnode:hover .dock-actions .dock-act:nth-child(2) { transition-delay: 25ms; }
  .fnode:hover .dock-actions .dock-act:nth-child(3) { transition-delay: 50ms; }
  .fnode:hover .extend-label { opacity: 1; transform: none; }
  .fnode:hover .meta-pick .chev,
  .fnode:hover .title-pick .chev { opacity: 1; }
  .meta-pick:hover:not(:disabled),
  .title-pick:hover:not(:disabled) { background: var(--ds-hover-bg); color: var(--ds-text-primary); }
  .dock-extend:hover:not(:disabled) .extend-label { color: var(--ds-text-primary); }
  .dock-extend:hover:not(:disabled) .extend-glyph { color: var(--ds-brand-contrast-text); }
  .dock-extend:hover:not(:disabled) .extend-glyph::before { background: var(--ds-brand); }
  .dock-extend:hover:not(:disabled) .extend-glyph :deep(svg) { transform: rotate(90deg); }
  .fnode.is-open .dock-extend:hover:not(:disabled) .extend-glyph :deep(svg) { transform: rotate(45deg); }
  .port-row.is-drag:hover { background: linear-gradient(to left, var(--ds-active-bg), transparent 85%); }
  .port-row.is-drag:hover .port-handle { background: var(--ds-brand) !important; box-shadow: 0 0 0 2px color-mix(in srgb, var(--ds-brand) 28%, transparent); }
}

@media (prefers-reduced-motion: reduce) {
  .dock-status,
  .dock-actions,
  .extend-label { transform: none !important; filter: none !important; }
  .extend-glyph :deep(svg),
  .meter-fill { transition: none; }
}
</style>
