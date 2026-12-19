<script setup lang="ts">
import {Minus, Plus, RefreshCw} from '@lucide/vue'
import {computed, onMounted, ref} from 'vue'
import {BrowserOpenURL} from '../../../wailsjs/runtime/runtime'
import AboutDeveloperDock from '../../components/system/about/developer-dock.vue'
import AboutOrbitalTimeline from '../../components/system/about/orbital-timeline.vue'
import {useAboutChronicle} from '../../composables/system/useAboutChronicle'
import {useAppVersion} from '../../composables/useAppVersion'
import {usePageAnimations} from '../../composables/usePageAnimations'
import {useThemeMode} from '../../composables/useThemeMode'

definePage({ meta: { layout: 'main', title: '星纪', fullBleed: true } })

// =============== 版本、双层星纪同步与偏好状态 ===============
// 说明：先展示打包期主分支快照或本地缓存，再在后台同步远端提交与贡献者档案。
const { appVersion, loadAppVersion } = useAppVersion()
const { pageAnimationsEnabled, loadPageAnimations } = usePageAnimations()
const { isDarkMode } = useThemeMode()
const {
  chronicle,
  sourceLabel,
  latestShortSha,
  syncedAtText,
  lastSyncNote,
  isSyncing,
  initChronicle,
  refreshChronicle,
} = useAboutChronicle()

const syncTooltipText = computed(() => {
  if (isSyncing.value) return '正在同步远端主分支记录…'
  const parts = [sourceLabel.value]
  if (latestShortSha.value) parts.push(latestShortSha.value)
  if (syncedAtText.value) parts.push(syncedAtText.value)
  const summary = parts.join(' · ')
  return lastSyncNote.value ? `${summary}（${lastSyncNote.value}，点击重试）` : `${summary} · 点击同步最新记录`
})

const handleForceSync = (): void => {
  void refreshChronicle(true)
}

onMounted(() => {
  void loadAppVersion()
  void loadPageAnimations()
  void initChronicle()
})

// =============== 开发者轨道与缩放协同状态 ===============
const visibleDevelopers = computed(() => chronicle.value.developers)

const developerNodeCounts = computed<Record<string, number>>(() => {
  const counts: Record<string, number> = {}
  const nodes = chronicle.value.nodes
  for (const dev of visibleDevelopers.value) {
    counts[dev.id] = nodes.filter(
      node => node.authors.includes(dev.id) || node.lane === dev.id,
    ).length
  }
  return counts
})

const activeAuthorId = ref<string | null>(null)
const hoveredDevId = ref<string | null>(null)
const zoomPercent = ref(100)
const timelineRef = ref<InstanceType<typeof AboutOrbitalTimeline> | null>(null)

const activeAuthor = computed(() => (
  activeAuthorId.value
    ? visibleDevelopers.value.find(dev => dev.id === activeAuthorId.value) ?? null
    : null
))

const toggleAuthorFilter = (devId: string): void => {
  activeAuthorId.value = activeAuthorId.value === devId ? null : devId
}

const clearAuthorFilter = (): void => {
  activeAuthorId.value = null
}

const handleZoomSliderInput = (event: Event): void => {
  const target = event.target as HTMLInputElement | null
  if (!target) return
  timelineRef.value?.setZoomPercent(Number(target.value), true)
}

const handleZoomStep = (delta: number): void => {
  timelineRef.value?.stepZoom(delta)
}

const handleZoomReset = (): void => {
  timelineRef.value?.focusCurrentVersion(true)
}

const openUrl = (url: string): void => {
  BrowserOpenURL(url)
}
</script>

