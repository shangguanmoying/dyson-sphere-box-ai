<script setup lang="ts">
import {AlertTriangle, CheckCircle2, ChevronUp, Layers, Plus, Sparkles, Wrench, X} from '@lucide/vue'
import {computed, ref, watch} from 'vue'
import type {QuantWorkspace} from '../../../composables/dysonSphere/useQuantWorkspace'
import {divRat, makeRat, mulRat, ONE_RAT, parseExactOrNumber, ratToExactInputText, ratToNumber, ZERO_RAT} from '../../../pages/services/dysonSphere/factory-exact'
import {evaluateOilCycleFeasibility, type OilControlMode, type OilSourceRoute} from '../../../pages/services/dysonSphere/factory-oil-cycle'
import ItemIcon from './item-icon.vue'

// =============== 画布外置多级出口与油氢控制舱 ===============
// 职责：将油氢双出口闭环控制、L1-L4 简明去向、多级优先出口（deliverItemIds）与物理优先核验抽离至右侧「计算与布局」面板之外，作为画布左下角非模态浮动控制舱按需展开。
// 边界：未启用且收起时不在画布占位；启用后收起为单行 28px 状态胶囊；所有求解变更仍统一委托 useQuantWorkspace 原子方法执行。

const props = defineProps<{w: QuantWorkspace}>()
const open = defineModel<boolean>('open', {default: false})

const cycle = computed(() => props.w.oilCycle)
const hasAnyCascadeState = computed(() => cycle.value.active || props.w.deliverItemIds.length > 0)
const pickerOpen = ref(false)

// 可追加声明为多级优先出口的活跃本地产出物品（自动排除已勾选项）。
const addableDeliverItems = computed(() =>
  props.w.activeDeliverableItems.filter(item => !props.w.isDeliverItem(item.itemId)),
)

// =============== 油氢闭环草稿与实时同步 ===============
const draftRoute = ref<OilSourceRoute>('crude')
const draftMode = ref<OilControlMode>('dual-target')
const draftG = ref<number>(60)
const draftGExact = ref<string | undefined>(undefined)
const draftH = ref<number>(30)
const draftHExact = ref<string | undefined>(undefined)
const draftOil = ref<number>(30)
const draftOilExact = ref<string | undefined>(undefined)
const draftCoal = ref<number>(30)
const draftCoalExact = ref<string | undefined>(undefined)

watch(
  () => [
    cycle.value.active,
    cycle.value.route,
    cycle.value.controlMode,
    cycle.value.graphiteRate,
    cycle.value.graphiteExact,
    cycle.value.hydrogenRate,
    cycle.value.hydrogenExact,
    cycle.value.oilSupplyRate,
    cycle.value.oilSupplyExact,
    cycle.value.coalSupplyRate,
    cycle.value.coalSupplyExact,
  ] as const,
  ([active, route, mode, g, gExact, h, hExact, oil, oilExact, coal, coalExact]) => {
    if (!active) return
    draftRoute.value = route
    draftMode.value = mode
    draftG.value = g
    draftGExact.value = gExact
    draftH.value = h
    draftHExact.value = hExact
    draftOil.value = oil
    draftOilExact.value = oilExact
    draftCoal.value = coal
    draftCoalExact.value = coalExact
  },
  {immediate: true},
)

watch(open, value => {
  if (!value) pickerOpen.value = false
})

const liveFeasibility = computed(() => {
  if (cycle.value.active) return cycle.value.feasibility
  return evaluateOilCycleFeasibility(
    draftRoute.value,
    draftMode.value,
    {
      graphite: parseExactOrNumber(draftGExact.value, draftG.value) ?? ZERO_RAT,
      hydrogen: parseExactOrNumber(draftHExact.value, draftH.value) ?? ZERO_RAT,
      oilSupply: parseExactOrNumber(draftOilExact.value, draftOil.value) ?? ZERO_RAT,
      coalSupply: parseExactOrNumber(draftCoalExact.value, draftCoal.value) ?? ZERO_RAT,
    },
    {
      hydrogen: cycle.value.layers.l3TotalH,
      graphite: cycle.value.layers.internalGraphiteDemand,
    },
    cycle.value.plasmaExtraMultiplier ?? ONE_RAT,
    props.w.effectiveFixedNum,
  )
})

const oilItemName = computed(() => draftRoute.value === 'crude' ? '原油' : '精炼油')

