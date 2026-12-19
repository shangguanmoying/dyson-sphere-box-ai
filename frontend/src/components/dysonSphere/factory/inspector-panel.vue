<script setup lang="ts">
import {
  ArrowRight,
  ArrowRightLeft,
  Lock,
  PackageOpen,
  Plus,
  RefreshCw,
  Trash2,
  Unlock,
  X,
} from '@lucide/vue'
import {computed, ref, watch} from 'vue'
import type {quant} from '../../../../wailsjs/go/models'
import {sprayTiers, type QuantWorkspace} from '../../../composables/dysonSphere/useQuantWorkspace'
import {generationDebugOptions} from '../../../composables/dysonSphere/useGenerationTimeline'
import {
  exactSelfRecycleRates,
  exactSpareRate,
  exactToInputText,
  formatExactTooltip,
  formatRatDisplay,
  parseExactOrNumber,
  ratToExactNumberLike,
  ratToNumber,
} from '../../../pages/services/dysonSphere/factory-exact'
import type {FlowNodeData} from '../../../pages/services/dysonSphere/factory-graph'
import {defineResilientAsyncComponent} from '../../../utils/async-component'
import IconSelect from './icon-select.vue'
import ItemIcon from './item-icon.vue'

const LatitudeGlobe = defineResilientAsyncComponent(() => import('./latitude-globe.vue'))
const props = defineProps<{w: QuantWorkspace; node: FlowNodeData | null}>()
const emit = defineEmits<{(event: 'clear'): void}>()

// =============== 全局设备与布局选项 ===============
// 说明：设备方块按类型单选；物流设备写入布局等级，生产设施写入对应配方的设备偏好。
const beltTiles = [
  {label: '传送带', value: 1, icon: '传送带'},
  {label: '高速传送带', value: 2, icon: '高速传送带'},
  {label: '极速传送带', value: 3, icon: '急速传送带'},
]
const inserterTiles = [
  {label: '分拣器', value: 1, icon: '分拣器'},
  {label: '高速分拣器', value: 2, icon: '高速分拣器'},
  {label: '极速分拣器', value: 3, icon: '极速分拣器'},
  {label: '集装分拣器', value: 4, icon: '集装分拣器'},
]
const sprayTiles = (mode: 1 | 2, effect: string) =>
  sprayTiers.map(({value, icon}) => ({mode, points: value, icon, label: `${icon}（${effect}）`}))
const sprayRows = [
  {label: '加速', tiles: [{mode: 0 as const, points: 0, icon: 'proliferator-disabled', label: '不喷涂'}, ...sprayTiles(1, '加速')]},
  {label: '额外产出', tiles: sprayTiles(2, '额外产出')},
]
const equipmentGroups = computed(() => [
  ...(props.w.blueprintEnabled ? [
    {key: 'belt', label: '传送带', tiles: beltTiles, selected: props.w.layout.beltLv as number | null, pick: (value: number) => { props.w.layout.beltLv = value }},
    {key: 'inserter', label: '分拣器', tiles: inserterTiles, selected: props.w.layout.inserterLv as number | null, pick: (value: number) => { props.w.layout.inserterLv = value }},
  ] : []),
  {key: 'smelter', label: '熔炉', tiles: props.w.machineChoices(1), selected: props.w.selectedMachine(1), pick: (value: number) => props.w.selectMachine(1, value)},
  {key: 'assembler', label: '工作台', tiles: props.w.machineChoices(4), selected: props.w.selectedMachine(4), pick: (value: number) => props.w.selectMachine(4, value)},
  {key: 'lab', label: '研究站', tiles: props.w.machineChoices(15), selected: props.w.selectedMachine(15), pick: (value: number) => props.w.selectMachine(15, value)},
  {key: 'chemical', label: '化工厂', tiles: props.w.machineChoices(2), selected: props.w.selectedMachine(2), pick: (value: number) => props.w.selectMachine(2, value)},
].filter(group => group.tiles.length > 0))

// =============== 生成开关与物流站集装层数 ===============
// 说明：生成选项使用设施或物品图标；带模式限制的选项仅在对应布局模式下启用。
type FacilityFlag = 'needPower' | 'enableFlowMonitor' | 'enableIntermediateBuffer' | 'requestStationWarpers'
type FacilityToggle = {key: FacilityFlag; label: string; icon: string; hint?: string; mode?: number}
const facilityToggles: FacilityToggle[] = [
  {key: 'needPower', label: '供电设施', icon: '电力感应塔'},
  {key: 'enableFlowMonitor', label: '流速监测器', icon: '流速监测器'},
  {key: 'requestStationWarpers', label: '请求翘曲器', icon: '空间翘曲器', mode: 4, hint: '有星际供应或需求的塔向外星补货，专用货槽上限 500 个。塔已有翘曲器业务时复用该货槽。'},
  {key: 'enableIntermediateBuffer', label: '中转缓存', icon: '小型储物仓', hint: '在产物主带旁增加缓存箱/储液罐：箱子从同一主带取料、补回，主带保持直通；储液罐采用优先直行的溢流旁路。超密度布局会预留箱罐顶部扩建空间。缓存速度不限制主带运力，有限库存只缓解短时积压，持续过剩仍需外运。'},
]
const facilityDisabled = (facility: FacilityToggle): boolean => facility.mode !== undefined && props.w.mode !== facility.mode
const facilityTitle = (facility: FacilityToggle): string => facilityDisabled(facility)
  ? `${facility.label}（仅星际物流塔模式可用）`
  : `${facility.label}：${props.w.layout[facility.key] ? '已开启' : '已关闭'}${facility.hint ? `。${facility.hint}` : ''}`
const merges = [{label: '纵向单列', value: 1, icon: ''}, {label: '按宽度换列', value: 2, icon: ''}]

// 说明：仅行星内/星际物流塔模式生效；默认 1 层（未升级、无角标），每次点击依次切至 2 → 3 → 4 → 1 层。
const stationPilerDisabled = computed(() => props.w.mode !== 3 && props.w.mode !== 4)
const stationPilerLevel = computed(() => {
  const raw = Math.trunc(props.w.layout.stationInputPilerLevel || 1)
  return raw >= 2 && raw <= 4 ? raw : 1
})
const stationPilerActive = computed(() => !stationPilerDisabled.value && stationPilerLevel.value > 1)
const cycleStationPilerLevel = (): void => {
  if (stationPilerDisabled.value) return
  const current = stationPilerLevel.value
  props.w.layout.stationInputPilerLevel = current <= 1 ? 2 : current >= 4 ? 1 : current + 1
}
const stationPilerTitle = computed(() => {
  if (stationPilerDisabled.value) return '存档物流站输出层数（仅行星内/星际物流塔模式可用）'
  const level = stationPilerLevel.value
  if (level <= 1) return '存档物流站输出层数：1 层（未升级）。点击切换为 2 层（科技 1 级）'
  if (level < 4) return `存档物流站输出层数：${level} 层（科技 ${level - 1} 级）。点击切换为 ${level + 1} 层`
  return '存档物流站输出层数：4 层（科技 3 级 · 已满）。再次点击归零恢复 1 层（未升级）'
})

const densityOptions: {label: string; value: 'standard' | 'dense'; code: string}[] = [
  {label: '普通', value: 'standard', code: 'STD'},
  {label: '超密度', value: 'dense', code: 'DENSE'},
]
// 超密度经纬位置由球体选择器呈现；纬带几何来自后端选项，未提供选项时值为空以显示占位提示。
const latitudeZone = computed({
  get: () => props.w.denseLatitudeOptions.length ? props.w.denseLatitudeZone : null,
  set: (value: string | null | undefined) => { if (typeof value === 'string') props.w.denseLatitudeZone = value },
})
const surfaceModes = [{label: '自动模式', value: 'autoTropic', icon: ''}, {label: '旧平面兼容', value: 'planar', icon: ''}]
const surfaceMode = computed({
  get: () => props.w.surfaceLayout.mode === 'explicitTropic' ? 'autoTropic' : props.w.surfaceLayout.mode,
  set: (value: string | number | null) => { props.w.surfaceLayout.mode = String(value ?? 'autoTropic') },
})

// =============== 选中节点语义与精确读数 ===============
// 说明：统一解析当前选中节点的配方、配置覆盖、满载占比、余量与自回流数据，保证与画布卡片口径一致。
const recipe = computed(() => props.node?.production ? props.w.recipeById(props.node.production.recipeId) : (props.node ? props.w.selectedRecipe(props.node.itemId) : null))
const override = computed(() => props.w.overrideFor(recipe.value))
// 数值或产线锁定状态变化时复用当前配方控件选项，避免无关渲染刷新下拉选项。
const nodeRecipeOptions = computed(() => props.node ? props.w.recipeOptions(props.node.itemId) : [])
const nodeBuildingOptions = computed(() => props.w.buildingOptions(recipe.value))
const nodeSprayOptions = computed(() => props.w.sprayModes(recipe.value))
const targetRows = computed(() => props.w.targets.map(target => ({target, options: props.w.targetOptionsFor(target.itemId)})))
const production = computed(() => props.node?.production)
const capacity = computed(() => props.node?.capacity)
const selfRecycles = computed(() => exactSelfRecycleRates(production.value))
const quickDownstream = computed(() => props.node ? props.w.downstreamRecipes(props.node.itemId).slice(0, 6) : [])
const extensionRoleLabel: Record<'forward' | 'consume' | 'cycle', string> = {forward: '正向', consume: '消化', cycle: '闭环'}

