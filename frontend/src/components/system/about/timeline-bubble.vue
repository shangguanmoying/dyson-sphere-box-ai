<script setup lang="ts">
import {computed, nextTick, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import type {AboutDeveloperProfile, AboutTimelineNode} from '../../../types/about'
import MemberAvatar from './member-avatar.vue'

// =============== 演进节点量化切角悬浮气泡 ===============
// 说明：复用量化蓝图 .fnode 10px 切角分舱设计，承载悬停或固定节点的时间、轨道归属、详情摘要、
//       贡献者头像、涉及模块及航程进度条，并自带与贝塞尔脉冲引线对接的方形端口。
// 使用：由 orbital-timeline.vue 控制显隐、屏幕定位与端口水平偏移，并反向汇报真实渲染高度。
// 边界：不在 <style scoped> 内使用 :global()；隐藏时保留上一次节点内容直至淡出结束，避免内容瞬间消失。

interface TimelineBubbleProps {
  readonly node: AboutTimelineNode | null
  readonly x: number
  readonly y: number
  readonly portLocalX: number
  readonly placeTop: boolean
  readonly dayOffset: number
  readonly totalDays: number
  readonly laneLabel: string
  readonly accentColor: string
  readonly authors: readonly AboutDeveloperProfile[]
  readonly pinned: boolean
  readonly currentVersionTag?: string
  readonly instantMove: boolean
  readonly animationsEnabled: boolean
}

const props = defineProps<TimelineBubbleProps>()

const emit = defineEmits<{
  (e: 'height-change', height: number): void
}>()

const wrapRef = ref<HTMLDivElement | null>(null)
const displayNode = ref<AboutTimelineNode | null>(props.node)
const displayDayOffset = ref(props.dayOffset)
const displayLaneLabel = ref(props.laneLabel)
const displayAccent = ref(props.accentColor)
const displayAuthors = ref<readonly AboutDeveloperProfile[]>(props.authors)
const displayPinned = ref(props.pinned)
const displayCurrentTag = ref(props.currentVersionTag ?? '')
// 鼠标移出节点时冻结坐标与端口方向，让气泡在原位平滑淡出，绝不归位飞向左上角 (0, 0)
const displayX = ref(props.x)
const displayY = ref(props.y)
const displayPortLocalX = ref(props.portLocalX)
const displayPlaceTop = ref(props.placeTop)

watch(
  () => [
    props.node,
    props.x,
    props.y,
    props.portLocalX,
    props.placeTop,
    props.dayOffset,
    props.laneLabel,
    props.accentColor,
    props.authors,
    props.pinned,
    props.currentVersionTag,
  ] as const,
  ([node, x, y, portLocalX, placeTop, dayOffset, laneLabel, accentColor, authors, pinned, currentTag]) => {
    if (!node) return
    displayNode.value = node
    displayX.value = x
    displayY.value = y
    displayPortLocalX.value = portLocalX
    displayPlaceTop.value = placeTop
    displayDayOffset.value = dayOffset
    displayLaneLabel.value = laneLabel
    displayAccent.value = accentColor
    displayAuthors.value = authors
    displayPinned.value = pinned
    displayCurrentTag.value = currentTag ?? ''
  },
  { immediate: true },
)

const isVisible = computed(() => Boolean(props.node))

const meterRatio = computed(() => {
  if (props.totalDays <= 0) return 0.06
  return Math.max(0.05, Math.min(1, displayDayOffset.value / props.totalDays))
})

const inlineBadgeText = computed(() => {
  const parts: string[] = []
  const badge = displayNode.value?.badge ?? ''
  if (badge && !['INIT', 'FEAT', 'FIX', 'PERF', 'REF', 'MAIN'].includes(badge)) {
    parts.push(badge)
  }
  const sha = displayNode.value?.commitSha
  if (sha) {
    parts.push(`#${sha}`)
  }
  return parts.length > 0 ? ` · ${parts.join(' · ')}` : ''
})

const authorNamesText = computed(() => displayAuthors.value.map(a => a.name).join(' · '))
const modulesText = computed(() => displayNode.value?.mods.join(' / ') ?? '')

const positionStyle = computed(() => ({
  transform: `translate3d(${Math.round(displayX.value)}px, ${Math.round(displayY.value)}px, 0)`,
}))

const surfaceStyle = computed(() => ({
  transformOrigin: `${Math.round(displayPortLocalX.value)}px ${displayPlaceTop.value ? '100%' : '0%'}`,
  '--card-accent': displayAccent.value,
  '--card-border': displayAccent.value,
}))

let resizeObserver: ResizeObserver | null = null

const reportHeight = (): void => {
  const h = wrapRef.value?.offsetHeight ?? 0
  if (h > 0) emit('height-change', h)
}

watch(displayNode, () => {
  void nextTick(reportHeight)
})

onMounted(() => {
  reportHeight()
  if (wrapRef.value && typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(reportHeight)
    resizeObserver.observe(wrapRef.value)
  }
})

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  resizeObserver = null
})
</script>