const commitLive = (patch?: Partial<{
  route: OilSourceRoute
  controlMode: OilControlMode
  graphiteRate: number
  graphiteExact: string | undefined
  hydrogenRate: number
  hydrogenExact: string | undefined
  oilSupplyRate: number
  oilSupplyExact: string | undefined
  coalSupplyRate: number
  coalSupplyExact: string | undefined
  replaceUnrelated: boolean
}>): void => {
  const nextRoute = patch?.route ?? draftRoute.value
  const nextMode = patch?.controlMode ?? draftMode.value
  const nextG = patch?.graphiteRate ?? draftG.value
  const nextGExact = patch && 'graphiteExact' in patch ? patch.graphiteExact : (patch?.graphiteRate !== undefined ? undefined : draftGExact.value)
  const nextH = patch?.hydrogenRate ?? draftH.value
  const nextHExact = patch && 'hydrogenExact' in patch ? patch.hydrogenExact : (patch?.hydrogenRate !== undefined ? undefined : draftHExact.value)
  const nextOil = patch?.oilSupplyRate ?? draftOil.value
  const nextOilExact = patch && 'oilSupplyExact' in patch ? patch.oilSupplyExact : (patch?.oilSupplyRate !== undefined ? undefined : draftOilExact.value)
  const nextCoal = patch?.coalSupplyRate ?? draftCoal.value
  const nextCoalExact = patch && 'coalSupplyExact' in patch ? patch.coalSupplyExact : (patch?.coalSupplyRate !== undefined ? undefined : draftCoalExact.value)
  draftRoute.value = nextRoute
  draftMode.value = nextMode
  draftG.value = nextG
  draftGExact.value = nextGExact
  draftH.value = nextH
  draftHExact.value = nextHExact
  draftOil.value = nextOil
  draftOilExact.value = nextOilExact
  draftCoal.value = nextCoal
  draftCoalExact.value = nextCoalExact

  if (!cycle.value.active && patch?.replaceUnrelated === undefined) return
  props.w.applyOilCyclePreset({
    route: nextRoute,
    controlMode: nextMode,
    graphiteRate: nextG,
    graphiteExact: nextGExact,
    hydrogenRate: nextH,
    hydrogenExact: nextHExact,
    oilSupplyRate: nextOil,
    oilSupplyExact: nextOilExact,
    coalSupplyRate: nextCoal,
    coalSupplyExact: nextCoalExact,
    replaceUnrelated: patch?.replaceUnrelated ?? false,
  })
}

const pickRoute = (route: OilSourceRoute): void => {
  if (draftRoute.value === route) return
  commitLive({route})
}

const pickMode = (mode: OilControlMode): void => {
  if (draftMode.value === mode) return
  commitLive({controlMode: mode})
}

const onDualRateUpdate = (kind: 'g' | 'h', value: number | null): void => {
  if (value === null || !Number.isFinite(value)) return
  if (kind === 'g') {
    if (value <= 0) return
    commitLive({graphiteRate: value})
  } else {
    if (value < 0) return
    commitLive({hydrogenRate: value})
  }
}

const onSupplyRateUpdate = (kind: 'oil' | 'coal', value: number | null): void => {
  if (value === null || !Number.isFinite(value)) return
  if (kind === 'oil') {
    if (value <= 0) return
    commitLive({oilSupplyRate: value})
  } else {
    if (value < 0) return
    commitLive({coalSupplyRate: value})
  }
}

const dualRatioPresets = computed(() =>
  draftRoute.value === 'crude'
    ? [
      {label: '2:1', num: 1n, den: 2n, hint: '典型重整 + 氢出品（石墨 2 : 氢 1）'},
      {label: '1:1', num: 1n, den: 1n, hint: '等量双出口（石墨 1 : 氢 1）'},
      {label: '4:1', num: 1n, den: 4n, hint: '偏石墨多产（石墨 4 : 氢 1）'},
    ]
    : [
      {label: '2:1', num: 1n, den: 2n, hint: '重整 50% 补油（石墨 2 : 氢 1）'},
      {label: '3:2', num: 2n, den: 3n, hint: '高氢外油配比（石墨 3 : 氢 2）'},
      {label: '4:1', num: 1n, den: 4n, hint: '偏煤矿重整（石墨 4 : 氢 1）'},
    ],
)

const applyDualRatio = (num: bigint, den: bigint): void => {
  const gRat = parseExactOrNumber(draftGExact.value, draftG.value) ?? makeRat(60n, 1n)
  const hRat = divRat(mulRat(gRat, makeRat(num, 1n)), makeRat(den, 1n)) ?? makeRat(30n, 1n)
  commitLive({
    graphiteRate: ratToNumber(gRat),
    graphiteExact: ratToExactInputText(gRat),
    hydrogenRate: ratToNumber(hRat),
    hydrogenExact: ratToExactInputText(hRat),
  })
}

