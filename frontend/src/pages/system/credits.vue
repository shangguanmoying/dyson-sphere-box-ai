<script setup lang="ts">
import {
  Heart,
  RefreshCw,
  SlidersHorizontal,
} from '@lucide/vue'
import {computed, onBeforeUnmount, onMounted, ref} from 'vue'
import {BrowserOpenURL} from '../../../wailsjs/runtime/runtime'
import SponsorPopover from '../../components/system/about/sponsor-popover.vue'
import MarqueeWall from '../../components/system/credits/marquee-wall.vue'
import MyAcknowledgmentPopover from '../../components/system/credits/my-acknowledgment-popover.vue'
import {useCreditsPage} from '../../composables/system/useCreditsPage'
import {usePageAnimations} from '../../composables/usePageAnimations'
import {useThemeMode} from '../../composables/useThemeMode'
import {ABOUT_DISCLAIMER} from '../../data/about-dossier'
import {loadServerAddress} from '../services/server'
import type {SponsorAcknowledgmentVisibility} from '../../types/sponsor'

definePage({meta: {layout: 'main', title: '致谢', fullBleed: true}})

// =============== 独立致谢页 · 纯致谢墙 ===============
// 说明：聚焦纯粹的全幅横向致谢墙体验：上方仅保留简洁居中标题、一行感谢文案及句末赞助爱心入口；
//       「管理我的致谢」收敛至右上角工具图标，按需展开互斥切角浮卡；中段铺展全视口横向滚动墙，底部保留一行免责说明。
// 使用：注册在全局系统导航栏（与日志、星纪、全局设置同级），路由为 /system/credits。
// 边界：挂载时同步服务器有效地址以支持相对路径头像解析；账号登录弹窗打开期间保护切角浮卡不被误收起。

const {isDarkMode} = useThemeMode()
const {pageAnimationsEnabled, loadPageAnimations} = usePageAnimations()
const credits = useCreditsPage()

type ActiveOverlay = 'none' | 'my' | 'sponsor'
const activeOverlay = ref<ActiveOverlay>('none')
const dockRef = ref<HTMLElement | null>(null)

const myPopoverOpen = computed(() => activeOverlay.value === 'my')
const sponsorPopoverOpen = computed(() => activeOverlay.value === 'sponsor')

const isBusyRefreshing = computed(() => (
  credits.listRefreshing.value || credits.listLoading.value || credits.myLoading.value
))

const mySettingsTooltip = computed(() => (
  credits.mySettings.value?.listed ? '管理我的致谢（已上榜）' : '管理我的致谢'
))

const refreshTooltip = computed(() => (
  credits.listError.value ? `${credits.listError.value}，点击重试` : '刷新致谢墙'
))

// =============== 浮卡开关与事件联动 ===============
const openMySettings = (): void => {
  activeOverlay.value = 'my'
  if (credits.isVerifiedAccount.value && !credits.mySettings.value && !credits.myLoading.value) {
    void credits.loadMyAcknowledgment()
  }
}

const toggleMyPopover = (): void => {
  if (activeOverlay.value === 'my') {
    activeOverlay.value = 'none'
    return
  }
  openMySettings()
}

const openSponsor = (): void => {
  activeOverlay.value = 'sponsor'
}

const toggleSponsorPopover = (): void => {
  activeOverlay.value = activeOverlay.value === 'sponsor' ? 'none' : 'sponsor'
}

const handleSaveMyAcknowledgment = (overrideVisibility?: SponsorAcknowledgmentVisibility): void => {
  void credits.saveMyAcknowledgment(overrideVisibility)
}

const handleRefreshAll = (): void => {
  if (isBusyRefreshing.value) return
  void credits.refreshAll()
}

const openUrl = (url: string): void => {
  BrowserOpenURL(url)
}

