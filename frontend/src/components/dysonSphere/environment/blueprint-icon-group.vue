<script setup lang="ts">
import {Orbit, PencilRuler} from '@lucide/vue'
import {computed, ref, watch} from 'vue'
import {
  resolveBlueprintIconSlots,
  type ResolvedBlueprintIcon,
} from '../../../pages/services/dysonSphere/blueprint-icons'

interface BlueprintIconGroupProps {
  /** 蓝图信封解析出的最多 5 个图标 ID（0 表示空槽） */
  readonly icons?: readonly number[]
  /** 蓝图原生图标布局编号（如 10/20/30/32/40/50/51） */
  readonly layout?: number
  /** 蓝图类别：factory 地面工厂蓝图，sphere 戴森球 DYBP 蓝图 */
  readonly blueprintKind?: string
}

interface PlacedIcon {
  readonly key: string
  readonly url: string
  readonly lightContrast: boolean
  readonly style: Record<string, string>
}

interface SlotGeometry {
  readonly left: number
  readonly top: number
  readonly size: number
  readonly zIndex?: number
}

const props = withDefaults(defineProps<BlueprintIconGroupProps>(), {
  icons: () => [],
  layout: 0,
  blueprintKind: '',
})

// =============== 布局几何定义 ===============
// 说明：基于游戏 EIconLayout 规则定义各槽位在 44x44 徽章内的中心坐标（百分比）与尺寸（百分比）。
const LAYOUT_SLOTS: Readonly<Record<number, readonly SlotGeometry[]>> = {
  10: [{left: 50, top: 50, size: 80}],
  11: [{left: 50, top: 50, size: 64}],
  20: [
    {left: 28, top: 50, size: 46},
    {left: 72, top: 50, size: 46},
  ],
  21: [
    {left: 31, top: 31, size: 46},
    {left: 69, top: 69, size: 46},
  ],
  22: [
    {left: 50, top: 28, size: 46},
    {left: 50, top: 72, size: 46},
  ],
  23: [
    {left: 42, top: 43, size: 62},
    {left: 76, top: 76, size: 38, zIndex: 2},
  ],
  24: [
    {left: 58, top: 43, size: 62},
    {left: 24, top: 76, size: 38, zIndex: 2},
  ],
  30: [
    {left: 50, top: 27, size: 44},
    {left: 27, top: 73, size: 44},
    {left: 73, top: 73, size: 44},
  ],
  31: [
    {left: 27, top: 27, size: 44},
    {left: 73, top: 27, size: 44},
    {left: 50, top: 73, size: 44},
  ],
  32: [
    {left: 50, top: 35, size: 56, zIndex: 2},
    {left: 26, top: 76, size: 38},
    {left: 74, top: 76, size: 38},
  ],
  33: [
    {left: 35, top: 50, size: 56, zIndex: 2},
    {left: 76, top: 28, size: 38},
    {left: 76, top: 72, size: 38},
  ],
  40: [
    {left: 27, top: 27, size: 43},
    {left: 73, top: 27, size: 43},
    {left: 27, top: 73, size: 43},
    {left: 73, top: 73, size: 43},
  ],
  50: [
    {left: 22, top: 22, size: 34},
    {left: 78, top: 22, size: 34},
    {left: 22, top: 78, size: 34},
    {left: 78, top: 78, size: 34},
    {left: 50, top: 50, size: 54, zIndex: 2},
  ],
  51: [
    {left: 27, top: 26, size: 40},
    {left: 73, top: 26, size: 40},
    {left: 20, top: 73, size: 36},
    {left: 50, top: 73, size: 36},
    {left: 80, top: 73, size: 36},
  ],
}

// =============== 图标解析与错误回退 ===============
const failedKeys = ref<Set<string>>(new Set())

watch(
  () => props.icons,
  () => {
    if (failedKeys.value.size > 0) {
      failedKeys.value = new Set()
    }
  },
)

function handleImageError(key: string): void {
  if (failedKeys.value.has(key)) {
    return
  }
  const next = new Set(failedKeys.value)
  next.add(key)
  failedKeys.value = next
}

function toStyle(geo: SlotGeometry): Record<string, string> {
  return {
    left: `${geo.left}%`,
    top: `${geo.top}%`,
    width: `${geo.size}%`,
    height: `${geo.size}%`,
    zIndex: String(geo.zIndex ?? 1),
  }
}