const forwardPresets = [
  {label: '30 + 30', oil: 30, coal: 30},
  {label: '60 + 60', oil: 60, coal: 60},
  {label: '30 + 90', oil: 30, coal: 90},
] as const

const applyFeasibilityFix = (): void => {
  const fix = liveFeasibility.value.suggestedFix
  if (!fix) return
  commitLive({
    graphiteRate: fix.graphiteRate ? ratToNumber(fix.graphiteRate) : undefined,
    graphiteExact: fix.graphiteRate ? ratToExactInputText(fix.graphiteRate) : undefined,
    hydrogenRate: fix.hydrogenRate ? ratToNumber(fix.hydrogenRate) : undefined,
    hydrogenExact: fix.hydrogenRate ? ratToExactInputText(fix.hydrogenRate) : undefined,
    oilSupplyRate: fix.oilRate ? ratToNumber(fix.oilRate) : undefined,
    oilSupplyExact: fix.oilRate ? ratToExactInputText(fix.oilRate) : undefined,
    coalSupplyRate: fix.coalRate ? ratToNumber(fix.coalRate) : undefined,
    coalSupplyExact: fix.coalRate ? ratToExactInputText(fix.coalRate) : undefined,
  })
}

const l1ShortText = computed(() => {
  const list = cycle.value.layers.l1Recycles
  if (!list.length) return '—'
  if (list.length === 1) return list[0].rateText
  return `${list.length}项`
})

const l1Tooltip = computed(() =>
  cycle.value.layers.l1Recycles.length
    ? `L1 排内毛流自回流：${cycle.value.layers.l1Recycles.map(r => `${r.recipeName} ${r.itemName} ${r.rateText}/min (${r.fraction})`).join('；')}`
    : 'L1 排内毛流自回流：无',
)

const l3Tooltip = computed(() =>
  cycle.value.layers.l3Consumers.length
    ? `L3 厂内下游耗氢：${cycle.value.layers.l3Consumers.map(c => `${c.order ? `#${c.order} ` : ''}${c.recipeName} ${c.rateText}/min`).join('；')}`
    : 'L3 厂内下游耗氢：暂无（可在画布点击氢节点「+」选「部分消耗」挂载）',
)

const machinesTooltip = computed(() => {
  const m = cycle.value.machines
  const parts: string[] = []
  if (m.plasma > 0) parts.push(`等离子 ${m.plasma} 台`)
  if (m.reforming > 0) parts.push(`重整 ${m.reforming} 台`)
  if (m.cracking > 0) parts.push(`裂解 ${m.cracking} 台`)
  return parts.join(' · ')
})

const checkSummaryText = computed(() => {
  const checks = props.w.cascadeLogisticsChecks
  if (!checks.items.length) return ''
  if (checks.allPassed) return checks.items.map(c => c.title).join(' · ') + '已核验'
  const failed = checks.items.find(c => !c.passed)
  return failed ? `${failed.title}未通过：${failed.message || failed.status}` : '多级核验未通过'
})

const checkTooltip = computed(() =>
  props.w.cascadeLogisticsChecks.items
    .map(c => `[${c.passed ? '通过' : '未通过'}] ${c.title} (${c.ruleId})${c.message ? `：${c.message}` : ''}`)
    .join('\n'),
)
</script>