// =============== 外点收起与账号弹窗保护 ===============
const handleDocumentPointerDown = (event: PointerEvent): void => {
  if (activeOverlay.value === 'none') return
  if (document.body.classList.contains('account-modal-open')) return
  const target = event.target as HTMLElement | null
  if (!target) return
  if (dockRef.value?.contains(target)) return
  if (target.closest('[data-popover-trigger]')) return
  activeOverlay.value = 'none'
}

const handleWindowKeyDown = (event: KeyboardEvent): void => {
  if (event.key !== 'Escape' || activeOverlay.value === 'none') return
  if (document.body.classList.contains('account-modal-open')) return
  activeOverlay.value = 'none'
}

onMounted(() => {
  void loadPageAnimations()
  void loadServerAddress().catch(() => {})
  document.addEventListener('pointerdown', handleDocumentPointerDown)
  window.addEventListener('keydown', handleWindowKeyDown)
})

onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', handleDocumentPointerDown)
  window.removeEventListener('keydown', handleWindowKeyDown)
})
</script>

<template>
  <!-- ~ 独立致谢页（纯致谢墙布局） -->
  <!-- * 说明：满幅通透铺设在 CosmicBackdrop 之上，呈现居中页头、全幅横向致谢墙与底部免责声明 -->
  <!-- * 交互：点击「成为赞助者 / 管理我的致谢」在右上角展开互斥切角浮卡；墙内悬停自动暂停并支持分页加载 -->
  <!-- * 依赖：useCreditsPage、MarqueeWall、MyAcknowledgmentPopover、SponsorPopover -->
  <!-- * 边界：通过 fullBleed 居中铺展在桌面视口内，超小窗口下可平稳纵向滚动无截断 -->
  <section
    class="credits-page"
    :class="{ 'is-dark': isDarkMode, 'is-motion-off': !pageAnimationsEnabled }"
    aria-label="致谢"
  >
    <!-- ~ 右上角操作锚点与互斥切角浮卡 -->
    <div ref="dockRef" class="floating-dock">
      <div
        class="dock-bar"
        :class="{ 'is-elevated': myPopoverOpen || sponsorPopoverOpen }"
      >
        <template v-if="myPopoverOpen || sponsorPopoverOpen">
          <button
            type="button"
            class="dock-pill"
            :class="{ 'is-open': myPopoverOpen }"
            :aria-expanded="myPopoverOpen"
            aria-haspopup="dialog"
            @click.stop="toggleMyPopover"
          >
            <span v-if="credits.mySettings.value?.listed" class="live-dot" aria-hidden="true" />
            <SlidersHorizontal v-else :size="12" :stroke-width="1.85" />
            <span>我的致谢</span>
          </button>

          <button
            type="button"
            class="dock-pill is-gold"
            :class="{ 'is-open': sponsorPopoverOpen }"
            :aria-expanded="sponsorPopoverOpen"
            aria-haspopup="dialog"
            @click.stop="toggleSponsorPopover"
          >
            <Heart :size="12" :stroke-width="1.9" />
            <span>赞助支持</span>
          </button>

          <span class="dock-sep" aria-hidden="true" />
        </template>

        <n-tooltip v-else placement="bottom">
          <template #trigger>
            <button
              type="button"
              class="dock-icon-btn"
              data-popover-trigger
              :aria-label="mySettingsTooltip"
              :aria-expanded="myPopoverOpen"
              aria-haspopup="dialog"
              @click.stop="toggleMyPopover"
            >
              <SlidersHorizontal :size="14" :stroke-width="1.85" />
              <span v-if="credits.mySettings.value?.listed" class="dock-live-dot" aria-hidden="true" />
            </button>
          </template>
          {{ mySettingsTooltip }}
        </n-tooltip>

        <n-tooltip placement="bottom">
          <template #trigger>
            <button
              type="button"
              class="dock-icon-btn"
              :class="{ 'is-spinning': isBusyRefreshing, 'is-warn': Boolean(credits.listError.value) && !isBusyRefreshing }"
              :disabled="isBusyRefreshing"
              :aria-label="refreshTooltip"
              @click.stop="handleRefreshAll"
            >
              <RefreshCw :size="13.5" :stroke-width="1.85" />
            </button>
          </template>
          {{ refreshTooltip }}
        </n-tooltip>
      </div>

      <MyAcknowledgmentPopover
        :open="myPopoverOpen"
        :animations-enabled="pageAnimationsEnabled"
        :is-verified-account="credits.isVerifiedAccount.value"
        :needs-password-change="credits.needsPasswordChange.value"
        :is-account-offline="credits.isAccountOffline.value"
        :settings="credits.mySettings.value"
        :loading="credits.myLoading.value"
        :saving="credits.mySaving.value"
        :error-message="credits.myError.value"
        :save-feedback="credits.mySaveFeedback.value"
        :draft-visibility="credits.draftVisibility.value"
        :draft-display-name="credits.draftDisplayName.value"
        :draft-message="credits.draftMessage.value"
        :display-name-runes="credits.displayNameRunes.value"
        :message-runes="credits.messageRunes.value"
        :local-validation-error="credits.localValidationError.value"
        :has-pending-draft-change="credits.hasPendingDraftChange.value"
        @update:draft-visibility="(v) => { credits.draftVisibility.value = v }"
        @update:draft-display-name="(v) => { credits.draftDisplayName.value = v }"
        @update:draft-message="(v) => { credits.draftMessage.value = v }"
        @save="handleSaveMyAcknowledgment"
        @refresh="credits.loadMyAcknowledgment()"
        @login="credits.openLoginDialog()"
        @retry-verify="credits.retryAccountVerify()"
        @open-sponsor="openSponsor"
      />

      <SponsorPopover
        :open="sponsorPopoverOpen"
        :animations-enabled="pageAnimationsEnabled"
        @open-url="openUrl"
      />
    </div>

    <!-- ~ 纯致谢墙垂直舞台 -->
    <div class="credits-stage">
      <!-- 1. 简洁居中页头 -->
      <header class="credits-hero">
        <h1 class="hero-title">致谢</h1>
        <p class="hero-desc">
          <span>戴森球盒子免费开源，感谢每一位赞助者与开源社区伙伴的支持。</span>
          <n-tooltip placement="right">
            <template #trigger>
              <button
                type="button"
                class="hero-sponsor-heart"
                :class="{ 'is-active': sponsorPopoverOpen }"
                data-popover-trigger
                aria-label="成为赞助者"
                :aria-expanded="sponsorPopoverOpen"
                aria-haspopup="dialog"
                @click="toggleSponsorPopover"
              >
                <Heart :size="15" :stroke-width="2" />
              </button>
            </template>
            成为赞助者
          </n-tooltip>
        </p>
      </header>

      <!-- 2. 全幅横向致谢墙主体 -->
      <MarqueeWall
        :groups="credits.groups.value"
        :total-sponsors="credits.totalSponsors.value"
        :loaded-sponsors-count="credits.loadedSponsorsCount.value"
        :has-more-sponsors="credits.hasMoreSponsors.value"
        :loading-more="credits.loadingMore.value"
        :as-of="credits.asOf.value"
        :animations-enabled="pageAnimationsEnabled"
        @open-url="openUrl"
        @load-more="credits.loadMoreSponsors()"
      />

      <!-- 3. 底部克制免责说明 -->
      <footer class="credits-footer">
        <p>{{ ABOUT_DISCLAIMER }}</p>
      </footer>
    </div>
  </section>