<template>
  <!-- ~ 节点演进详情切角浮卡 -->
  <!-- * 说明：外层负责屏幕坐标平滑滑移，内层负责围绕对接端口缩放淡入淡出，二者解耦保证首次弹出与节点间切换都柔顺 -->
  <!-- * 交互：悬停节点自动出现；点击节点固定后允许复制卡内文字 -->
  <!-- * 依赖：依赖 MemberAvatar 与 orbital-timeline.vue 传入的定位参数 -->
  <!-- * 边界：当 instantMove 为 true（拖拽缩放中或首次定位）时跳过位移过渡，避免滞后或从角落飞入 -->
  <div
    ref="wrapRef"
    class="bubble-positioner"
    :class="{
      'is-visible': isVisible,
      'is-pinned': displayPinned && isVisible,
      'is-top': displayPlaceTop,
      'is-bottom': !displayPlaceTop,
      'is-instant': instantMove || !animationsEnabled,
      'is-motion-off': !animationsEnabled,
    }"
    :style="positionStyle"
    role="status"
    aria-live="polite"
  >
    <div v-if="displayNode" class="bubble-surface" :style="surfaceStyle">
      <div class="fnode-card">
        <span
          class="fn-port-pin"
          :style="{ left: `${Math.round(displayPortLocalX)}px` }"
          aria-hidden="true"
        />

        <header class="fn-head">
          <span class="fn-icon" aria-hidden="true">
            <svg
              v-if="displayNode.kind === 'origin'"
              width="14"
              height="14"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.9"
            >
              <polygon points="12 2 15 9 22 12 15 15 12 22 9 15 2 12 9 9 12 2" />
            </svg>
            <svg
              v-else-if="displayNode.kind === 'feature'"
              width="14"
              height="14"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.9"
            >
              <rect x="3" y="3" width="7" height="7" />
              <rect x="14" y="3" width="7" height="7" />
              <rect x="14" y="14" width="7" height="7" />
              <rect x="3" y="14" width="7" height="7" />
            </svg>
            <svg
              v-else
              width="14"
              height="14"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.9"
            >
              <path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8" />
              <path d="M21 3v5h-5" />
            </svg>
          </span>

          <div class="fn-titles">
            <span class="fn-kind">
              <b>{{ displayLaneLabel }}</b>
              <span v-if="inlineBadgeText" class="type-mono">{{ inlineBadgeText }}</span>
            </span>
            <strong class="fn-name">{{ displayNode.title }}</strong>
          </div>

          <div class="fn-metric">
            <span class="fn-day type-mono">D+{{ displayDayOffset }}</span>
            <span class="fn-date type-mono">{{ displayNode.date }}</span>
          </div>
        </header>

        <div class="fn-meter" aria-hidden="true">
          <div class="fn-meter-fill" :style="{ transform: `scaleX(${meterRatio.toFixed(3)})` }" />
        </div>

        <div class="fn-body">
          <div v-if="displayCurrentTag" class="fn-current-strip">
            <span class="fn-current-dot" aria-hidden="true" />
            <span>{{ displayCurrentTag }}</span>
          </div>
          <p class="fn-desc">{{ displayNode.desc }}</p>
        </div>

        <footer class="fn-dock">
          <div class="fn-dock-left">
            <div class="fn-avs">
              <div
                v-for="author in displayAuthors"
                :key="author.id"
                class="fn-av-item"
              >
                <MemberAvatar
                  :preset="author.avatarPreset"
                  :name="author.name"
                  :src="author.avatarSrc"
                  :object-position="author.avatarPosition"
                  :unique-key="`bubble-${displayNode.id}-${author.id}`"
                />
              </div>
            </div>
            <span class="fn-who">{{ authorNamesText }}</span>
            <span class="fn-mods type-mono">{{ modulesText }}</span>
          </div>
          <span class="fn-corner-badge type-mono">
            {{ displayPinned ? 'PIN' : displayNode.badge }}
          </span>
        </footer>
      </div>
    </div>
  </div>