function resolveDefaultLayoutForCount(count: number): readonly SlotGeometry[] {
  if (count <= 1) return LAYOUT_SLOTS[10]
  if (count === 2) return LAYOUT_SLOTS[20]
  if (count === 3) return LAYOUT_SLOTS[32]
  if (count === 4) return LAYOUT_SLOTS[40]
  return LAYOUT_SLOTS[51]
}

const resolvedIcons = computed<ResolvedBlueprintIcon[]>(() =>
  resolveBlueprintIconSlots(props.icons).filter((item) => !failedKeys.value.has(`${item.slotIndex}:${item.id}`)),
)

const placedIcons = computed<PlacedIcon[]>(() => {
  const items = resolvedIcons.value
  if (items.length === 0) {
    return []
  }

  // 单图标统一居中显示（保留 11 小图标比例），避免稀疏槽位产生偏角留白。
  if (items.length === 1) {
    const geo = props.layout === 11 ? LAYOUT_SLOTS[11][0] : LAYOUT_SLOTS[10][0]
    const only = items[0]
    return [
      {
        key: `${only.slotIndex}:${only.id}`,
        url: only.url,
        lightContrast: only.lightContrast,
        style: toStyle(geo),
      },
    ]
  }

  // 布局 50 为“四角辅标 + 居中主标”，必须保留原始槽位编号以还原游戏内数字角标组合。
  if (props.layout === 50) {
    const slots = LAYOUT_SLOTS[50]
    return items.map((item) => ({
      key: `${item.slotIndex}:${item.id}`,
      url: item.url,
      lightContrast: item.lightContrast,
      style: toStyle(slots[Math.min(item.slotIndex, slots.length - 1)]),
    }))
  }

  const declared = LAYOUT_SLOTS[props.layout]
  // 若声明布局的槽位数量与实际有效图标数一致（或 32/33 含主位与 2 个图标），优先按声明布局；否则按有效图标数自适应排版。
  const useDeclared =
    Boolean(declared) &&
    (declared.length === items.length || ((props.layout === 32 || props.layout === 33) && items.length === 2))
  const slots = useDeclared ? declared : resolveDefaultLayoutForCount(items.length)

  return items.slice(0, slots.length).map((item, idx) => ({
    key: `${item.slotIndex}:${item.id}`,
    url: item.url,
    lightContrast: item.lightContrast,
    style: toStyle(slots[idx]),
  }))
})
</script>

<template>
  <!-- ~ 蓝图原生图标组 -->
  <!-- * 说明：将蓝图头部解析出的真实游戏图标按原生 EIconLayout 排版直接渲染在卡片左上角 -->
  <!-- * 交互：纯展示，不拦截点击、右键与卡片拖拽事件 -->
  <!-- * 依赖：依赖 blueprint-icons.ts 与 public/blueprint/img/ 本地静态资源 -->
  <!-- * 边界：戴森球 DYBP 蓝图回退星轨图标，无有效图标或加载失败时回退通用蓝图图标 -->
  <span v-if="placedIcons.length > 0" class="blueprint-icon-group" aria-hidden="true">
    <img
      v-for="item in placedIcons"
      :key="item.key"
      class="blueprint-icon-slot"
      :class="{'is-light-contrast': item.lightContrast}"
      :src="item.url"
      :style="item.style"
      alt=""
      decoding="async"
      loading="lazy"
      draggable="false"
      @error="handleImageError(item.key)"
    />
  </span>
  <Orbit v-else-if="blueprintKind === 'sphere'" :size="24" :stroke-width="1.7" />
  <PencilRuler v-else :size="24" :stroke-width="1.7" />
</template>

<style scoped lang="scss">
.blueprint-icon-group {
  position: relative;
  display: inline-block;
  width: 44px;
  height: 44px;
  flex-shrink: 0;
  pointer-events: none;
  user-select: none;
}

.blueprint-icon-slot {
  position: absolute;
  object-fit: contain;
  transform: translate(-50%, -50%);
  image-rendering: auto;
  pointer-events: none;
  user-select: none;

  // 日间浅色卡片上，纯白科技/信号图标压暗为深石墨色，保证清晰可读且无多余色相。
  &.is-light-contrast {
    filter: brightness(0.18);
  }
}

html[data-theme='dark'] .blueprint-icon-slot.is-light-contrast {
  filter: none;
}
</style>