const nodeTitle = computed(() => {
  const n = props.node
  if (!n) return ''
  return n.recipeName && n.recipeName !== n.title ? n.recipeName : n.title
})

const nodeSubtitle = computed(() => {
  const n = props.node
  if (!n) return ''
  let role = '产线'
  if (n.isSeedInput) role = '原输入起点 · 草稿'
  else if (n.kind === 'source') {
    if (n.fixedSupply?.mode === 'exact') role = '定量原输入 · 正向吃满'
    else if (n.fixedSupply?.mode === 'cap') role = '限量配额 · 不足补产'
    else role = n.externalSource ? '指定外部供应' : '外部原料'
  } else if (n.kind === 'target') {
    if (n.derivedTarget && !n.hasExplicitTarget) role = '正算派生交付'
    else if (n.derivedTarget && n.hasExplicitTarget) role = '目标 + 正算增量'
    else role = '目标产物'
  } else if (n.kind === 'leftover') role = '持续过剩副产物'
  else if (n.pinnedRecipe) role = '锁定台数产线'
  else if (n.isExtension) role = '向后扩展产线'

  if (n.recipeName && n.recipeName !== n.title) return `${role} · 主产物 ${n.title}`
  return role
})

const nodeSubtitleTone = computed(() => {
  const n = props.node
  if (!n) return ''
  if (n.kind === 'leftover') return 'is-error'
  if (n.pinnedRecipe || n.isSeedInput) return 'is-brand'
  if (n.kind === 'source' && n.fixedSupply) return 'is-success'
  if (n.kind === 'target' && n.derivedTarget && !n.hasExplicitTarget) return 'is-success'
  return ''
})

// 负载进度与满载可复用余量：与画布节点采用同一套精确有理数计算口径。
const loadRatio = computed<number | null>(() => {
  if (!capacity.value) return null
  const utilRat = parseExactOrNumber(capacity.value.utilizationExact, capacity.value.utilization)
  const numeric = utilRat ? ratToNumber(utilRat) : capacity.value.utilization
  if (!Number.isFinite(numeric)) return null
  return Math.min(1, Math.max(0, numeric))
})

const spareRat = computed(() => {
  if (!production.value || !capacity.value) return null
  return exactSpareRate(
    capacity.value,
    production.value.outputExact,
    production.value.outputCount,
    production.value.mainItemId,
    production.value.mainItemId,
  )
})
const spareText = computed(() => spareRat.value ? formatRatDisplay(spareRat.value, props.w.effectiveFixedNum) : '')
const spareTooltip = computed(() => spareRat.value ? formatExactTooltip(ratToExactNumberLike(spareRat.value)) : '')

// =============== 物料流量口径切换 ===============
// 说明：在同一套输入/输出列表内切换「期望 / 满载 / 毛流」，与下层预览标签栏沿用同一套下划线页签视觉。
type MaterialFlowTab = 'expected' | 'capacity' | 'gross'
interface MaterialFlowRow {
  key: string
  name: string
  rate: number
  exact?: quant.ExactNumber
}

const flowTab = ref<MaterialFlowTab>('expected')
const hasGrossDiff = computed(() => selfRecycles.value.length > 0 || override.value.productionMode > 0)

watch(() => Boolean(capacity.value), hasCap => {
  if (!hasCap) flowTab.value = 'expected'
})

const activeFlow = computed<{
  inputs: MaterialFlowRow[]
  outputs: MaterialFlowRow[]
  emptyIn: string
  emptyOut: string
  note: string
}>(() => {
  const n = props.node
  const cap = capacity.value
  if (flowTab.value === 'capacity' && cap) {
    return {
      inputs: (cap.inputs ?? []).map(item => ({key: `ci-${item.itemId}`, name: item.name, rate: item.ratePerMinute, exact: item.exact})),
      outputs: (cap.outputs ?? []).map(item => ({key: `co-${item.itemId}`, name: item.name, rate: item.ratePerMinute, exact: item.exact})),
      emptyIn: '无满载净输入',
      emptyOut: '无满载净输出',
      note: '',
    }
  }
  if (flowTab.value === 'gross' && cap) {
    return {
      inputs: (cap.grossInputs ?? []).map(item => ({key: `gi-${item.itemId}`, name: item.name, rate: item.ratePerMinute, exact: item.exact})),
      outputs: (cap.grossOutputs ?? []).map(item => ({key: `go-${item.itemId}`, name: item.name, rate: item.ratePerMinute, exact: item.exact})),
      emptyIn: '无毛输入',
      emptyOut: '无毛输出',
      note: '毛流含本地自回流与增产剂供剂，不等于物流图净流量。',
    }
  }
  return {
    inputs: (n?.inputs ?? []).map(port => ({key: port.id, name: port.name, rate: port.rate, exact: port.exact})),
    outputs: (n?.outputs ?? []).map(port => ({key: port.id, name: port.name, rate: port.rate, exact: port.exact})),
    emptyIn: '无净输入',
    emptyOut: '无净输出',
    note: '',
  }
})

// =============== 导入蓝图回放摘要 ===============
const importedRows = computed(() => {
  const rows = new Map<number, {recipeId: number; count: number; first: number; outputs: string}>()
  for (const machine of props.w.inspection?.machines ?? []) {
    const existing = rows.get(machine.recipeId)
    if (existing) existing.count++
    else {
      rows.set(machine.recipeId, {
        recipeId: machine.recipeId,
        count: 1,
        first: machine.buildingIndex,
        outputs: machine.outputs.map(output => props.w.itemName(output.itemId)).join('、'),
      })
    }
  }
  return [...rows.values()]
})
</script>