</template>

<style scoped lang="scss">
// =============== 致谢页局部双主题语义变量 ===============
// 说明：日间保持白灰黑无彩色基调 + 古铜金 / 松绿；夜间保持深空黑透明材质 + 恒星金 / 能量青。
.credits-page {
  --about-shell: var(--ds-bg-shell);
  --about-panel: var(--ds-bg-panel);
  --about-panel-elevated: #f8f8f8;
  --about-recess: #e5e5e7;
  --about-brand: var(--ds-brand);
  --about-gold: #9b6c14;
  --about-teal: #0e8f7e;
  --about-shadow: 0 12px 28px rgb(24 24 26 / 0.12);

  --wall-surface: rgb(247 247 248 / 0.88);
  --wall-surface-elevated: rgb(252 252 253 / 0.96);
  --wall-recess: rgb(232 232 235 / 0.78);
  --wall-gold: #9b6c14;
  --wall-teal: #0e8f7e;
  // 致谢墙按身份类型区分的名称高亮色（日间严守高对比低饱和色阶，不引入亮蓝）
  --wall-name-sponsor-top: #8a5609;
  --wall-name-sponsor: #9e6b18;
  --wall-name-cocreate: #0c6f63;
  --wall-name-ecosystem: #3b6a55;
  --wall-name-modders: #543a7c;

  --sp-max-height: calc(100vh - 134px);
  --ack-max-height: calc(100vh - 134px);

  position: relative;
  width: 100%;
  height: 100%;
  overflow: hidden;
  background: transparent;
  color: var(--ds-text-primary);
}