<template>
  <!-- ~ 画布外置多级出口与油氢控制舱 -->
  <!-- * 说明：与「计算与布局」解耦，定位在画布左下角；收起时仅在启用状态呈现 28px 单行摘要胶囊，展开时以紧凑平铺控件实时调整路线、模式、比例与多级优先出口 -->
  <!-- * 交互：非模态不拦截画布拖拽缩放；点击胶囊或顶部工具栏「油氢多级」按钮随时收放 -->
  <!-- * 依赖：useQuantWorkspace（oilCycle / deliverItemIds / activeDeliverableItems / cascadeLogisticsChecks） -->
  <!-- * 边界：导入只读回放时不渲染；无可用油氢闭环且无多级出口可选项时不占位 -->
  <div v-if="!w.replay && (open || hasAnyCascadeState)" class="cascade-dock" @mousedown.stop @click.stop>
    <!-- 收起态：仅已激活油氢闭环或存在多级出口时显示的 28px 迷你状态胶囊 -->
    <button
      v-if="!open"
      type="button"
      class="dock-pill"
      :class="{'is-warn': cycle.active && liveFeasibility.status !== 'ok'}"
      aria-label="展开油氢与多级出口面板"
      @click="open = true"
    >
      <Layers :size="13" class="pill-ico" />
      <template v-if="cycle.active">
        <span class="pill-tag">{{ cycle.route === 'crude' ? '原油' : '外油' }}</span>
        <span class="pill-sep" aria-hidden="true" />
        <span class="pill-stat type-display" title="L2 核心闭环 / L3 厂内消耗 / L4 末级出口">
          <em>L2</em> {{ cycle.layers.l2ReformingHText }}
          <i>·</i>
          <em>L3</em> {{ cycle.layers.l3TotalHText }}
          <i>·</i>
          <em>L4</em> 氢{{ cycle.layers.l4ExportHText }}/石{{ cycle.layers.l4ExportGText }}
        </span>
      </template>
      <template v-else>
        <span class="pill-tag">多级出口</span>
        <span class="pill-icons">
          <ItemIcon v-for="id in w.deliverItemIds.slice(0, 3)" :key="id" :name="w.itemName(id)" :size="14" />
        </span>
        <span class="pill-stat type-display">{{ w.deliverItemIds.length }} 项</span>
      </template>
      <ChevronUp :size="13" class="pill-chev" />
    </button>

    <!-- 展开态：极简非模态控制面板 -->
    <section v-else class="dock-panel ds-bracket" aria-label="油氢与多级出口控制舱">
      <header class="dock-head">
        <Layers :size="13" class="head-ico" />
        <span class="head-title">{{ w.supportsOilCycle ? '油氢与多级出口' : '多级优先出口' }}</span>
        <span
          v-if="w.supportsOilCycle && liveFeasibility.summary"
          class="status-dot"
          :class="`is-${liveFeasibility.status}`"
          :title="`${liveFeasibility.summary}${liveFeasibility.detail ? `：${liveFeasibility.detail}` : ''}`"
        >{{ liveFeasibility.status === 'ok' ? '可行' : liveFeasibility.status === 'degenerate' ? '边界' : '超域' }}</span>
        <button type="button" class="icon-btn" aria-label="收起控制舱" @click="open = false"><X :size="13" /></button>
      </header>

      <!-- 油氢双出口闭环控制（原版数据集可用） -->
      <template v-if="w.supportsOilCycle">
        <!-- 路线切换 -->
        <div class="route-seg" :class="{'is-b': draftRoute === 'refined-oil'}" role="radiogroup" aria-label="油源路线">
          <i class="route-thumb" aria-hidden="true" />
          <button
            type="button"
            role="radio"
            class="route-opt"
            :class="{'is-on': draftRoute === 'crude'}"
            :aria-checked="draftRoute === 'crude'"
            title="原油路线：原油 → 等离子精炼 + 重整精炼 + X 射线裂解（氢 ≤ 1.5×石墨）"
            @click="pickRoute('crude')"
          ><ItemIcon name="原油" :size="13" /><span>原油路线</span></button>
          <button
            type="button"
            role="radio"
            class="route-opt"
            :class="{'is-on': draftRoute === 'refined-oil'}"
            :aria-checked="draftRoute === 'refined-oil'"
            title="外供精炼油路线：外油 + 煤矿 → 重整精炼 + X 射线裂解（石墨 ≥ 氢）"
            @click="pickRoute('refined-oil')"
          ><ItemIcon name="精炼油" :size="13" /><span>外供精炼油</span></button>
        </div>

        <!-- 控制方式 -->
        <div class="ctl-switch" role="radiogroup" aria-label="控制方式">
          <button type="button" role="radio" class="ctl-pill" :class="{'is-on': draftMode === 'dual-target'}" :aria-checked="draftMode === 'dual-target'" @click="pickMode('dual-target')">双目标控产</button>
          <button type="button" role="radio" class="ctl-pill" :class="{'is-on': draftMode === 'forward-supply'}" :aria-checked="draftMode === 'forward-supply'" @click="pickMode('forward-supply')">原料正推余氢</button>
        </div>

        <!-- 速率与快捷比例 -->
        <template v-if="draftMode === 'dual-target'">
          <div class="rate-grid">
            <label class="rate-field">
              <span class="rate-label"><ItemIcon name="高能石墨" :size="13" />高能石墨</span>
              <n-input-number size="tiny" :value="draftG" :min="0.000001" :max="1000000000" :show-button="false" aria-label="高能石墨目标产量" @update:value="v => onDualRateUpdate('g', v)"><template #suffix>/min</template></n-input-number>
            </label>
            <label class="rate-field">
              <span class="rate-label"><ItemIcon name="氢" :size="13" />氢出口</span>
              <n-input-number size="tiny" :value="draftH" :min="0" :max="1000000000" :show-button="false" aria-label="氢气目标出口" @update:value="v => onDualRateUpdate('h', v)"><template #suffix>/min</template></n-input-number>
            </label>
          </div>
          <div class="preset-row">
            <span class="preset-label">石:氢</span>
            <button v-for="preset in dualRatioPresets" :key="preset.label" type="button" class="preset-chip type-display" :title="preset.hint" @click="applyDualRatio(preset.num, preset.den)">{{ preset.label }}</button>
          </div>
        </template>
        <template v-else>
          <div class="rate-grid">
            <label class="rate-field">
              <span class="rate-label"><ItemIcon :name="oilItemName" :size="13" />{{ oilItemName }}</span>
              <n-input-number size="tiny" :value="draftOil" :min="0.000001" :max="1000000000" :show-button="false" :aria-label="`${oilItemName}定量供给`" @update:value="v => onSupplyRateUpdate('oil', v)"><template #suffix>/min</template></n-input-number>
            </label>
            <label class="rate-field">
              <span class="rate-label"><ItemIcon name="煤矿" :size="13" />煤矿</span>
              <n-input-number size="tiny" :value="draftCoal" :min="0" :max="1000000000" :show-button="false" aria-label="煤矿定量供给" @update:value="v => onSupplyRateUpdate('coal', v)"><template #suffix>/min</template></n-input-number>
            </label>
          </div>
          <div class="preset-row">
            <span class="preset-label">油+煤</span>
            <button v-for="preset in forwardPresets" :key="preset.label" type="button" class="preset-chip type-display" @click="commitLive({oilSupplyRate: preset.oil, coalSupplyRate: preset.coal})">{{ preset.label }}</button>
          </div>
        </template>

        <!-- 异常提示：仅边界或超可行域时出现，可行态不占高度 -->
        <div v-if="liveFeasibility.status !== 'ok'" class="alert-strip" :class="`is-${liveFeasibility.status}`" :title="liveFeasibility.detail">
          <AlertTriangle :size="12" class="alert-ico" />
          <span class="alert-text">{{ liveFeasibility.summary }}</span>
          <button v-if="liveFeasibility.suggestedFix" type="button" class="alert-fix" @click="applyFeasibilityFix"><Wrench :size="10" />修正</button>
        </div>

        <!-- 未激活：启用按钮 -->
        <div v-if="!cycle.active" class="apply-row">
          <n-button size="tiny" type="primary" class="apply-main" @click="commitLive({replaceUnrelated: true})">
            <template #icon><Sparkles :size="12" /></template>启用油氢双出口
          </n-button>
          <n-button size="tiny" secondary title="保留当前画布已有目标，叠加此闭环" @click="commitLive({replaceUnrelated: false})">叠加</n-button>
        </div>

        <!-- 已激活：一行四列紧凑去向条（悬停展示完整分数与台数） -->
        <div v-else-if="w.plan" class="layer-strip" :title="machinesTooltip || '四层自消耗实时分配'">
          <div class="layer-cell" :title="l1Tooltip"><span class="l-tag is-muted">L1</span><strong class="type-display">{{ l1ShortText }}</strong></div>
          <div class="layer-cell" :title="`L2 重整闭环耗氢：${cycle.layers.l2ReformingHText}/min`"><span class="l-tag is-brand">L2</span><strong class="type-display">{{ cycle.layers.l2ReformingHText }}</strong></div>
          <div class="layer-cell" :title="l3Tooltip"><span class="l-tag is-warn">L3</span><strong class="type-display">{{ cycle.layers.l3TotalHText }}</strong></div>
          <div class="layer-cell is-wide" :title="`L4 末级溢流出口：氢 ${cycle.layers.l4ExportHText}/min · 高能石墨 ${cycle.layers.l4ExportGText}/min`"><span class="l-tag is-success">L4</span><strong class="type-display">氢{{ cycle.layers.l4ExportHText }}·石{{ cycle.layers.l4ExportGText }}</strong></div>
        </div>

        <!-- L3 厂内耗氢产线紧凑行（仅挂载了 L3 下游时出现） -->
        <div v-if="cycle.active && cycle.layers.l3Consumers.length" class="l3-chips">
          <span v-for="c in cycle.layers.l3Consumers" :key="c.nodeId" class="l3-chip" :title="`${c.recipeName} 耗氢 ${c.rateText}/min`">
            <em v-if="c.order > 0" class="type-display">#{{ c.order }}</em>
            <ItemIcon :name="c.mainItemName" :size="12" />
            <span>{{ c.recipeName }}</span>
            <b class="type-display">{{ c.rateText }}</b>
          </span>
        </div>
      </template>

      <!-- 多级优先出口声明（支持任意活跃本地产出物品） -->
      <div v-if="w.deliverItemIds.length || addableDeliverItems.length" class="deliver-bar">
        <span class="deliver-label">多级出口</span>
        <div class="deliver-chips">
          <span v-for="itemId in w.deliverItemIds" :key="itemId" class="deliver-chip">
            <ItemIcon :name="w.itemName(itemId)" :size="13" />
            <span>{{ w.itemName(itemId) }}</span>
            <button type="button" class="chip-x" :aria-label="`取消 ${w.itemName(itemId)} 多级出口`" @click="w.toggleDeliverItem(itemId, false)"><X :size="10" /></button>
          </span>
          <button
            v-if="addableDeliverItems.length"
            type="button"
            class="deliver-add"
            :class="{'is-on': pickerOpen}"
            title="声明更多活跃本地产物为多级优先出口"
            @click="pickerOpen = !pickerOpen"
          ><Plus :size="11" /></button>
        </div>
      </div>

      <!-- 轻量内联候选网格（点击 + 展开） -->
      <div v-if="pickerOpen && addableDeliverItems.length" class="deliver-picker">
        <button
          v-for="item in addableDeliverItems"
          :key="item.itemId"
          type="button"
          class="picker-item"
          @click="w.toggleDeliverItem(item.itemId, true); if (addableDeliverItems.length <= 1) pickerOpen = false"
        ><ItemIcon :name="item.name" :size="13" /><span>{{ item.name }}</span></button>
      </div>

      <!-- 物理优先核验单行指示（仅存在核验结果时出现） -->
      <div
        v-if="!w.previewStale && w.cascadeLogisticsChecks.items.length"
        class="check-line"
        :class="w.cascadeLogisticsChecks.allPassed ? 'is-ok' : 'is-fail'"
        :title="checkTooltip"
      >
        <CheckCircle2 v-if="w.cascadeLogisticsChecks.allPassed" :size="11" />
        <AlertTriangle v-else :size="11" />
        <span>{{ checkSummaryText }}</span>
      </div>
    </section>
  </div>