<template>
  <!-- ~ 右侧参数检查器 -->
  <!-- * 说明：延续戴森球盒子图鉴与工作台的开放平面风格：不以卡片层层套盒，通过字阶对比、内缩细线与对齐留白建立主次 -->
  <!-- * 交互：未选节点时编辑全局计算与布局；选中节点时依次呈现主产能刻度、行内参数配置与统一下划线口径物料表 -->
  <!-- * 依赖：QuantWorkspace 工作区状态与 FlowNodeData 节点快照 -->
  <!-- * 边界：缺少满载数据时保留明确提示并自动退回期望口径；日夜主题全部遵循 --ds-* 语义变量 -->
  <aside class="inspector" aria-label="参数面板">
    <!-- ~ 模式一：导入蓝图只读回放 -->
    <template v-if="w.replay && w.inspection">
      <header class="inspector-head">
        <div class="head-text">
          <strong class="head-name" :title="w.sourceName">{{ w.sourceName }}</strong>
          <span class="head-role">只读回放</span>
        </div>
      </header>
      <div class="inspector-body">
        <div class="block is-top">
          <div class="pair-readout">
            <div>
              <span>建筑</span>
              <strong class="type-display">{{ w.inspection.summary.buildingCount }}</strong>
            </div>
            <div>
              <span>制造设备</span>
              <strong class="type-display">{{ w.inspection.machines.length }}</strong>
            </div>
          </div>
        </div>

        <div class="block">
          <div class="block-head">
            <h3>识别产线</h3>
            <span class="block-meta type-display">{{ importedRows.length }}</span>
          </div>
          <div class="row-list">
            <button
              v-for="row in importedRows"
              :key="row.recipeId"
              type="button"
              class="item-row is-click"
              :class="{'is-active': w.selectedBuildings.includes(row.first)}"
              @click="w.selectedBuildings = [row.first]"
            >
              <span class="row-name">{{ row.outputs }}</span>
              <span class="row-val type-display">× {{ row.count }}</span>
            </button>
          </div>
        </div>

        <div class="block">
          <div class="block-head">
            <h3>未喷涂理论产出</h3>
            <span class="block-meta type-display">/min</span>
          </div>
          <div class="row-list">
            <div v-for="output in w.inspection.outputs" :key="output.itemId" class="item-row">
              <ItemIcon :name="output.name" :size="16" />
              <span class="row-name">{{ output.name }}</span>
              <span class="row-val type-display">{{ w.number(output.ratePerMinute) }}</span>
            </div>
          </div>
        </div>

        <div v-if="w.inspection.unknownIds.length" class="block">
          <n-alert type="warning" class="inline-alert">无法识别的原型：{{ w.inspection.unknownIds.join('、') }}</n-alert>
        </div>

        <div class="block is-actions">
          <n-button size="small" type="primary" block @click="w.recalculateImport">
            <template #icon><ArrowRightLeft :size="14" /></template>
            转为量化目标
          </n-button>
        </div>
      </div>
    </template>

    <!-- ~ 模式二：选中节点检查器 -->
    <template v-else-if="node">
      <header class="inspector-head is-node">
        <ItemIcon :name="node.title" :size="24" />
        <div class="head-text">
          <strong class="head-name" :title="nodeTitle">{{ nodeTitle }}</strong>
          <span class="head-role" :class="nodeSubtitleTone" :title="nodeSubtitle">{{ nodeSubtitle }}</span>
        </div>
        <button type="button" class="icon-button" title="返回全局参数" aria-label="返回全局参数" @click="emit('clear')">
          <X :size="14" />
        </button>
      </header>

      <div class="inspector-body">
        <!-- ~ 产线节点 -->
        <template v-if="node.kind === 'production' && production">
          <!-- 主产能读数：直接铺在面板底面上，大号产出 + 负载比率 + 2px 刻线，不套外盒 -->
          <div class="block is-top">
            <div class="rate-stage">
              <div class="rate-main" :title="formatExactTooltip(production.outputExact)">
                <strong class="type-display">{{ w.formatExact(production.outputExact, production.outputCount) }}</strong>
                <span class="rate-unit">/min</span>
              </div>
              <span
                class="rate-load type-display"
                :class="{'is-full': capacity && !spareRat}"
                :title="formatExactTooltip(capacity?.utilizationExact)"
              >{{ capacity ? `${w.number(capacity.utilization * 100)}%` : '—' }}</span>
            </div>

            <div class="rate-sub">
              <span :title="formatExactTooltip(capacity?.outputPerMinuteExact)">
                满载 <b class="type-display">{{ capacity ? w.formatExact(capacity.outputPerMinuteExact, capacity.outputPerMinute) : '—' }}</b><template v-if="capacity">/min</template>
              </span>
              <span v-if="spareRat" class="sub-spare" :title="spareTooltip">
                余量 <b class="type-display">{{ spareText }}</b>/min
              </span>
              <span v-else-if="capacity" class="sub-full">已满载</span>
              <span v-else class="sub-warn">缺少满载数据</span>
            </div>

            <!-- 2px 负载刻度线：与画布节点同一语言，主色为负载、琥珀为未吃满余量 -->
            <div
              class="gauge"
              :class="{'has-spare': Boolean(spareRat), 'is-missing': !capacity}"
              :title="formatExactTooltip(capacity?.utilizationExact, '') || '满足期望所需负载'"
            >
              <i v-if="loadRatio !== null" class="gauge-fill" :style="{transform: `scaleX(${loadRatio.toFixed(4)})`}" />
            </div>

            <p v-if="!capacity" class="quiet-note is-warn">此方案未提供满负荷数据，请重新计算；不以期望产量代替。</p>

            <div v-if="selfRecycles.length" class="recycle-block">
              <span class="recycle-title"><RefreshCw :size="11" />本地自回流（净量已抵消）</span>
              <div
                v-for="item in selfRecycles"
                :key="item.itemId"
                class="recycle-line"
                :title="`内部回流精确分数：${item.fraction}/min`"
              >
                <ItemIcon :name="item.name" :size="15" />
                <span class="row-name">{{ item.name }}</span>
                <span class="row-val type-display">{{ item.decimal }}<small>/min</small></span>
              </div>
            </div>
          </div>

          <!-- 行内属性配置：标签左对齐、无底色控件融入面板，悬停浮现括角与底纹 -->
          <div class="block">
            <div class="prop-table">
              <div v-if="!node.isExtension && !node.pinnedRecipe" class="prop-row">
                <span class="prop-key">配方</span>
                <div class="prop-ctrl">
                  <IconSelect
                    size="small"
                    class="prop-select"
                    :value="w.itemRecipeChoices[w.itemName(node.itemId)] ?? 1"
                    :options="nodeRecipeOptions"
                    @update:value="value => w.updateRecipe(node!.itemId, Number(value))"
                  />
                </div>
              </div>

              <div class="prop-row">
                <span class="prop-key">设备</span>
                <div class="prop-ctrl">
                  <IconSelect
                    size="small"
                    class="prop-select"
                    :value="override.building"
                    :options="nodeBuildingOptions"
                    @update:value="value => w.updateOverride(recipe, {building: Number(value)})"
                  />
                </div>
              </div>

              <div class="prop-row" :class="{'is-locked': Boolean(node.pinnedRecipe)}">
                <span class="prop-key">台数</span>
                <div class="prop-ctrl is-machine">
                  <template v-if="node.pinnedRecipe">
                    <n-input-number
                      size="tiny"
                      class="prop-number"
                      :value="node.pinnedRecipe.machineCount ?? production.machineCount"
                      :min="1"
                      :max="100000"
                      :precision="0"
                      aria-label="锁定台数（正向推动）"
                      @update:value="value => value && w.updatePinnedRecipe(production!.recipeId, value)"
                    >
                      <template #suffix>台</template>
                    </n-input-number>
                    <button type="button" class="text-action is-active" title="取消台数锁定" @click="w.unpinRecipe(production.recipeId)">
                      <Unlock :size="11" />解锁
                    </button>
                  </template>
                  <template v-else>
                    <span class="machine-val">
                      <strong class="type-display">{{ production.machineCount }}</strong>
                      <small>台</small>
                    </span>
                    <button
                      type="button"
                      class="text-action"
                      :title="`锁定当前 ${production.machineCount} 台满负荷正向推动`"
                      @click="w.pinRecipe(production.recipeId, production.mainItemId, production.machineCount)"
                    >
                      <Lock :size="11" />锁定
                    </button>
                  </template>
                </div>
              </div>

              <div class="prop-row">
                <span class="prop-key">喷涂</span>
                <div class="prop-ctrl">
                  <IconSelect
                    size="small"
                    class="prop-select"
                    :value="override.productionMode"
                    :options="nodeSprayOptions"
                    @update:value="value => w.updateOverride(recipe, {productionMode: Number(value)})"
                  />
                </div>
              </div>

              <div v-if="override.productionMode > 0" class="prop-row">
                <span class="prop-key">点数</span>
                <div class="prop-ctrl">
                  <IconSelect
                    size="small"
                    class="prop-select"
                    :value="override.increasePoints"
                    :options="w.pointOptions"
                    @update:value="value => w.updateOverride(recipe, {increasePoints: Number(value)})"
                  />
                </div>
              </div>
            </div>

            <p v-if="override.productionMode > 0" class="quiet-note">
              重新生成时会按量化喷涂配置包含喷涂设备、供剂支路和外部增产剂入口；入口仍需在游戏内接入持续供料。
            </p>
          </div>

          <!-- 物料流量：下划线页签（与底部预览栏一致），入/出单字边栏直接铺开 -->
          <div class="block">
            <div class="block-head is-tabbed">
              <h3>物料<small class="type-display">/min</small></h3>
              <div v-if="capacity" class="line-tabs" role="tablist" aria-label="物料流量口径">
                <button
                  type="button"
                  role="tab"
                  class="line-tab"
                  :class="{'is-active': flowTab === 'expected'}"
                  :aria-selected="flowTab === 'expected'"
                  @click="flowTab = 'expected'"
                >期望</button>
                <button
                  type="button"
                  role="tab"
                  class="line-tab"
                  :class="{'is-active': flowTab === 'capacity'}"
                  :aria-selected="flowTab === 'capacity'"
                  @click="flowTab = 'capacity'"
                >满载</button>
                <button
                  type="button"
                  role="tab"
                  class="line-tab"
                  :class="{'is-active': flowTab === 'gross'}"
                  :aria-selected="flowTab === 'gross'"
                  title="查看满负荷机器毛物料（含本地回流与增产剂供剂）"
                  @click="flowTab = 'gross'"
                >毛流<i v-if="hasGrossDiff" class="tab-mark" aria-hidden="true" /></button>
              </div>
            </div>

            <p v-if="activeFlow.note" class="quiet-note">{{ activeFlow.note }}</p>

            <div class="flow-ledger">
              <div class="flow-band">
                <span class="flow-dir">入</span>
                <div class="flow-rows">
                  <div
                    v-for="item in activeFlow.inputs"
                    :key="item.key"
                    class="item-row"
                    :title="formatExactTooltip(item.exact)"
                  >
                    <ItemIcon :name="item.name" :size="16" />
                    <span class="row-name">{{ item.name }}</span>
                    <span class="row-val type-display">{{ w.formatExact(item.exact, item.rate) }}</span>
                  </div>
                  <span v-if="!activeFlow.inputs.length" class="row-empty">{{ activeFlow.emptyIn }}</span>
                </div>
              </div>

              <div class="flow-band is-out">
                <span class="flow-dir">出</span>
                <div class="flow-rows">
                  <div
                    v-for="item in activeFlow.outputs"
                    :key="item.key"
                    class="item-row"
                    :title="formatExactTooltip(item.exact)"
                  >
                    <ItemIcon :name="item.name" :size="16" />
                    <span class="row-name">{{ item.name }}</span>
                    <span class="row-val type-display">{{ w.formatExact(item.exact, item.rate) }}</span>
                  </div>
                  <span v-if="!activeFlow.outputs.length" class="row-empty">{{ activeFlow.emptyOut }}</span>
                </div>
              </div>
            </div>
          </div>

          <!-- 底部节点操作：克制的纯平文本操作行 -->
          <div class="block is-actions">
            <button
              v-if="node.isExtension"
              type="button"
              class="footer-action is-danger"
              @click="w.removeExtension(production.recipeId); emit('clear')"
            >
              <Trash2 :size="13" />
              <span>移除此扩展产线</span>
            </button>
            <button v-else type="button" class="footer-action" @click="w.toggleExternal(node.itemId, true)">
              <PackageOpen :size="13" />
              <span>改为外部供应</span>
            </button>
          </div>
        </template>

        <!-- ~ 目标节点 -->
        <template v-else-if="node.kind === 'target'">
          <template v-if="node.derivedTarget && !node.hasExplicitTarget">
            <div class="block is-top">
              <span class="stage-caption">正算派生交付</span>
              <div class="rate-stage" :title="formatExactTooltip(node.expectedExact)">
                <div class="rate-main">
                  <strong class="type-display">{{ w.formatExact(node.expectedExact, node.expectedRate) }}</strong>
                  <span class="rate-unit">/min</span>
                </div>
              </div>
              <p class="quiet-note">此产出由上游定量原输入或锁定产线正向推算得到。可在画布右键继续向后多跳扩展，或提升为显式需求锚点。</p>
            </div>
            <div class="block is-actions">
              <button type="button" class="footer-action is-brand" @click="w.promoteDerivedTarget(node.itemId)">
                <Plus :size="13" /><span>提升为显式需求目标</span>
              </button>
              <button type="button" class="footer-action" @click="w.convertTargetToSeedInput(node.itemId); emit('clear')">
                <PackageOpen :size="13" /><span>截断上游转为原输入起点</span>
              </button>
            </div>
          </template>
          <template v-else>
            <div class="block is-top">
              <label class="rate-editor">
                <span class="stage-caption">期望目标产量</span>
                <n-input-number
                  size="small"
                  class="flat-rate-input"
                  :value="node.expectedRate"
                  :min="0.000001"
                  :max="1000000000"
                  :show-button="false"
                  @update:value="value => value && w.setTargetRate(node!.itemId, value)"
                >
                  <template #suffix>/min</template>
                </n-input-number>
              </label>
              <p class="quiet-note">此处是期望需求；右击画布上的目标卡片可向后接续新配方，或截断上游转为原输入向后扩展。</p>
            </div>
            <div class="block is-actions">
              <button type="button" class="footer-action" @click="w.convertTargetToSeedInput(node.itemId); emit('clear')">
                <PackageOpen :size="13" /><span>截断上游转为原输入起点</span>
              </button>
              <button type="button" class="footer-action is-danger" :disabled="!w.canRemoveTarget" @click="w.removeTarget(node.itemId); emit('clear')">
                <Trash2 :size="13" /><span>移除目标</span>
              </button>
            </div>
          </template>
        </template>

        <!-- ~ 原料 / 外部供应节点 -->
        <template v-else-if="node.kind === 'source'">
          <template v-if="node.isSeedInput && node.fixedSupply">
            <div class="block is-top">
              <label class="rate-editor">
                <span class="stage-caption">原输入起点速率</span>
                <n-input-number
                  size="small"
                  class="flat-rate-input"
                  :value="node.fixedSupply.ratePerMinute"
                  :min="0.000001"
                  :max="1000000000"
                  :show-button="false"
                  @update:value="value => value && w.updateSeedInput(node!.itemId, {ratePerMinute: value})"
                >
                  <template #suffix>/min</template>
                </n-input-number>
              </label>
              <div class="line-tabs is-wide" role="radiogroup" aria-label="供给约束模式">
                <button
                  type="button"
                  role="radio"
                  class="line-tab"
                  :class="{'is-active': node.fixedSupply.mode === 'exact'}"
                  :aria-checked="node.fixedSupply.mode === 'exact'"
                  @click="w.updateSeedInput(node.itemId, {mode: 'exact'})"
                >正向吃满</button>
                <button
                  type="button"
                  role="radio"
                  class="line-tab"
                  :class="{'is-active': node.fixedSupply.mode === 'cap'}"
                  :aria-checked="node.fixedSupply.mode === 'cap'"
                  @click="w.updateSeedInput(node.itemId, {mode: 'cap'})"
                >限量配额</button>
              </div>
              <p class="quiet-note">此卡片尚未挂载下游消费配方。点击下方推荐配方或在画布上右击卡片即可向后生长产线。</p>
            </div>

            <div v-if="quickDownstream.length" class="block">
              <div class="block-head">
                <h3>快捷向后扩展</h3>
                <span class="block-meta type-display">{{ quickDownstream.length }}</span>
              </div>
              <div class="row-list">
                <button
                  v-for="opt in quickDownstream"
                  :key="opt.recipeId"
                  type="button"
                  class="item-row is-click"
                  @click="w.extendForwardConsume(node.itemId, opt)"
                >
                  <ItemIcon :name="opt.mainItemName" :size="16" />
                  <span class="row-name">{{ opt.recipeName }}</span>
                  <ArrowRight :size="12" class="row-arrow" />
                </button>
              </div>
            </div>

            <div class="block is-actions">
              <button type="button" class="footer-action is-danger" @click="w.removeSeedInput(node.itemId); emit('clear')">
                <Trash2 :size="13" /><span>移除原输入起点</span>
              </button>
            </div>
          </template>

          <template v-else-if="node.fixedSupply">
            <div class="block is-top">
              <label class="rate-editor">
                <span class="stage-caption">供给约束速率</span>
                <n-input-number
                  size="small"
                  class="flat-rate-input"
                  :value="node.fixedSupply.ratePerMinute"
                  :min="0.000001"
                  :max="1000000000"
                  :show-button="false"
                  @update:value="value => value && w.setFixedSupply(node!.itemId, value, node!.fixedSupply!.mode)"
                >
                  <template #suffix>/min</template>
                </n-input-number>
              </label>
              <div class="line-tabs is-wide" role="radiogroup" aria-label="供给约束模式">
                <button
                  type="button"
                  role="radio"
                  class="line-tab"
                  :class="{'is-active': node.fixedSupply.mode === 'exact'}"
                  :aria-checked="node.fixedSupply.mode === 'exact'"
                  @click="w.setFixedSupply(node.itemId, node.fixedSupply.ratePerMinute, 'exact', node.fixedSupply.rateExact)"
                >正向吃满</button>
                <button
                  type="button"
                  role="radio"
                  class="line-tab"
                  :class="{'is-active': node.fixedSupply.mode === 'cap'}"
                  :aria-checked="node.fixedSupply.mode === 'cap'"
                  @click="w.setFixedSupply(node.itemId, node.fixedSupply.ratePerMinute, 'cap', node.fixedSupply.rateExact)"
                >限量配额</button>
              </div>
              <p class="quiet-note">{{ node.fixedSupply.mode === 'exact' ? '正向吃满模式：严格消耗全部原输入并向后推算下游产出。' : '限量配额模式：优先吃满外供配额，不足部分自动本地补产。' }}</p>
            </div>
            <div class="block is-actions">
              <button type="button" class="footer-action" @click="w.removeFixedSupply(node.itemId)">
                <Unlock :size="13" /><span>取消供给约束</span>
              </button>
            </div>
          </template>

          <template v-else>
            <div class="block is-top">
              <span class="stage-caption">期望外部供应</span>
              <div class="rate-stage" :title="formatExactTooltip(node.expectedExact)">
                <div class="rate-main">
                  <strong class="type-display">{{ w.formatExact(node.expectedExact, node.expectedRate) }}</strong>
                  <span class="rate-unit">/min</span>
                </div>
              </div>
            </div>
            <div class="block is-actions">
              <button
                type="button"
                class="footer-action"
                @click="w.setFixedSupply(node.itemId, node.expectedExact ? node.expectedRate : (node.expectedRate || 60), 'exact', exactToInputText(node.expectedExact))"
              >
                <Lock :size="13" /><span>锁定为定量原输入</span>
              </button>
              <button v-if="w.isExternal(node.itemId)" type="button" class="footer-action" @click="w.toggleExternal(node.itemId, false)">
                <RefreshCw :size="13" /><span>改为本地生产</span>
              </button>
            </div>
          </template>
        </template>

        <!-- ~ 过剩副产物节点 -->
        <template v-else>
          <div class="block is-top">
            <span class="stage-caption is-error">预计持续过剩</span>
            <div class="rate-stage" :title="formatExactTooltip(node.expectedExact)">
              <div class="rate-main is-error">
                <strong class="type-display">{{ w.formatExact(node.expectedExact, node.expectedRate) }}</strong>
                <span class="rate-unit">/min</span>
              </div>
            </div>
            <p class="quiet-note">这是每分钟持续过剩的产物。可点击下方下游消化/闭环配方自动消解余量，或连接外部接收设施。</p>
          </div>

          <div v-if="quickDownstream.length" class="block">
            <div class="block-head">
              <h3>下游消化 / 闭环配方</h3>
              <span class="block-meta type-display">{{ quickDownstream.length }}</span>
            </div>
            <div class="row-list">
              <button
                v-for="opt in quickDownstream"
                :key="opt.recipeId"
                type="button"
                class="item-row is-click"
                @click="w.extendForwardConsume(node.itemId, opt, opt.isSelfLoop ? 'cycle' : 'consume')"
              >
                <ItemIcon :name="opt.mainItemName" :size="16" />
                <span class="row-name">{{ opt.recipeName }}</span>
                <ArrowRight :size="12" class="row-arrow" />
              </button>
            </div>
          </div>

          <div class="block is-actions">
            <button type="button" class="footer-action" @click="w.addTargetItem(node.itemId, node.expectedRate, exactToInputText(node.expectedExact))">
              <Plus :size="13" /><span>列为交付目标</span>
            </button>
          </div>
        </template>
      </div>
    </template>

    <!-- ~ 模式三：全局计算与布局参数 -->
    <!-- * 说明：与左侧「物品库」保持对称的平铺结构：标题不缀冗余图标，内缩细线分出目标、约束、蓝图布局与球面参数 -->
    <template v-else>
      <header class="inspector-head">
        <strong class="head-name">{{ w.blueprintEnabled ? '计算与布局' : '量化参数' }}</strong>
      </header>
      <div class="inspector-body">
        <!-- 期望目标 -->
        <div class="block is-top">
          <div class="block-head">
            <h3>期望目标</h3>
            <span class="block-meta type-display">{{ w.targets.length }}</span>
          </div>
          <div class="target-list">
            <div v-for="{target, options} in targetRows" :key="target.key" v-memo="[target, target.itemId, target.ratePerMinute, options, w.canRemoveTarget]" class="target-row ds-bracket-hover">
              <ItemIcon :name="target.itemId ? w.itemName(target.itemId) : ''" :size="24" />
              <div class="target-main">
                <IconSelect
                  :value="target.itemId"
                  filterable
                  :options="options"
                  :icon-size="0"
                  placeholder="选择物品"
                  class="target-item"
                  aria-label="目标物品"
                  @update:value="v => w.setTargetItem(target.key, v === null ? null : Number(v))"
                />
                <n-input-number
                  v-model:value="target.ratePerMinute"
                  size="tiny"
                  :min="0.000001"
                  :max="1000000000"
                  :show-button="false"
                  class="target-rate"
                  aria-label="期望目标产量"
                  @update:value="target.rateExact = undefined"
                >
                  <template #suffix>/min</template>
                </n-input-number>
              </div>
              <button
                type="button"
                class="icon-button"
                :disabled="!w.canRemoveTarget"
                aria-label="移除目标"
                @click="target.itemId ? w.removeTarget(target.itemId) : w.targets.splice(w.targets.indexOf(target), 1)"
              >
                <X :size="13" />
              </button>
            </div>
            <button type="button" class="target-add" :disabled="w.targets.length >= 100" @click="w.addTarget">
              <Plus :size="12" /><span>添加目标</span>
            </button>
          </div>
        </div>

        <!-- 定量原输入与待扩展起点 -->
        <div v-if="w.fixedSupplies.length || w.seedInputs.length" class="block">
          <div class="block-head">
            <h3>定量原输入</h3>
            <span class="block-meta type-display">{{ w.fixedSupplies.length + w.seedInputs.length }}</span>
          </div>
          <div class="target-list">
            <div v-for="supply in w.fixedSupplies" :key="`fs-${supply.key}`" class="supply-row">
              <ItemIcon :name="w.itemName(supply.itemId)" :size="20" />
              <div class="supply-main">
                <span class="supply-name">
                  <span class="row-name">{{ w.itemName(supply.itemId) }}</span>
                  <button
                    type="button"
                    class="mini-mode"
                    @click="w.setFixedSupply(supply.itemId, supply.ratePerMinute, supply.mode === 'exact' ? 'cap' : 'exact', supply.rateExact)"
                  >{{ supply.mode === 'exact' ? '吃满' : '配额' }}</button>
                </span>
                <n-input-number
                  size="tiny"
                  :value="supply.ratePerMinute"
                  :min="0.000001"
                  :max="1000000000"
                  :show-button="false"
                  class="target-rate"
                  @update:value="v => v && w.setFixedSupply(supply.itemId, v, supply.mode)"
                >
                  <template #suffix>/min</template>
                </n-input-number>
              </div>
              <button type="button" class="icon-button" aria-label="移除定量原输入" @click="w.removeFixedSupply(supply.itemId)">
                <X :size="13" />
              </button>
            </div>
            <div v-for="seed in w.seedInputs" :key="`seed-${seed.key}`" class="supply-row is-seed">
              <ItemIcon :name="w.itemName(seed.itemId)" :size="20" />
              <div class="supply-main">
                <span class="supply-name">
                  <span class="row-name">{{ w.itemName(seed.itemId) }}</span>
                  <em class="mini-draft">待扩展</em>
                </span>
                <n-input-number
                  size="tiny"
                  :value="seed.ratePerMinute"
                  :min="0.000001"
                  :max="1000000000"
                  :show-button="false"
                  class="target-rate"
                  @update:value="v => v && w.updateSeedInput(seed.itemId, {ratePerMinute: v})"
                >
                  <template #suffix>/min</template>
                </n-input-number>
              </div>
              <button type="button" class="icon-button" aria-label="移除草稿原输入" @click="w.removeSeedInput(seed.itemId)">
                <X :size="13" />
              </button>
            </div>
          </div>
        </div>

        <!-- 锁定产线台数 -->
        <div v-if="w.pinnedRecipes.length" class="block">
          <div class="block-head">
            <h3>锁定产线</h3>
            <span class="block-meta type-display">{{ w.pinnedRecipes.length }}</span>
          </div>
          <div class="row-list">
            <div v-for="pin in w.pinnedRecipes" :key="pin.key" class="item-row">
              <ItemIcon :name="w.itemName(pin.mainItemId)" :size="16" />
              <span class="row-name">{{ w.recipeNameById(pin.recipeId) || w.itemName(pin.mainItemId) }}</span>
              <span class="row-val type-display">{{ pin.machineCount ? `${pin.machineCount}台` : `${pin.rateExact ?? pin.ratePerMinute}/min` }}</span>
              <button type="button" class="row-clear" aria-label="取消产线锁定" @click="w.unpinRecipe(pin.recipeId)"><X :size="12" /></button>
            </div>
          </div>
        </div>

        <!-- 向后扩展配方 -->
        <div v-if="w.extensions.length" class="block">
          <div class="block-head">
            <h3>向后扩展配方</h3>
            <span class="block-meta type-display">{{ w.extensions.length }}</span>
          </div>
          <div class="row-list">
            <div v-for="ext in w.extensions" :key="ext.key" class="item-row">
              <ItemIcon :name="w.itemName(ext.mainItemId)" :size="16" />
              <span class="row-name">{{ w.recipeNameById(ext.recipeId) || w.itemName(ext.mainItemId) }}</span>
              <span class="row-tag">{{ extensionRoleLabel[ext.role] }}</span>
              <button type="button" class="row-clear" aria-label="移除扩展配方" @click="w.removeExtension(ext.recipeId)"><X :size="12" /></button>
            </div>
          </div>
        </div>

        <!-- 外部供应列表 -->
        <div v-if="w.mineralized.length" class="block">
          <div class="block-head">
            <h3>外部供应</h3>
            <span class="block-meta type-display">{{ w.mineralized.length }}</span>
          </div>
          <div class="chip-list">
            <span v-for="name in w.mineralized" :key="name" class="supply-chip">
              <ItemIcon :name="name" :size="15" />
              <span class="chip-text">{{ name }}</span>
              <button type="button" class="row-clear" :aria-label="`${name} 改为本地生产`" @click="w.mineralized = w.mineralized.filter(value => value !== name)"><X :size="11" /></button>
            </span>
          </div>
        </div>

        <!-- 计算参数（旧平面兼容模式） -->
        <div v-if="!w.automaticSurface" class="block">
          <div class="block-head">
            <h3>计算</h3>
          </div>
          <div class="prop-table">
            <div class="prop-row">
              <span class="prop-key is-wide">小数位</span>
              <div class="prop-ctrl">
                <n-input-number v-model:value="w.fixedNum" size="small" :min="0" :max="8" :precision="0" class="prop-number" />
              </div>
            </div>
            <div class="prop-row">
              <span class="prop-key is-wide">占地权重</span>
              <div class="prop-ctrl">
                <n-input-number v-model:value="w.spaceCost" size="small" :min="0" class="prop-number" />
              </div>
            </div>
            <div class="prop-row">
              <span class="prop-key is-wide">电力权重</span>
              <div class="prop-ctrl">
                <n-input-number v-model:value="w.powerCost" size="small" :min="0" class="prop-number" />
              </div>
            </div>
          </div>
        </div>

        <!-- 蓝图布局 / 默认设施与喷涂 -->
        <div class="block">
          <div class="block-head">
            <h3>{{ w.blueprintEnabled ? '蓝图布局' : '默认设施与喷涂' }}</h3>
          </div>

          <!-- 密度滑块：仅联动蓝图模式显示 -->
          <div v-if="w.blueprintEnabled" class="density-segment" :class="{'is-dense': w.density === 'dense'}" role="radiogroup" aria-label="布局密度">
            <i class="density-thumb ds-bracket" aria-hidden="true" />
            <button
              v-for="option in densityOptions"
              :key="option.value"
              type="button"
              role="radio"
              class="density-option"
              :class="{'is-active': w.density === option.value}"
              :aria-checked="w.density === option.value"
              @click="w.density = option.value"
            >
              {{ option.label }}<small>{{ option.code }}</small>
            </button>
          </div>

          <div class="equip-matrix">
            <div v-for="group in equipmentGroups" :key="group.key" class="equip-row">
              <span class="equip-label">{{ group.label }}</span>
              <div class="tile-group" role="radiogroup" :aria-label="group.label">
                <button
                  v-for="tile in group.tiles"
                  :key="tile.value"
                  type="button"
                  role="radio"
                  class="tile"
                  :class="{'is-active': group.selected === tile.value}"
                  :aria-checked="group.selected === tile.value"
                  :title="tile.label"
                  :aria-label="tile.label"
                  @click="group.pick(tile.value)"
                >
                  <ItemIcon :name="tile.icon" :size="20" />
                </button>
              </div>
            </div>
          </div>

          <!-- 全局增产剂 -->
          <div class="spray-group" role="radiogroup" aria-label="增产剂">
            <span class="sub-caption">增产剂</span>
            <div class="equip-matrix">
              <div v-for="row in sprayRows" :key="row.label" class="equip-row">
                <span class="equip-label">{{ row.label }}</span>
                <div class="tile-group is-nowrap">
                  <label v-for="tile in row.tiles" :key="tile.points" class="tile spray-tile" :title="tile.label">
                    <input
                      type="radio"
                      name="factory-global-spray"
                      :aria-label="tile.label"
                      :checked="w.selectedSpray?.mode === tile.mode && w.selectedSpray.points === tile.points"
                      :disabled="!w.sprayAvailable(tile.mode)"
                      @change="w.selectSpray(tile.mode, tile.points)"
                    />
                    <ItemIcon :name="tile.icon" :size="20" />
                  </label>
                </div>
              </div>
            </div>
          </div>

          <!-- 生成选项：仅联动蓝图模式显示 -->
          <div v-if="w.blueprintEnabled" class="spray-group">
            <span class="sub-caption">生成选项</span>
            <div class="tile-group" role="group" aria-label="生成选项">
              <button
                v-for="facility in facilityToggles"
                :key="facility.key"
                type="button"
                class="tile"
                :class="{'is-active': !facilityDisabled(facility) && w.layout[facility.key]}"
                :disabled="facilityDisabled(facility)"
                :aria-pressed="!facilityDisabled(facility) && w.layout[facility.key]"
                :title="facilityTitle(facility)"
                :aria-label="facility.label"
                @click="w.layout[facility.key] = !w.layout[facility.key]"
              >
                <ItemIcon :name="facility.icon" :size="20" />
              </button>
              <button
                type="button"
                class="tile counter-tile"
                :class="{'is-active': stationPilerActive}"
                :disabled="stationPilerDisabled"
                :aria-pressed="stationPilerActive"
                :title="stationPilerTitle"
                :aria-label="`存档物流站输出层数，当前 ${stationPilerLevel} 层`"
                @click="cycleStationPilerLevel"
              >
                <ItemIcon name="自动集装机" :size="20" />
                <span v-if="stationPilerActive" class="tile-badge type-display" aria-hidden="true">{{ stationPilerLevel }}</span>
              </button>
            </div>
          </div>

          <!-- 纯求解模式保留影响量化计算的研究站叠层，并给出切回联动蓝图入口 -->
          <div v-if="!w.blueprintEnabled" class="prop-table solver-extra">
            <div class="prop-row">
              <span class="prop-key is-wide">研究站层数</span>
              <div class="prop-ctrl">
                <n-input-number v-model:value="w.layout.maxLays" size="small" :min="1" :max="15" class="prop-number" />
              </div>
            </div>
          </div>
        </div>

        <!-- 球面与建筑参数（仅联动蓝图模式显示） -->
        <div v-if="w.blueprintEnabled" class="block">
          <div class="block-head">
            <h3>{{ w.density === 'dense' ? '建造位置' : '球面与参数' }}</h3>
          </div>

          <template v-if="w.density === 'dense'">
            <LatitudeGlobe
              v-model:value="latitudeZone"
              :options="w.denseLatitudeOptions"
              :disabled="w.loadingDataset || !w.denseLatitudeOptions.length"
              :placeholder="w.loadingDataset ? '读取位置…' : '后端需更新'"
            />
            <p v-if="w.denseLatitudeError && !w.loadingDataset" class="quiet-note is-warn" role="alert">{{ w.denseLatitudeError }}</p>
            <p v-else-if="w.denseLatitudeOption" class="quiet-note">{{ w.denseLatitudeOption.description }}</p>
          </template>

          <div class="prop-table">
            <div v-if="w.density !== 'dense'" class="prop-row">
              <span class="prop-key is-wide">球面策略</span>
              <div class="prop-ctrl">
                <IconSelect v-model:value="surfaceMode" size="small" class="prop-select" :options="surfaceModes" />
              </div>
            </div>
            <div v-if="w.density !== 'dense' && !w.automaticSurface" class="prop-row">
              <span class="prop-key is-wide">单列机器</span>
              <div class="prop-ctrl">
                <n-input-number v-model:value="w.layout.maxMachineInALine" size="small" :min="1" :max="200" class="prop-number" />
              </div>
            </div>
            <div class="prop-row">
              <span class="prop-key is-wide">研究站层数</span>
              <div class="prop-ctrl">
                <n-input-number v-model:value="w.layout.maxLays" size="small" :min="1" :max="15" class="prop-number" />
              </div>
            </div>
            <div v-if="w.density !== 'dense' && !w.automaticSurface" class="prop-row">
              <span class="prop-key is-wide">街区宽度</span>
              <div class="prop-ctrl">
                <n-input-number v-model:value="w.layout.blockWidthLimit" size="small" :min="10" :max="500" class="prop-number" />
              </div>
            </div>
            <div v-if="w.density !== 'dense' && !w.automaticSurface" class="prop-row">
              <span class="prop-key is-wide">排列方式</span>
              <div class="prop-ctrl">
                <IconSelect v-model:value="w.layout.mergeType" size="small" class="prop-select" :options="merges" />
              </div>
            </div>
          </div>

          <n-checkbox v-if="w.density !== 'dense' && w.automaticSurface" v-model:checked="w.surfaceLayout.expandAdjacent" size="small" class="expand-check">
            容量不足时将后续产线扩展到邻圈
          </n-checkbox>
        </div>

        <!-- 调试（仅联动蓝图模式显示） -->
        <div v-if="w.blueprintEnabled" class="block is-compact">
          <div class="switch-row">
            <span>调试模式<small>显示生成事件</small></span>
            <n-switch v-model:value="generationDebugOptions.debugMode" size="small" aria-label="调试模式" />
          </div>
        </div>
      </div>
    </template>
  </aside>