.credits-page.is-dark {
  --about-panel-elevated: #0f1624;
  --about-recess: #080d17;
  --about-gold: #ffc93a;
  --about-teal: #42d8c8;
  --about-shadow: 0 14px 36px rgb(0 0 0 / 0.64);

  --wall-surface: rgb(10 15 26 / 0.72);
  --wall-surface-elevated: rgb(15 22 36 / 0.88);
  --wall-recess: rgb(6 10 19 / 0.76);
  --wall-gold: #ffc93a;
  --wall-teal: #42d8c8;
  // 夜间名称高亮色（与全站社区头衔色阶同源，区分赞助、核心共创、生态基石与模组作者）
  --wall-name-sponsor-top: #ffd686;
  --wall-name-sponsor: #f2be68;
  --wall-name-cocreate: #7ed7ff;
  --wall-name-ecosystem: #4be0c0;
  --wall-name-modders: #c8baff;
}

// =============== 右上角操作锚点 ===============
.floating-dock {
  position: absolute;
  top: 14px;
  right: 24px;
  z-index: 60;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
}

.dock-bar {
  display: flex;
  align-items: center;
  gap: 2px;
  border-radius: 4px;
  transition:
    padding 180ms ease,
    background-color 180ms ease,
    border-color 180ms ease,
    box-shadow 180ms ease;
}

.dock-bar.is-elevated {
  padding: 3px;
  border: 1px solid var(--ds-border-default);
  background: var(--wall-surface-elevated);
  box-shadow: var(--about-shadow);
  backdrop-filter: blur(10px);
}

.dock-sep {
  width: 1px;
  height: 14px;
  margin: 0 2px;
  background: var(--ds-border-subtle);
}

.dock-pill {
  appearance: none;
  display: inline-flex;
  height: 28px;
  align-items: center;
  gap: 6px;
  padding: 0 11px;
  border: 0;
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-secondary);
  font-family: inherit;
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  transition:
    background-color 160ms ease,
    color 160ms ease;
}

.dock-pill:hover {
  background: var(--ds-hover-bg);
  color: var(--ds-text-primary);
}

.dock-pill.is-open {
  background: var(--ds-active-bg);
  color: var(--ds-text-primary);
}

.dock-pill.is-gold svg {
  color: var(--wall-gold);
}

.dock-pill.is-gold:hover {
  background: color-mix(in srgb, var(--wall-gold) 10%, transparent);
  color: var(--ds-text-primary);
}

.dock-pill.is-gold.is-open {
  background: color-mix(in srgb, var(--wall-gold) 15%, transparent);
  color: var(--wall-gold);
}

.dock-icon-btn {
  position: relative;
  appearance: none;
  display: grid;
  width: 28px;
  height: 28px;
  place-items: center;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
  transition:
    background-color 160ms ease,
    color 160ms ease,
    transform 140ms cubic-bezier(0.23, 1, 0.32, 1);
}

@media (hover: hover) and (pointer: fine) {
  .dock-icon-btn:hover:not(:disabled) {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }
}