</template>

<style scoped lang="scss">
.bubble-positioner {
  --bubble-ease: cubic-bezier(0.23, 1, 0.32, 1);

  position: absolute;
  top: 0;
  left: 0;
  z-index: 38;
  width: 326px;
  pointer-events: none;
  will-change: transform;
  transition: transform 220ms var(--bubble-ease);
}

.bubble-positioner.is-instant {
  transition: none;
}

.bubble-positioner.is-pinned {
  pointer-events: auto;
}

.bubble-surface {
  opacity: 0;
  filter: drop-shadow(var(--about-shadow));
  transform: translate3d(0, 7px, 0) scale(0.955);
  transition:
    opacity 180ms var(--bubble-ease),
    transform 230ms var(--bubble-ease);
}

.bubble-positioner.is-bottom .bubble-surface {
  transform: translate3d(0, -7px, 0) scale(0.955);
}

.bubble-positioner.is-visible .bubble-surface {
  opacity: 1;
  transform: translate3d(0, 0, 0) scale(1);
}

.fnode-card {
  --chamfer: 10px;
  --card-accent: var(--about-brand);

  position: relative;
  isolation: isolate;
  color: var(--ds-text-primary);
  font-size: 12px;
}

.fnode-card::before,
.fnode-card::after {
  content: '';
  position: absolute;
  z-index: -1;
  clip-path: polygon(
    0 0,
    calc(100% - var(--chamfer)) 0,
    100% var(--chamfer),
    100% 100%,
    var(--chamfer) 100%,
    0 calc(100% - var(--chamfer))
  );
}

.fnode-card::before {
  inset: 0;
  background: var(--card-border, var(--ds-border-strong));
  transition: background-color 200ms ease;
}

.fnode-card::after {
  inset: 1px;
  background: var(--about-panel-elevated);
}

.fn-port-pin {
  position: absolute;
  width: 7px;
  height: 7px;
  border: 1px solid var(--about-panel-elevated);
  border-radius: 1px;
  background: var(--card-accent);
  box-shadow: 0 0 0 2px color-mix(in srgb, var(--card-accent) 28%, transparent);
  transform: translateX(-50%);
  pointer-events: none;
  transition:
    left 200ms var(--bubble-ease),
    background-color 200ms ease;
}

.bubble-positioner.is-top .fn-port-pin {
  bottom: -4px;
}

.bubble-positioner.is-bottom .fn-port-pin {
  top: -4px;
}

.fn-head {
  position: relative;
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 10px 14px 8px 13px;
}

.fn-head::before {
  content: '';
  position: absolute;
  top: 10px;
  bottom: 8px;
  left: 1px;
  width: 2px;
  background: var(--card-accent);
  transition: background-color 200ms ease;
}