</template>

<style scoped lang="scss">
// =============== 检查器外壳与顶栏 ===============
// 说明：开放平面式工程检查器，与左侧物品库同属一层底面；不给每个分区套卡片盒，仅靠排版比例、对齐列线与内缩细线建立秩序。
.inspector {
  display: flex;
  width: clamp(248px, 21vw, 288px);
  min-height: 0;
  flex: 0 0 auto;
  flex-direction: column;
  border-left: 1px solid var(--ds-border-subtle);
  background: color-mix(in srgb, var(--ds-bg-panel) 70%, transparent);
  color: var(--ds-text-primary);
}

.inspector-head {
  display: flex;
  min-height: 40px;
  flex: 0 0 auto;
  align-items: center;
  gap: 9px;
  border-bottom: 1px solid var(--ds-border-subtle);
  padding: 6px 10px 6px 16px;
}

.inspector-head.is-node {
  min-height: 50px;
  padding: 8px 10px 8px 16px;
}

.head-text {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 1px;
}

.head-name {
  overflow: hidden;
  color: var(--ds-text-primary);
  font-size: 13.5px;
  font-weight: 700;
  line-height: 1.25;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.inspector-head.is-node .head-name {
  font-size: 14.5px;
}

.head-role {
  overflow: hidden;
  color: var(--ds-text-muted);
  font-size: 11px;
  line-height: 1.3;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.head-role.is-brand { color: var(--ds-brand); }
.head-role.is-success { color: var(--ds-success); }
.head-role.is-error { color: var(--ds-error); }

.inspector-body {
  display: flex;
  min-height: 0;
  flex: 1;
  flex-direction: column;
  overflow-x: hidden;
  overflow-y: auto;
  padding: 0 16px 16px;
}

// =============== 分区节奏（内缩细线，无外框盒） ===============
.block {
  display: flex;
  flex-direction: column;
  gap: 8px;
  border-top: 1px solid var(--ds-border-subtle);
  padding: 13px 0;
}

.block.is-top {
  border-top: 0;
  padding-top: 12px;
}

.block.is-compact {
  padding: 11px 0 4px;
}

.block.is-actions {
  gap: 2px;
  padding: 10px 0 2px;
}

.block-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}

.block-head.is-tabbed {
  align-items: center;
  margin-bottom: 2px;
}

.block-head h3 {
  margin: 0;
  color: var(--ds-text-secondary);
  font-size: 11.5px;
  font-weight: 600;
  line-height: 1.2;
}

.block-head h3 small {
  margin-left: 3px;
  color: var(--ds-text-muted);
  font-size: 10px;
  font-weight: 400;
}

.block-meta {
  color: var(--ds-text-muted);
  font-size: 11px;
}

// =============== 主产能读数与 2px 刻线 ===============
.stage-caption {
  color: var(--ds-text-muted);
  font-size: 11px;
  line-height: 1.2;
}

.stage-caption.is-error {
  color: var(--ds-error);
}

.rate-stage {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}

.rate-main {
  display: flex;
  min-width: 0;
  align-items: baseline;
  gap: 3px;
}

.rate-main strong {
  overflow-wrap: anywhere;
  color: var(--ds-text-primary);
  font-size: 27px;
  font-weight: 600;
  line-height: 1;
}

.rate-main.is-error strong {
  color: var(--ds-error);
}

.rate-unit {
  flex: 0 0 auto;
  color: var(--ds-text-muted);
  font-size: 11.5px;
}

.rate-load {
  flex: 0 0 auto;
  color: var(--ds-text-secondary);
  font-size: 13.5px;
  font-weight: 600;
  line-height: 1;
}

.rate-load.is-full {
  color: var(--ds-success);
}

.rate-sub {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  justify-content: space-between;
  gap: 4px 10px;
  margin-top: -2px;
  color: var(--ds-text-muted);
  font-size: 11px;
  line-height: 1.3;
}

.rate-sub b {
  color: var(--ds-text-secondary);
  font-weight: 500;
}

.sub-spare {
  color: var(--ds-warning);
}

.sub-spare b {
  color: inherit;
  font-weight: 600;
}

.sub-full {
  color: var(--ds-success);
}

.sub-warn {
  color: var(--ds-warning);
}

// 2px 细刻线：直接呼应画布节点卡片的 .fnode-meter
.gauge {
  position: relative;
  height: 2px;
  margin-top: 2px;
  overflow: hidden;
  background: var(--ds-border-subtle);
}

.gauge.has-spare {
  background: color-mix(in srgb, var(--ds-warning) 55%, var(--ds-border-subtle));
}

.gauge.is-missing {
  background: repeating-linear-gradient(
    90deg,
    var(--ds-border-default) 0 4px,
    transparent 4px 8px
  );
}

.gauge-fill {
  position: absolute;
  inset: 0;
  background: var(--ds-brand);
  transform-origin: left center;
  transition: transform 240ms cubic-bezier(0.22, 1, 0.36, 1);
}

.recycle-block {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-top: 4px;
  padding-top: 8px;
  border-top: 1px dashed var(--ds-border-subtle);
}

.recycle-title {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--ds-brand);
  font-size: 10.5px;
  font-weight: 600;
}