.dock-icon-btn:active:not(:disabled) {
  transform: scale(0.94);
}

.dock-icon-btn:focus-visible {
  outline: 2px solid var(--ds-brand);
  outline-offset: 2px;
}

.dock-icon-btn:disabled {
  opacity: 0.45;
  cursor: default;
}

.dock-icon-btn.is-warn {
  color: var(--ds-warning);
}

.dock-icon-btn.is-spinning svg {
  animation: credits-spin 0.9s linear infinite;
}

.dock-live-dot {
  position: absolute;
  top: 5px;
  right: 5px;
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--wall-teal);
}

// =============== 纯致谢墙舞台 ===============
.credits-stage {
  display: flex;
  width: 100%;
  height: 100%;
  flex-direction: column;
  justify-content: space-between;
  overflow-x: hidden;
  overflow-y: auto;
  scrollbar-width: thin;
}

// =============== 居中页头 ===============
.credits-hero {
  display: flex;
  flex: none;
  max-width: 680px;
  margin: 0 auto;
  padding: clamp(26px, 4.5vh, 46px) 32px 10px;
  flex-direction: column;
  align-items: center;
  text-align: center;
}

.hero-title {
  margin: 0;
  color: var(--ds-text-primary);
  font-size: 34px;
  font-weight: 700;
  letter-spacing: -0.02em;
  line-height: 1.2;
}

.hero-desc {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 2px;
  margin: 12px 0 0;
  color: var(--ds-text-secondary);
  font-size: 14px;
  line-height: 1.65;
}

// 句末赞助爱心入口：保持文案克制纯净，仅以一枚低饱和暖金爱心承接「成为赞助者」浮卡入口。
.hero-sponsor-heart {
  appearance: none;
  display: inline-grid;
  width: 26px;
  height: 26px;
  margin-left: 2px;
  place-items: center;
  padding: 0;
  border: 0;
  border-radius: 50%;
  background: transparent;
  color: var(--wall-gold);
  cursor: pointer;
  transition:
    background-color 160ms ease,
    color 160ms ease,
    transform 150ms cubic-bezier(0.23, 1, 0.32, 1);
}

.hero-sponsor-heart svg {
  fill: transparent;
  transition: fill 160ms ease;
}

@media (hover: hover) and (pointer: fine) {
  .hero-sponsor-heart:hover {
    background: color-mix(in srgb, var(--wall-gold) 14%, transparent);
    transform: scale(1.1);
  }

  .hero-sponsor-heart:hover svg {
    fill: color-mix(in srgb, var(--wall-gold) 36%, transparent);
  }
}

.hero-sponsor-heart:active {
  transform: scale(0.92);
}

.hero-sponsor-heart:focus-visible {
  outline: 2px solid var(--wall-gold);
  outline-offset: 2px;
}

.hero-sponsor-heart.is-active {
  background: color-mix(in srgb, var(--wall-gold) 18%, transparent);
}

.hero-sponsor-heart.is-active svg {
  fill: var(--wall-gold);
}

.live-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--wall-teal);
}

// =============== 底部克制免责说明 ===============
.credits-footer {
  flex: none;
  width: 100%;
  max-width: 1100px;
  margin: 0 auto;
  padding: 10px 32px 22px;
  text-align: center;
}

.credits-footer p {
  margin: 0;
  color: var(--ds-text-muted);
  font-size: 11px;
  line-height: 1.6;
  opacity: 0.78;
}

@keyframes credits-spin {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}

.credits-page.is-motion-off .dock-icon-btn.is-spinning svg {
  animation: none;
}

.credits-page.is-motion-off .hero-sponsor-heart,
.credits-page.is-motion-off .dock-icon-btn {
  transition: none;
  transform: none;
}

@media (prefers-reduced-motion: reduce) {
  .dock-icon-btn.is-spinning svg {
    animation: none;
  }

  .hero-sponsor-heart,
  .dock-icon-btn {
    transition: none;
    transform: none;
  }
}
</style>