<template>
  <!-- ~ 星纪 · 全幅通透 Three.js 多轨星图页 -->
  <!-- * 说明：Three.js 星云画布满幅铺底，右上角头像群/致谢与右下角缩放条全透明悬浮于星云之上，无实色切边 -->
  <!-- * 交互：滚轮缩放、拖拽惯性平移、悬停/点击节点在标题反方向浮现切角气泡、点击开发者头像筛选专属轨道 -->
  <!-- * 依赖：依赖 useAboutChronicle、AboutDeveloperDock、AboutOrbitalTimeline、useAppVersion、useThemeMode、usePageAnimations -->
  <!-- * 边界：通过 fullBleed 锁定视口高度无外层滚动条；所有主题变量均通过局部类名 .is-dark 切换，零全局样式泄漏 -->
  <section
    class="about-page"
    :class="{ 'is-dark': isDarkMode, 'is-motion-off': !pageAnimationsEnabled }"
    aria-label="星纪"
  >
    <!-- ~ 满幅交互式多轨星图舞台（星云贯穿顶底整幅视口） -->
    <AboutOrbitalTimeline
      ref="timelineRef"
      :developers="visibleDevelopers"
      :nodes="chronicle.nodes"
      :months="chronicle.months"
      :major-gaps="chronicle.majorGaps"
      :launch-date="chronicle.launchDate"
      :snapshot-date="chronicle.snapshotDate"
      :current-version="appVersion"
      kind-filter="all"
      :active-author-id="activeAuthorId"
      :hovered-dev-id="hoveredDevId"
      :is-dark="isDarkMode"
      :animations-enabled="pageAnimationsEnabled"
      @hover-dev="(id) => { hoveredDevId = id }"
      @toggle-author="toggleAuthorFilter"
      @clear-author="clearAuthorFilter"
      @zoom-change="(pct) => { zoomPercent = pct }"
    />

    <!-- ~ 右上角透明悬浮层：仅保留开发者头像群、致谢按钮与按需筛选恢复芯片 -->
    <header class="about-header">
      <button
        v-if="activeAuthor"
        type="button"
        class="author-filter-chip"
        @click="clearAuthorFilter"
      >
        仅看 {{ activeAuthor.name }} 轨道 ×
      </button>

      <AboutDeveloperDock
        class="header-interactive"
        :developers="visibleDevelopers"
        :active-author-id="activeAuthorId"
        :node-counts="developerNodeCounts"
        :total-nodes="chronicle.nodes.length"
        :animations-enabled="pageAnimationsEnabled"
        @hover-dev="(id) => { hoveredDevId = id }"
        @toggle-author="toggleAuthorFilter"
        @open-url="openUrl"
      />
    </header>

    <!-- ~ 右下角透明悬浮缩放控制条 -->
    <footer class="about-statusbar" aria-label="时间线缩放控制">
      <div class="st-right">
        <button
          type="button"
          class="z-step"
          title="缩小"
          aria-label="缩小时间线"
          @click="handleZoomStep(-25)"
        >
          <Minus :size="12" :stroke-width="2" />
        </button>
        <input
          class="z-slider"
          type="range"
          min="50"
          max="200"
          step="5"
          :value="zoomPercent"
          aria-label="时间线缩放比例"
          @input="handleZoomSliderInput"
        />
        <button
          type="button"
          class="z-step"
          title="放大"
          aria-label="放大时间线"
          @click="handleZoomStep(25)"
        >
          <Plus :size="12" :stroke-width="2" />
        </button>
        <button
          type="button"
          class="z-pct type-mono"
          title="恢复 100% 舒适视野并定位到当前版本"
          @click="handleZoomReset"
        >
          {{ zoomPercent }}%
        </button>
        <span class="z-ver type-mono">{{ appVersion }}</span>
        <n-tooltip placement="top" :delay="120">
          <template #trigger>
            <span class="inline-flex">
              <button
                type="button"
                class="z-step"
                :disabled="isSyncing"
                aria-label="同步远端主分支记录"
                :aria-busy="isSyncing"
                @click="handleForceSync"
              >
                <RefreshCw :size="12" :stroke-width="2" :class="{ 'is-spinning': isSyncing }" />
              </button>
            </span>
          </template>
          <span>{{ syncTooltipText }}</span>
        </n-tooltip>
      </div>
    </footer>
  </section>
</template>

<style scoped lang="scss">
// =============== 星纪页局部双主题语义变量（与首页戴森球动画及全局 style.scss 同源） ===============
// 说明：日间延续 #ebebeb 白灰黑无彩色基调（不使用蓝色），配合石墨黑 / 松绿 / 古铜金；
//       夜间延续 #03060d 星云深空黑 + 戴森炫蓝 #5aaefc / 能量青 #42d8c8 / 里程碑金 #ffc93a；
//       严格通过本页根元素 .is-dark 类切换，不依赖 :global() 选择器。
.about-page {
  --about-shell: var(--ds-bg-shell);
  --about-panel: var(--ds-bg-panel);
  --about-panel-elevated: #f8f8f8;
  --about-recess: #e2e2e4;
  --about-brand: var(--ds-brand);
  --about-star-cyan: #3a3a3e;
  --about-gold: #a88418;
  --about-teal: #0e8f7e;
  --about-purple: #5c5c62;
  --about-current-accent: #94682a;
  --about-grid: rgb(24 24 26 / 0.036);
  --about-grid-major: rgb(24 24 26 / 0.072);
  --about-axis: rgb(24 24 26 / 0.34);
  --about-rail-faint: rgb(24 24 26 / 0.11);
  --about-shadow: 0 12px 28px rgb(24 24 26 / 0.12);
  --about-ease: cubic-bezier(0.23, 1, 0.32, 1);

  position: relative;
  display: flex;
  width: 100%;
  height: 100%;
  flex-direction: column;
  overflow: hidden;
  // 背景保持完全透明，直接复用主壳层的全局 CosmicBackdrop 宇宙背景，与其它系统页面完全统一
  background: transparent;
  color: var(--ds-text-primary);
}