</template>

<style scoped lang="scss">
.cascade-dock {
  position: absolute;
  bottom: 10px;
  left: 10px;
  z-index: 12;
  display: flex;
  max-width: calc(100% - 20px);
  max-height: calc(100% - var(--flow-top-inset, 56px) - 8px);
  flex-direction: column;
  pointer-events: auto;
}

// 收起态单行状态胶囊
.dock-pill {
  display: inline-flex;
  height: 28px;
  max-width: 100%;
  align-items: center;
  gap: 6px;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  padding: 0 8px;
  background: color-mix(in srgb, var(--ds-bg-panel-elevated) 92%, transparent);
  color: var(--ds-text-primary);
  font-size: 11px;
  cursor: pointer;
  transition: border-color 150ms, background-color 150ms;
}
.dock-pill:hover { border-color: var(--ds-brand); background: var(--ds-bg-panel-elevated); }
.dock-pill.is-warn { border-color: var(--ds-warning-border); }
.pill-ico { flex: 0 0 auto; color: var(--ds-brand); }
.dock-pill.is-warn .pill-ico { color: var(--ds-warning); }
.pill-tag { flex: 0 0 auto; font-weight: 600; white-space: nowrap; }
.pill-sep { width: 1px; height: 12px; background: var(--ds-border-default); }
.pill-icons { display: inline-flex; align-items: center; gap: 2px; }
.pill-stat { overflow: hidden; color: var(--ds-text-secondary); text-overflow: ellipsis; white-space: nowrap; font-variant-numeric: tabular-nums; }
.pill-stat em { margin-right: 2px; color: var(--ds-text-muted); font-style: normal; font-size: 10px; }
.pill-stat i { margin: 0 3px; color: var(--ds-border-strong); font-style: normal; }
.pill-chev { flex: 0 0 auto; color: var(--ds-text-muted); }