.recycle-line {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--ds-text-secondary);
  font-size: 11.5px;
}

// =============== 行内属性表（无底色融入，悬停激活） ===============
.prop-table {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.prop-table.solver-extra {
  margin-top: 8px;
}

.prop-row {
  display: grid;
  min-height: 28px;
  grid-template-columns: 40px minmax(0, 1fr);
  align-items: center;
  gap: 8px;
}

.prop-row:has(.prop-key.is-wide) {
  grid-template-columns: 64px minmax(0, 1fr);
}

.prop-key {
  color: var(--ds-text-muted);
  font-size: 11.5px;
  white-space: nowrap;
}

.prop-row.is-locked .prop-key {
  color: var(--ds-brand);
  font-weight: 600;
}

.prop-ctrl {
  display: flex;
  min-width: 0;
  align-items: center;
}

.prop-ctrl.is-machine {
  justify-content: space-between;
  gap: 8px;
  padding-left: 6px;
}

.machine-val {
  display: inline-flex;
  align-items: baseline;
  gap: 3px;
}

.machine-val strong {
  color: var(--ds-text-primary);
  font-size: 14px;
  font-weight: 600;
}

.machine-val small {
  color: var(--ds-text-muted);
  font-size: 11px;
}

// 静默内联操作：无边框、无灰底，仅悬停显露底纹与强调色
.text-action {
  display: inline-flex;
  height: 24px;
  flex: 0 0 auto;
  align-items: center;
  gap: 4px;
  border: 0;
  border-radius: 2px;
  padding: 0 6px;
  background: transparent;
  color: var(--ds-text-muted);
  font-size: 11px;
  cursor: pointer;
  transition: background-color 130ms ease, color 130ms ease;
}

.text-action:hover {
  background: var(--ds-hover-bg);
  color: var(--ds-text-primary);
}

.text-action.is-active {
  color: var(--ds-brand);
}

// 融入面板的选择框与数值框：静止无底色，悬停或聚焦才显浅底与括角（与游戏图鉴筛选控件一致）
.inspector .prop-select {
  width: 100%;
}

.inspector .prop-select :deep(.n-base-selection) {
  --n-color: transparent !important;
  --n-color-active: var(--ds-hover-bg) !important;
  --n-padding-single-left: 6px !important;
}

// 无图标选项（如「不喷涂」「自动模式」）在闭合态去掉空白占位，与上方图标列和数值列严格左对齐；弹出菜单在 body 下不受影响。
.inspector .prop-select :deep(.qf-select-blank) {
  display: none;
}

.inspector .prop-select:hover :deep(.n-base-selection) {
  --n-color: var(--ds-hover-bg) !important;
}

.prop-number {
  width: 100%;
}

.inspector .prop-number :deep(.n-input) {
  --n-color: transparent !important;
  --n-color-focus: var(--ds-hover-bg) !important;
  --n-padding-left: 6px !important;
  --n-padding-right: 4px !important;
  --n-border: 1px solid transparent !important;
  --n-border-hover: 1px solid var(--ds-border-subtle) !important;
  --n-border-focus: 1px solid var(--ds-border-strong) !important;
  --n-box-shadow-focus: none !important;
}

.inspector .prop-number:hover :deep(.n-input) {
  --n-color: var(--ds-hover-bg) !important;
}

// 目标/原料节点的平铺大号速率输入
.rate-editor {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.inspector .flat-rate-input {
  width: 100%;
}

.inspector .flat-rate-input :deep(.n-input) {
  --n-color: var(--ds-hover-bg) !important;
  --n-color-focus: var(--ds-bg-panel-elevated) !important;
  --n-border: 1px solid transparent !important;
  --n-border-hover: 1px solid var(--ds-border-default) !important;
  --n-border-focus: 1px solid var(--ds-brand) !important;
  --n-box-shadow-focus: none !important;
  --n-font-size: 16px !important;
  --n-height: 32px !important;
}

// =============== 下划线页签（与下层预览标签栏同源） ===============
.line-tabs {
  display: inline-flex;
  align-items: center;
  gap: 12px;
}

.line-tabs.is-wide {
  display: flex;
  gap: 16px;
  border-bottom: 1px solid var(--ds-border-subtle);
}

.line-tab {
  position: relative;
  display: inline-flex;
  height: 24px;
  align-items: center;
  gap: 3px;
  border: 0;
  padding: 0 1px;
  background: transparent;
  color: var(--ds-text-muted);
  font-size: 11.5px;
  white-space: nowrap;
  cursor: pointer;
  transition: color 140ms ease;
}

.line-tab::after {
  content: '';
  position: absolute;
  right: 0;
  bottom: 0;
  left: 0;
  height: 1.5px;
  background: var(--ds-brand);
  transform: scaleX(0);
  transition: transform 160ms ease;
}

.line-tab:hover {
  color: var(--ds-text-primary);
}

.line-tab.is-active {
  color: var(--ds-text-primary);
  font-weight: 600;
}

.line-tab.is-active::after {
  transform: scaleX(1);
}

.tab-mark {
  width: 4px;
  height: 4px;
  border-radius: 50%;
  background: var(--ds-brand);
}

// =============== 物料账本与列表行 ===============
.flow-ledger {
  display: flex;
  flex-direction: column;
}

.flow-band {
  display: grid;
  grid-template-columns: 18px minmax(0, 1fr);
  align-items: start;
  gap: 4px;
  padding: 2px 0;
}

.flow-band.is-out {
  margin-top: 4px;
  padding-top: 6px;
  border-top: 1px dashed var(--ds-border-subtle);
}

.flow-dir {
  padding-top: 4px;
  color: var(--ds-text-muted);
  font-size: 10.5px;
  line-height: 1.2;
}

.flow-rows,
.row-list {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 1px;
}

.item-row {
  display: flex;
  width: 100%;
  min-height: 25px;
  align-items: center;
  gap: 7px;
  border: 0;
  border-radius: 2px;
  padding: 2px 4px;
  margin: 0 -4px;
  width: calc(100% + 8px);
  background: transparent;
  color: var(--ds-text-secondary);
  font-size: 12px;
  text-align: left;
  transition: background-color 120ms ease, color 120ms ease;
}

.item-row:hover {
  background: var(--ds-hover-bg);
}

.item-row.is-click {
  cursor: pointer;
}

.item-row.is-click:hover,
.item-row.is-active {
  background: var(--ds-active-bg);
  color: var(--ds-text-primary);
}

.row-name {
  min-width: 0;
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.row-val {
  flex: 0 0 auto;
  color: var(--ds-text-primary);
  font-size: 12.5px;
  font-weight: 500;
}

.row-val small {
  margin-left: 1px;
  color: var(--ds-text-muted);
  font-size: 10px;
  font-weight: 400;
}

.row-tag {
  flex: 0 0 auto;
  color: var(--ds-text-muted);
  font-size: 10.5px;
}

.row-empty {
  padding: 3px 0;
  color: var(--ds-text-muted);
  font-size: 11px;
}

.row-arrow {
  flex: 0 0 auto;
  color: var(--ds-text-muted);
}

.row-clear {
  display: inline-flex;
  width: 18px;
  height: 18px;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  border: 0;
  border-radius: 2px;
  padding: 0;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
}

.row-clear:hover {
  background: var(--ds-hover-bg);
  color: var(--ds-text-primary);
}

.quiet-note {
  margin: 0;
  color: var(--ds-text-muted);
  font-size: 10.5px;
  line-height: 1.55;
}

.quiet-note.is-warn {
  color: var(--ds-warning);
}

// =============== 底部静默操作行 ===============
.footer-action {
  display: flex;
  width: calc(100% + 12px);
  height: 30px;
  align-items: center;
  gap: 7px;
  margin: 0 -6px;
  border: 0;
  border-radius: 2px;
  padding: 0 6px;
  background: transparent;
  color: var(--ds-text-secondary);
  font-size: 12px;
  text-align: left;
  cursor: pointer;
  transition: background-color 130ms ease, color 130ms ease;
}

.footer-action:hover:not(:disabled) {
  background: var(--ds-hover-bg);
  color: var(--ds-text-primary);
}

.footer-action.is-brand {
  color: var(--ds-brand);
}

.footer-action.is-brand:hover:not(:disabled) {
  background: var(--ds-active-bg);
}

.footer-action.is-danger {
  color: var(--ds-error);
}

.footer-action.is-danger:hover:not(:disabled) {
  background: var(--ds-error-bg);
  color: var(--ds-error);
}

.footer-action:disabled {
  cursor: not-allowed;
  opacity: 0.38;
}

// =============== 回放双指标 ===============
.pair-readout {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

.pair-readout > div {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.pair-readout span {
  color: var(--ds-text-muted);
  font-size: 10.5px;
}

.pair-readout strong {
  color: var(--ds-text-primary);
  font-size: 20px;
  font-weight: 600;
  line-height: 1.1;
}

// =============== 全局模式：目标、供给与设备矩阵 ===============
.target-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.target-row {
  --bracket-color: var(--ds-brand);
  --bracket-size: 8px;
  display: flex;
  align-items: center;
  gap: 8px;
  border-radius: 2px;
  padding: 5px 4px 5px 6px;
  background: color-mix(in srgb, var(--ds-bg-panel-elevated) 72%, transparent);
  transition: background-color 140ms ease;
}

.target-row > * {
  position: relative;
  z-index: 1;
}

.target-row:hover,
.target-row:focus-within {
  background: var(--ds-bg-panel-elevated);
}

.target-main {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 2px;
}

.target-item {
  min-width: 0;
}

.target-item :deep(.n-base-selection) {
  --n-border: 1px solid transparent !important;
  --n-color: transparent !important;
  --n-padding-single-left: 2px !important;
  --n-font-size: 13px !important;
  font-weight: 600;
}

.target-rate {
  width: 100%;
}

.target-rate :deep(.n-input) {
  --n-border: 1px solid transparent !important;
  --n-color: var(--ds-hover-bg) !important;
  --n-padding-left: 5px !important;
  --n-font-size: 12px !important;
  font-family: var(--ds-font-display);
  font-variant-numeric: tabular-nums;
}

.target-add {
  display: inline-flex;
  height: 26px;
  align-items: center;
  justify-content: center;
  gap: 4px;
  border: 1px dashed var(--ds-border-default);
  border-radius: 2px;
  background: transparent;
  color: var(--ds-text-muted);
  font-size: 11.5px;
  cursor: pointer;
  transition: border-color 140ms ease, color 140ms ease;
}

.target-add:hover:not(:disabled) {
  border-color: var(--ds-brand);
  color: var(--ds-brand);
}

.target-add:disabled {
  cursor: not-allowed;
  opacity: 0.38;
}

.supply-row {
  display: flex;
  align-items: center;
  gap: 8px;
  border-bottom: 1px solid var(--ds-border-subtle);
  padding: 5px 2px 7px;
}

.supply-row:last-child {
  border-bottom: 0;
  padding-bottom: 2px;
}

.supply-row.is-seed {
  border-bottom-style: dashed;
  border-bottom-color: color-mix(in srgb, var(--ds-brand) 48%, var(--ds-border-subtle));
}

.supply-main {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 3px;
}

.supply-name {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--ds-text-primary);
  font-size: 12px;
  font-weight: 600;
}

.mini-mode {
  margin-left: auto;
  flex: 0 0 auto;
  border: 0;
  border-radius: 2px;
  padding: 1px 5px;
  background: var(--ds-hover-bg);
  color: var(--ds-brand);
  font-size: 10px;
  font-weight: 500;
  cursor: pointer;
}

.mini-mode:hover {
  background: var(--ds-active-bg);
}

.mini-draft {
  margin-left: auto;
  color: var(--ds-brand);
  font-size: 10px;
  font-style: normal;
  font-weight: 500;
}

.chip-list {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.supply-chip {
  display: inline-flex;
  max-width: 100%;
  height: 23px;
  align-items: center;
  gap: 5px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 2px;
  padding: 0 2px 0 5px;
  background: transparent;
  color: var(--ds-text-secondary);
  font-size: 11px;
}

.chip-text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

// 密度切换滑块：保留全局括角与底部品牌色微光
.density-segment {
  position: relative;
  display: grid;
  height: 30px;
  grid-template-columns: 1fr 1fr;
  border-radius: 2px;
  background: var(--ds-hover-bg);
}

.density-segment::before {
  position: absolute;
  top: 9px;
  bottom: 9px;
  left: 50%;
  width: 1px;
  background: var(--ds-border-subtle);
  content: '';
}

.density-thumb {
  --bracket-color: var(--ds-brand);
  --bracket-size: 8px;
  position: absolute;
  top: 0;
  bottom: 0;
  left: 0;
  width: 50%;
  border-radius: 2px;
  background: var(--ds-active-bg);
  box-shadow: var(--ds-active-glow);
  transition: transform 260ms cubic-bezier(0.22, 1, 0.36, 1);
}

.density-thumb::before {
  position: absolute;
  right: 30%;
  bottom: 0;
  left: 30%;
  height: 1px;
  background: var(--ds-brand);
  box-shadow: 0 0 6px var(--ds-brand-glow);
  content: '';
}

.density-segment.is-dense .density-thumb {
  transform: translateX(100%);
}

.density-option {
  position: relative;
  z-index: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  border: 0;
  padding: 0 6px;
  background: transparent;
  color: var(--ds-text-muted);
  font-size: 12px;
  line-height: 1;
  cursor: pointer;
  transition: color 140ms ease;
}

.density-option:hover {
  color: var(--ds-text-secondary);
}

.density-option.is-active {
  color: var(--ds-text-primary);
  font-weight: 600;
}

.density-option small {
  margin-right: -0.1em;
  font-family: var(--ds-font-display);
  font-size: 9px;
  font-weight: 400;
  line-height: 1;
  letter-spacing: 0.1em;
  opacity: 0.7;
}

.density-option.is-active small {
  color: var(--ds-brand);
  opacity: 1;
}

.density-option:focus-visible {
  outline: 1px solid var(--ds-brand);
  outline-offset: -1px;
}

// 设备与生成选项方块矩阵
.equip-matrix {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.equip-row {
  display: flex;
  min-height: 30px;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.equip-label {
  flex: 0 0 auto;
  color: var(--ds-text-muted);
  font-size: 11.5px;
  white-space: nowrap;
}

.spray-group {
  display: flex;
  flex-direction: column;
  gap: 5px;
  margin-top: 2px;
}

.sub-caption {
  color: var(--ds-text-muted);
  font-size: 10.5px;
  line-height: 1.2;
}

.tile-group {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 4px;
}

.tile-group.is-nowrap {
  flex: 0 0 auto;
  flex-wrap: nowrap;
}

.tile {
  display: flex;
  width: 30px;
  height: 30px;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 2px;
  padding: 0;
  background: transparent;
  cursor: pointer;
  transition: border-color 140ms ease, background-color 140ms ease;
}

.tile:hover:not(:disabled) {
  border-color: var(--ds-border-strong);
  background: var(--ds-hover-bg);
}

.tile:disabled {
  cursor: not-allowed;
  opacity: 0.36;
}

.counter-tile {
  position: relative;
}

.tile-badge {
  position: absolute;
  right: -1px;
  bottom: -1px;
  display: inline-flex;
  min-width: 13px;
  height: 13px;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--ds-bg-panel);
  border-radius: 2px;
  padding: 0 2px;
  background: var(--ds-brand);
  color: var(--ds-brand-contrast-text);
  font-size: 9px;
  font-weight: 700;
  line-height: 1;
  pointer-events: none;
}

.spray-tile {
  position: relative;
}

.spray-tile input {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  margin: 0;
  opacity: 0;
  cursor: inherit;
}

.spray-tile:has(:disabled) {
  opacity: 0.36;
  cursor: not-allowed;
}

.spray-tile:has(:focus-visible) {
  outline: 2px solid var(--ds-brand);
  outline-offset: 1px;
}

.tile.is-active,
.spray-tile:has(:checked) {
  border-color: var(--ds-brand);
  background: var(--ds-active-bg);
  box-shadow: var(--ds-active-glow);
}

.expand-check :deep(.n-checkbox__label) {
  font-size: 11px;
  color: var(--ds-text-secondary);
}

.switch-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  color: var(--ds-text-secondary);
  font-size: 11.5px;
}

.switch-row small {
  margin-left: 6px;
  color: var(--ds-text-muted);
  font-size: 10.5px;
}

.icon-button {
  display: inline-flex;
  width: 24px;
  height: 24px;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  border: 0;
  border-radius: 2px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
  transition: background-color 130ms ease, color 130ms ease;
}

.icon-button:hover:not(:disabled) {
  background: var(--ds-hover-bg);
  color: var(--ds-text-primary);
}

.icon-button:disabled {
  cursor: not-allowed;
  opacity: 0.38;
}

.inline-alert {
  font-size: 11.5px;
}

.inspector :deep(.n-input),
.inspector :deep(.n-base-selection) {
  --n-border-radius: 2px !important;
}

.inspector :deep(.n-input-number .n-input__input-el) {
  font-family: var(--ds-font-display);
  font-variant-numeric: tabular-nums;
}

@media (prefers-reduced-motion: reduce) {
  .density-thumb,
  .gauge-fill,
  .line-tab::after {
    transition: none;
  }
}
</style>