.about-page.is-dark {
  --about-panel-elevated: #0f1624;
  --about-recess: #080d17;
  --about-star-cyan: #5aaefc;
  --about-gold: #ffc93a;
  --about-teal: #42d8c8;
  --about-purple: #7a8cff;
  --about-current-accent: #5fe0ff;
  --about-grid: rgb(214 230 255 / 0.028);
  --about-grid-major: rgb(214 230 255 / 0.058);
  --about-axis: rgb(140 186 248 / 0.32);
  --about-rail-faint: rgb(110 156 226 / 0.12);
  --about-shadow: 0 14px 36px rgb(0 0 0 / 0.64);

  background: transparent;
}

// =============== 顶栏透明悬浮层（直接透出满幅星云背景） ===============
.about-header {
  position: absolute;
  top: 0;
  right: 0;
  left: 0;
  z-index: 45;
  display: flex;
  height: 54px;
  align-items: center;
  justify-content: flex-end;
  gap: 12px;
  padding: 0 24px;
  background: transparent;
  pointer-events: none;
}

.header-interactive {
  pointer-events: auto;
}

.author-filter-chip {
  appearance: none;
  display: inline-flex;
  height: 24px;
  align-items: center;
  padding: 0 9px;
  border: 1px solid var(--about-gold);
  border-radius: 2px;
  background: color-mix(in srgb, var(--about-panel-elevated) 78%, transparent);
  color: var(--about-gold);
  font-family: inherit;
  font-size: 11px;
  white-space: nowrap;
  cursor: pointer;
  pointer-events: auto;
  transition:
    background-color 160ms ease,
    color 160ms ease,
    transform 160ms var(--about-ease);
}

.author-filter-chip:hover {
  background: color-mix(in srgb, var(--about-gold) 18%, var(--about-panel-elevated));
}

.author-filter-chip:active {
  transform: scale(0.97);
}

// =============== 底部透明悬浮缩放条（直接透出满幅星云背景） ===============
.about-statusbar {
  position: absolute;
  right: 0;
  bottom: 0;
  left: 0;
  z-index: 30;
  display: flex;
  height: 44px;
  align-items: center;
  justify-content: flex-end;
  padding: 0 22px;
  background: transparent;
  pointer-events: none;
}

.st-right {
  display: flex;
  flex: none;
  align-items: center;
  gap: 7px;
  pointer-events: auto;
}

.z-step {
  appearance: none;
  display: grid;
  width: 24px;
  height: 24px;
  place-items: center;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  background: color-mix(in srgb, var(--about-panel-elevated) 72%, transparent);
  color: var(--ds-text-secondary);
  cursor: pointer;
  transition:
    border-color 160ms ease,
    color 160ms ease,
    transform 160ms var(--about-ease);
}

.z-step:hover {
  border-color: var(--ds-border-strong);
  color: var(--ds-text-primary);
}

.z-step:active:not(:disabled) {
  transform: scale(0.94);
}

.z-step:disabled {
  cursor: wait;
  opacity: 0.65;
}

.z-step .is-spinning {
  animation: about-sync-spin 1s linear infinite;
}

@keyframes about-sync-spin {
  to {
    transform: rotate(360deg);
  }
}

.z-slider {
  -webkit-appearance: none;
  appearance: none;
  width: 82px;
  height: 2px;
  background: var(--ds-border-default);
  outline: none;
  cursor: pointer;
}

.z-slider::-webkit-slider-thumb {
  -webkit-appearance: none;
  width: 10px;
  height: 10px;
  border: 1px solid var(--about-panel-elevated);
  border-radius: 1px;
  background: var(--about-brand);
  cursor: pointer;
}

.z-pct {
  appearance: none;
  min-width: 38px;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--ds-text-secondary);
  font-size: 11px;
  text-align: center;
  cursor: pointer;
  transition: color 160ms ease;
}

.z-pct:hover {
  color: var(--ds-text-primary);
}

.z-ver {
  padding-left: 8px;
  border-left: 1px solid var(--ds-border-subtle);
  color: var(--ds-text-muted);
  font-size: 11px;
  white-space: nowrap;
}

.about-page.is-motion-off .author-filter-chip,
.about-page.is-motion-off .z-step,
.about-page.is-motion-off .z-step .is-spinning {
  transition: none;
  animation: none;
}

@media (prefers-reduced-motion: reduce) {
  .author-filter-chip,
  .z-step,
  .z-step .is-spinning {
    transition: none;
    animation: none;
  }
}
</style>