// 展开态紧凑控制面板
.dock-panel {
  --bracket-color: var(--ds-brand);
  --bracket-size: 9px;
  --bracket-inset: -1px;
  display: flex;
  width: min(286px, calc(100cqi - 20px));
  max-width: 100%;
  min-height: 0;
  max-height: 100%;
  flex-direction: column;
  gap: 6px;
  overflow-y: auto;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  padding: 8px 9px;
  background: color-mix(in srgb, var(--ds-bg-panel-elevated) 96%, transparent);
  color: var(--ds-text-primary);
}
.dock-panel > * { position: relative; z-index: 1; }

.dock-head { display: flex; align-items: center; gap: 5px; font-size: 12px; font-weight: 600; }
.head-ico { flex: 0 0 auto; color: var(--ds-brand); }
.head-title { min-width: 0; flex: 1; }
.status-dot {
  padding: 0 5px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 2px;
  font-size: 10px;
  font-weight: 500;
  line-height: 16px;
  cursor: help;
}
.status-dot.is-ok { border-color: var(--ds-success-border); background: var(--ds-success-bg); color: var(--ds-success); }
.status-dot.is-degenerate { border-color: var(--ds-warning-border); background: var(--ds-warning-bg); color: var(--ds-warning); }
.status-dot.is-infeasible { border-color: var(--ds-error-border); background: var(--ds-error-bg); color: var(--ds-error); }
.icon-btn {
  display: inline-flex;
  width: 20px;
  height: 20px;
  align-items: center;
  justify-content: center;
  border: 0;
  border-radius: 2px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
}
.icon-btn:hover { background: var(--ds-hover-bg); color: var(--ds-text-primary); }