.fn-icon {
  display: grid;
  width: 28px;
  height: 28px;
  flex: none;
  place-items: center;
  border-radius: 2px;
  background: var(--about-recess);
  box-shadow: inset 0 0 0 1px var(--ds-border-subtle);
  color: var(--card-accent);
}

.fn-titles {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 2px;
}

.fn-kind {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px 4px;
  color: var(--ds-text-muted);
  font-size: 10px;
}

.fn-kind b {
  color: var(--card-accent);
  font-weight: 600;
  white-space: nowrap;
}

.fn-name {
  color: var(--ds-text-primary);
  font-size: 13.5px;
  font-weight: 650;
  line-height: 1.28;
}

.fn-metric {
  display: flex;
  flex: none;
  flex-direction: column;
  align-items: flex-end;
  line-height: 1.2;
}

.fn-day {
  color: var(--card-accent);
  font-size: 13px;
  font-weight: 700;
}

.fn-date {
  color: var(--ds-text-muted);
  font-size: 10px;
}

.fn-meter {
  position: relative;
  height: 2px;
  margin: 0 1px;
  overflow: hidden;
  background: var(--ds-border-subtle);
}

.fn-meter-fill {
  position: absolute;
  inset: 0;
  background: var(--card-accent);
  transform-origin: left center;
  transition: transform 320ms var(--bubble-ease), background-color 200ms ease;
}

.fn-body {
  padding: 9px 13px 10px;
}

.fn-current-strip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 6px;
  padding: 2px 7px;
  border: 1px solid color-mix(in srgb, var(--about-current-accent) 55%, transparent);
  border-radius: 2px;
  background: color-mix(in srgb, var(--about-current-accent) 12%, transparent);
  color: var(--about-current-accent);
  font-size: 10.5px;
  font-weight: 600;
}

.fn-current-dot {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--about-current-accent);
}

.fn-desc {
  display: -webkit-box;
  margin: 0;
  overflow: hidden;
  color: var(--ds-text-secondary);
  font-size: 12px;
  line-height: 1.58;
  user-select: text;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
}

.fn-dock {
  display: flex;
  height: 30px;
  align-items: stretch;
  justify-content: space-between;
  border-top: 1px solid var(--ds-border-subtle);
}

.fn-dock-left {
  display: flex;
  min-width: 0;
  flex: 1;
  align-items: center;
  gap: 7px;
  padding-left: 13px;
}

.fn-avs {
  display: flex;
  flex: none;
  align-items: center;
}

.fn-av-item {
  width: 18px;
  height: 18px;
  margin-left: -4px;
  overflow: hidden;
  border: 1px solid var(--ds-border-default);
  border-radius: 50%;
}

.fn-av-item:first-child {
  margin-left: 0;
}

.fn-who {
  color: var(--ds-text-secondary);
  font-size: 11px;
  white-space: nowrap;
}

.fn-mods {
  margin-left: auto;
  padding-right: 10px;
  overflow: hidden;
  color: var(--ds-text-muted);
  font-size: 10px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.fn-corner-badge {
  position: relative;
  z-index: 1;
  display: grid;
  flex: none;
  place-items: center;
  padding: 0 10px 0 13px;
  color: var(--card-accent);
  font-size: 10px;
  font-weight: 600;
  white-space: nowrap;
}

.fn-corner-badge::before {
  content: '';
  position: absolute;
  inset: 0;
  z-index: -1;
  background: var(--about-recess);
  clip-path: polygon(6px 0, 100% 0, 100% 100%, 0 100%, 0 6px);
}

.bubble-positioner.is-motion-off,
.bubble-positioner.is-motion-off .bubble-surface,
.bubble-positioner.is-motion-off .fn-meter-fill,
.bubble-positioner.is-motion-off .fn-port-pin {
  transition: none;
}

@media (prefers-reduced-motion: reduce) {
  .bubble-positioner,
  .bubble-surface,
  .fn-meter-fill,
  .fn-port-pin {
    transition: none;
  }
}
</style>