// 路线切换滑块
.route-seg {
  position: relative;
  display: grid;
  height: 26px;
  grid-template-columns: 1fr 1fr;
  border-radius: 2px;
  background: var(--ds-hover-bg);
}
.route-thumb {
  position: absolute;
  top: 2px;
  bottom: 2px;
  left: 2px;
  width: calc(50% - 2px);
  border: 1px solid color-mix(in srgb, var(--ds-brand) 55%, var(--ds-border-default));
  border-radius: 2px;
  background: var(--ds-active-bg);
  transition: transform 200ms cubic-bezier(.22, 1, .36, 1);
}
.route-seg.is-b .route-thumb { transform: translateX(100%); }
.route-opt {
  position: relative;
  z-index: 1;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  border: 0;
  padding: 0 4px;
  background: transparent;
  color: var(--ds-text-muted);
  font-size: 11px;
  white-space: nowrap;
  cursor: pointer;
}
.route-opt:hover { color: var(--ds-text-secondary); }
.route-opt.is-on { color: var(--ds-text-primary); font-weight: 600; }

.ctl-switch { display: grid; grid-template-columns: 1fr 1fr; gap: 4px; }
.ctl-pill {
  height: 22px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 2px;
  background: transparent;
  color: var(--ds-text-muted);
  font-size: 10.5px;
  cursor: pointer;
}
.ctl-pill:hover { color: var(--ds-text-primary); }
.ctl-pill.is-on { border-color: var(--ds-border-strong); background: var(--ds-hover-bg); color: var(--ds-text-primary); font-weight: 600; }

.rate-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 6px; }
.rate-field { display: flex; min-width: 0; flex-direction: column; gap: 2px; }
.rate-label { display: inline-flex; align-items: center; gap: 4px; color: var(--ds-text-secondary); font-size: 10.5px; white-space: nowrap; }
.rate-field :deep(.n-input) {
  --n-font-size: 11.5px !important;
  --n-padding-left: 4px !important;
  --n-padding-right: 4px !important;
  font-family: var(--ds-font-display);
  font-variant-numeric: tabular-nums;
}

.preset-row { display: flex; align-items: center; gap: 4px; }
.preset-label { color: var(--ds-text-muted); font-size: 10px; white-space: nowrap; }
.preset-chip {
  flex: 1;
  height: 20px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 2px;
  padding: 0 4px;
  background: var(--ds-hover-bg);
  color: var(--ds-text-secondary);
  font-size: 10.5px;
  cursor: pointer;
}
.preset-chip:hover { border-color: var(--ds-brand); color: var(--ds-brand); }

// 仅在异常时出现的单行提醒条
.alert-strip {
  display: flex;
  align-items: center;
  gap: 5px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 2px;
  padding: 4px 6px;
  font-size: 10.5px;
}
.alert-strip.is-degenerate { border-color: var(--ds-warning-border); background: var(--ds-warning-bg); color: var(--ds-warning); }
.alert-strip.is-infeasible { border-color: var(--ds-error-border); background: var(--ds-error-bg); color: var(--ds-error); }
.alert-ico { flex: 0 0 auto; }
.alert-text { min-width: 0; flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.alert-fix {
  display: inline-flex;
  flex: 0 0 auto;
  height: 18px;
  align-items: center;
  gap: 3px;
  border: 1px solid currentColor;
  border-radius: 2px;
  padding: 0 5px;
  background: var(--ds-bg-panel-elevated);
  color: inherit;
  font-size: 10px;
  cursor: pointer;
}

.apply-row { display: flex; gap: 5px; }
.apply-main { flex: 1; }

// 四层紧凑 KPI 条
.layer-strip {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr)) minmax(0, 1.55fr);
  gap: 3px;
  border-top: 1px solid var(--ds-border-subtle);
  padding-top: 6px;
}
.layer-cell {
  display: flex;
  min-width: 0;
  flex-direction: column;
  align-items: center;
  gap: 2px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 2px;
  padding: 3px 3px;
  background: var(--ds-bg-panel);
  cursor: help;
}
.layer-cell strong {
  max-width: 100%;
  overflow: hidden;
  color: var(--ds-text-primary);
  font-size: 10.5px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}
.l-tag { font-size: 9px; font-weight: 700; line-height: 1; }
.l-tag.is-muted { color: var(--ds-text-muted); }
.l-tag.is-brand { color: var(--ds-brand); }
.l-tag.is-warn { color: var(--ds-warning); }
.l-tag.is-success { color: var(--ds-success); }

.l3-chips { display: flex; flex-wrap: wrap; gap: 3px; }
.l3-chip {
  display: inline-flex;
  height: 19px;
  max-width: 100%;
  align-items: center;
  gap: 3px;
  border: 1px solid var(--ds-warning-border);
  border-radius: 2px;
  padding: 0 5px;
  background: var(--ds-warning-bg);
  color: var(--ds-text-secondary);
  font-size: 10px;
}
.l3-chip em { color: var(--ds-warning); font-style: normal; font-weight: 600; }
.l3-chip span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.l3-chip b { color: var(--ds-text-primary); font-weight: 600; }

// 多级优先出口行
.deliver-bar {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  border-top: 1px solid var(--ds-border-subtle);
  padding-top: 6px;
}
.deliver-label { flex: 0 0 auto; color: var(--ds-text-muted); font-size: 10.5px; line-height: 20px; white-space: nowrap; }
.deliver-chips { display: flex; min-width: 0; flex: 1; flex-wrap: wrap; align-items: center; gap: 3px; }
.deliver-chip {
  display: inline-flex;
  height: 20px;
  align-items: center;
  gap: 3px;
  border: 1px solid var(--ds-success-border);
  border-radius: 2px;
  padding: 0 2px 0 4px;
  background: var(--ds-success-bg);
  color: var(--ds-text-primary);
  font-size: 10.5px;
}
.chip-x {
  display: inline-flex;
  width: 14px;
  height: 14px;
  align-items: center;
  justify-content: center;
  border: 0;
  border-radius: 2px;
  padding: 0;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
}
.chip-x:hover { background: var(--ds-hover-bg); color: var(--ds-text-primary); }
.deliver-add {
  display: inline-flex;
  width: 20px;
  height: 20px;
  align-items: center;
  justify-content: center;
  border: 1px dashed var(--ds-border-default);
  border-radius: 2px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
}
.deliver-add:hover, .deliver-add.is-on { border-color: var(--ds-brand); color: var(--ds-brand); }

.deliver-picker {
  display: flex;
  max-height: 92px;
  flex-wrap: wrap;
  gap: 3px;
  overflow-y: auto;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 2px;
  padding: 4px;
  background: var(--ds-bg-panel);
}
.picker-item {
  display: inline-flex;
  height: 20px;
  align-items: center;
  gap: 3px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 2px;
  padding: 0 5px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-secondary);
  font-size: 10.5px;
  cursor: pointer;
}
.picker-item:hover { border-color: var(--ds-brand); color: var(--ds-text-primary); }

.check-line {
  display: flex;
  align-items: center;
  gap: 4px;
  border-top: 1px solid var(--ds-border-subtle);
  padding-top: 5px;
  font-size: 10px;
  cursor: help;
}
.check-line svg { flex: 0 0 auto; }
.check-line span { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.check-line.is-ok { color: var(--ds-success); }
.check-line.is-fail { color: var(--ds-error); }

@media (prefers-reduced-motion: reduce) {
  .route-thumb { transition: none; }
}
</style>
