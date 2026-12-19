<script setup lang="ts">
import {ExternalLink, Heart} from '@lucide/vue'
import {computed, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import {useRouter} from 'vue-router'
import {ABOUT_CREDIT_GROUPS, ABOUT_DISCLAIMER} from '../../../data/about-dossier'
import type {AboutAccentTone, AboutDeveloperProfile, AboutTagTone} from '../../../types/about'
import MemberAvatar from './member-avatar.vue'
import SponsorPopover from './sponsor-popover.vue'

// =============== 右上角开发者头像群与切角履历浮卡 ===============
// 说明：仿 GitHub Contributors 无外框重叠头像群，悬停时平滑扇开头像、高亮对应开发者星轨并弹出量化切角履历卡；
//       右侧并置轻量的「致谢」与「赞助」按钮，按需互斥展开致谢名单浮卡或服务端驱动的赞助选择浮卡。
// 使用：由 pages/system/about.vue 置于页面右上角，双向同步选中作者与悬停高亮轨道状态。
// 边界：不在 <style scoped> 内使用 :global()；所有动效均受 animationsEnabled 与 reduced-motion 约束。

interface DeveloperDockProps {
  readonly developers: readonly AboutDeveloperProfile[]
  readonly activeAuthorId: string | null
  readonly nodeCounts: Readonly<Record<string, number>>
  readonly totalNodes: number
  readonly animationsEnabled: boolean
}

const props = defineProps<DeveloperDockProps>()

const emit = defineEmits<{
  (e: 'hover-dev', id: string | null): void
  (e: 'toggle-author', id: string): void
  (e: 'open-url', url: string): void
}>()

const router = useRouter()
const rootRef = ref<HTMLDivElement | null>(null)
const openDevId = ref<string | null>(null)
const activeTagIndex = ref(0)
const creditsOpen = ref(false)
const sponsorOpen = ref(false)
let hideTimer: number | null = null

const activeDev = computed<AboutDeveloperProfile | null>(() => {
  if (!openDevId.value) return null
  return props.developers.find(d => d.id === openDevId.value) ?? null
})

const activeDevNodeCount = computed(() => {
  if (!activeDev.value) return 0
  return props.nodeCounts[activeDev.value.id] ?? 0
})

const activeDevMeterRatio = computed(() => {
  if (!props.totalNodes) return 0
  return Math.max(0.08, Math.min(1, activeDevNodeCount.value / props.totalNodes))
})

const activeTagTip = computed(() => {
  const dev = activeDev.value
  if (!dev || dev.tags.length === 0) return ''
  return dev.tags[activeTagIndex.value]?.tooltip ?? dev.tags[0].tooltip
})

const totalCreditCount = computed(() => (
  ABOUT_CREDIT_GROUPS.reduce((sum, group) => sum + group.entries.length, 0)
))

watch(openDevId, () => {
  activeTagIndex.value = 0
})

const toneColorVar = (tone: AboutAccentTone): string => {
  switch (tone) {
    case 'teal':
      return 'var(--about-teal)'
    case 'gold':
      return 'var(--about-gold)'
    case 'purple':
      return 'var(--about-purple)'
    default:
      return 'var(--about-star-cyan)'
  }
}

const tagToneClass = (tone: AboutTagTone): string => {
  if (tone === 'cert') return 'is-cert'
  if (tone === 'career') return 'is-career'
  return 'is-eng'
}

// =============== 悬停意图与外部关闭 ===============
// 说明：头像移入履历卡之间留有 210ms 容差，避免指针跨过缝隙时闪烁收起；点击外部或按 Escape 立即收起。
const clearHideTimer = (): void => {
  if (hideTimer !== null) {
    window.clearTimeout(hideTimer)
    hideTimer = null
  }
}

const scheduleCloseDev = (delay = 210): void => {
  clearHideTimer()
  hideTimer = window.setTimeout(() => {
    openDevId.value = null
    emit('hover-dev', null)
    hideTimer = null
  }, delay)
}

const handleAvatarEnter = (devId: string): void => {
  clearHideTimer()
  creditsOpen.value = false
  sponsorOpen.value = false
  openDevId.value = devId
  emit('hover-dev', devId)
}

const handleAvatarLeave = (): void => {
  scheduleCloseDev(210)
}

const handleAvatarClick = (devId: string): void => {
  clearHideTimer()
  creditsOpen.value = false
  sponsorOpen.value = false
  openDevId.value = devId
  emit('toggle-author', devId)
}

const handlePopoverEnter = (): void => {
  clearHideTimer()
}

const handlePopoverLeave = (): void => {
  scheduleCloseDev(180)
}

const toggleCredits = (): void => {
  clearHideTimer()
  openDevId.value = null
  emit('hover-dev', null)
  sponsorOpen.value = false
  creditsOpen.value = !creditsOpen.value
}

const toggleSponsor = (): void => {
  clearHideTimer()
  openDevId.value = null
  emit('hover-dev', null)
  creditsOpen.value = false
  sponsorOpen.value = !sponsorOpen.value
}

const closeAll = (): void => {
  clearHideTimer()
  if (openDevId.value !== null) {
    openDevId.value = null
    emit('hover-dev', null)
  }
  creditsOpen.value = false
  sponsorOpen.value = false
}

const openCreditsPage = (): void => {
  closeAll()
  void router.push('/system/credits')
}

const handleDocumentPointerDown = (event: PointerEvent): void => {
  // 账号登录弹窗打开期间不关闭背后浮卡，便于登录后自动加载实时赞助方案
  if (document.body.classList.contains('account-modal-open')) return
  if (!rootRef.value?.contains(event.target as Node)) {
    closeAll()
  }
}

const handleWindowKeyDown = (event: KeyboardEvent): void => {
  if (document.body.classList.contains('account-modal-open')) return
  if (event.key === 'Escape') {
    closeAll()
  }
}

onMounted(() => {
  document.addEventListener('pointerdown', handleDocumentPointerDown)
  window.addEventListener('keydown', handleWindowKeyDown)
})

onBeforeUnmount(() => {
  clearHideTimer()
  document.removeEventListener('pointerdown', handleDocumentPointerDown)
  window.removeEventListener('keydown', handleWindowKeyDown)
})
</script>

<template>
  <!-- ~ 右上角开发者头像群与致谢区 -->
  <!-- * 说明：展示参与本项目研发的开发者圆形头像群与致谢面板触发器 -->
  <!-- * 交互：悬停头像扇开并弹出量化切角履历卡，同时通知时间线高亮其专属轨道；点击头像或卡内按钮独显该开发者轨道 -->
  <!-- * 依赖：依赖 MemberAvatar、ABOUT_CREDIT_GROUPS 与 ABOUT_DISCLAIMER -->
  <!-- * 边界：当开发者配置了真实头像加载失败时自动回退内置矢量肖像；动效关闭时所有过渡立即直达 -->
  <div
    ref="rootRef"
    class="dev-dock"
    :class="{ 'is-motion-off': !animationsEnabled }"
    aria-label="项目开发者与致谢"
  >
    <div class="avatar-stack" role="list" aria-label="开发者头像列表">
      <button
        v-for="(dev, index) in developers"
        :key="dev.id"
        type="button"
        role="listitem"
        class="avatar-btn"
        :class="{
          'is-active': activeAuthorId === dev.id,
          'is-hovered': openDevId === dev.id,
        }"
        :style="{
          '--av-tone': toneColorVar(dev.tone),
          zIndex: openDevId === dev.id || activeAuthorId === dev.id ? 12 : developers.length - index + 1,
        }"
        :aria-label="`${dev.name} · ${dev.role}`"
        :aria-expanded="openDevId === dev.id"
        @mouseenter="handleAvatarEnter(dev.id)"
        @mouseleave="handleAvatarLeave"
        @focus="handleAvatarEnter(dev.id)"
        @click.stop="handleAvatarClick(dev.id)"
      >
        <MemberAvatar
          :preset="dev.avatarPreset"
          :name="dev.name"
          :src="dev.avatarSrc"
          :object-position="dev.avatarPosition"
          :unique-key="`dock-${dev.id}`"
        />
      </button>
    </div>

    <span class="dock-sep" aria-hidden="true" />

    <div class="dock-tools">
      <button
        type="button"
        class="dock-tool-btn"
        :class="{ 'is-active': creditsOpen }"
        :aria-expanded="creditsOpen"
        aria-haspopup="dialog"
        @click.stop="toggleCredits"
      >
        致谢
      </button>

      <button
        type="button"
        class="dock-tool-btn dock-sponsor-btn"
        :class="{ 'is-active': sponsorOpen }"
        :aria-expanded="sponsorOpen"
        aria-haspopup="dialog"
        @click.stop="toggleSponsor"
      >
        <Heart :size="12" :stroke-width="2" class="dock-sponsor-icon" />
        <span>赞助</span>
      </button>
    </div>

    <!-- ~ 开发者履历切角浮卡 -->
    <!-- * 说明：复刻量化蓝图 .fnode 10px 切角分舱结构，悬停资质/履历标签时在下方实时解释其对盒子的工程价值 -->
    <!-- * 交互：指针可在头像与浮卡之间无缝移动；点击底栏按钮可独显或恢复全部轨道 -->
    <div
      class="dock-popover"
      :class="{ 'is-open': Boolean(activeDev) }"
      role="region"
      aria-label="开发者履历档案"
      @mouseenter="handlePopoverEnter"
      @mouseleave="handlePopoverLeave"
    >
      <div
        v-if="activeDev"
        class="fnode-card"
        :style="{
          '--card-accent': toneColorVar(activeDev.tone),
          '--card-border': 'var(--ds-border-strong)',
        }"
      >
        <header class="fn-head">
          <div class="dp-av-lg">
            <MemberAvatar
              :preset="activeDev.avatarPreset"
              :name="activeDev.name"
              :src="activeDev.avatarSrc"
              :object-position="activeDev.avatarPosition"
              :unique-key="`card-${activeDev.id}`"
            />
          </div>
          <div class="fn-titles">
            <span class="fn-kind">
              <b>{{ activeDev.role }}</b>
              <span aria-hidden="true">·</span>
              <span class="type-mono">{{ activeDev.code }}</span>
              <button
                v-if="activeDev.profileUrl"
                type="button"
                class="dp-profile-link"
                title="在浏览器打开贡献者主页"
                @click.stop="emit('open-url', activeDev.profileUrl)"
              >
                主页
                <ExternalLink :size="10" :stroke-width="1.8" />
              </button>
            </span>
            <strong class="fn-name">{{ activeDev.name }}</strong>
          </div>
          <div class="fn-metric">
            <span class="fn-day type-mono">{{ activeDevNodeCount }}</span>
            <span class="fn-date">关联节点</span>
          </div>
        </header>

        <div class="fn-meter" aria-hidden="true">
          <div class="fn-meter-fill" :style="{ transform: `scaleX(${activeDevMeterRatio.toFixed(3)})` }" />
        </div>

        <div class="fn-body">
          <p class="fn-desc">{{ activeDev.bio }}</p>
          <div v-if="activeDev.tags.length > 0" class="dp-tags">
            <button
              v-for="(tag, idx) in activeDev.tags"
              :key="tag.key"
              type="button"
              class="dp-tag"
              :class="[tagToneClass(tag.tone), { 'is-selected': idx === activeTagIndex }]"
              @mouseenter="activeTagIndex = idx"
              @focus="activeTagIndex = idx"
              @click.stop="activeTagIndex = idx"
            >
              {{ tag.label }}
            </button>
          </div>
          <div v-if="activeTagTip" class="dp-tip">{{ activeTagTip }}</div>
        </div>

        <footer class="fn-dock">
          <div class="fn-dock-left">
            <span class="dp-hint">悬停或点击标签查看对应项目价值</span>
          </div>
          <button
            type="button"
            class="dp-action-btn"
            @click.stop="emit('toggle-author', activeDev.id)"
          >
            {{ activeAuthorId === activeDev.id ? '显示全部轨道' : '独显 TA 的轨道' }}
          </button>
        </footer>
      </div>
    </div>

    <!-- ~ 致谢与免责切角浮卡 -->
    <!-- * 说明：集中呈现核心共创、生态基石、社区模组作者名单及工具免责声明 -->
    <!-- * 交互：带有公开主页链接的条目支持点击通过系统浏览器直达 -->
    <div
      class="dock-popover dock-popover-credits"
      :class="{ 'is-open': creditsOpen }"
      role="dialog"
      aria-label="项目致谢名单"
    >
      <div
        class="fnode-card"
        :style="{
          '--card-accent': 'var(--about-gold)',
          '--card-border': 'var(--ds-border-strong)',
        }"
      >
        <header class="fn-head">
          <div class="fn-titles">
            <span class="fn-kind"><b>致谢频段</b> · 开源与共创</span>
            <strong class="fn-name">项目致谢名单</strong>
          </div>
          <div class="fn-metric">
            <span class="fn-day type-mono">{{ String(totalCreditCount).padStart(2, '0') }}</span>
            <span class="fn-date">条记录</span>
          </div>
        </header>

        <div class="fn-meter" aria-hidden="true">
          <div class="fn-meter-fill" style="transform: scaleX(1)" />
        </div>

        <div class="fn-body cr-body">
          <section v-for="group in ABOUT_CREDIT_GROUPS" :key="group.key" class="cr-group">
            <div class="cr-group-head">
              <span class="cr-group-title">{{ group.title }}</span>
              <span class="cr-group-sub">{{ group.subtitle }}</span>
            </div>
            <div v-for="entry in group.entries" :key="entry.channel" class="cr-row">
              <div class="cr-row-main">
                <button
                  v-if="entry.url"
                  type="button"
                  class="cr-link"
                  @click.stop="emit('open-url', entry.url)"
                >
                  <span>{{ entry.name }}</span>
                  <ExternalLink :size="11" :stroke-width="1.8" />
                </button>
                <span v-else class="cr-name">{{ entry.name }}</span>
                <span v-if="entry.tag" class="cr-tag">{{ entry.tag }}</span>
              </div>
              <small class="cr-role">{{ entry.role }}</small>
            </div>
          </section>
          <p class="cr-disclaimer">{{ ABOUT_DISCLAIMER }}</p>
        </div>

        <footer class="fn-dock">
          <div class="fn-dock-left">
            <span class="dp-hint">查看实时赞助致谢榜单与个人设置</span>
          </div>
          <button
            type="button"
            class="dp-action-btn"
            @click.stop="openCreditsPage"
          >
            进入完整致谢页 →
          </button>
        </footer>
      </div>
    </div>

    <!-- ~ 赞助选择切角浮卡 -->
    <!-- * 说明：展示服务端赞助档位、当前赞助权益与爱发电跳链支付及订单认领入口 -->
    <SponsorPopover
      :open="sponsorOpen"
      :animations-enabled="animationsEnabled"
      @open-url="(url) => emit('open-url', url)"
    />
  </div>
</template>

<style scoped lang="scss">
.dev-dock {
  --dock-ease: cubic-bezier(0.23, 1, 0.32, 1);

  position: relative;
  display: flex;
  flex: none;
  align-items: center;
  gap: 12px;
}

.avatar-stack {
  display: flex;
  align-items: center;
}

.avatar-btn {
  position: relative;
  width: 34px;
  height: 34px;
  margin-left: -7px;
  padding: 0;
  overflow: hidden;
  border: 2px solid var(--about-shell);
  border-radius: 50%;
  background: var(--about-panel);
  cursor: pointer;
  outline: none;
  transition:
    margin-left 240ms var(--dock-ease),
    transform 220ms var(--dock-ease),
    border-color 180ms ease,
    box-shadow 220ms var(--dock-ease);
}

.avatar-btn:first-child {
  margin-left: 0;
}

@media (hover: hover) and (pointer: fine) {
  .avatar-stack:hover .avatar-btn:not(:first-child),
  .avatar-stack:focus-within .avatar-btn:not(:first-child) {
    margin-left: 5px;
  }

  .avatar-btn:hover {
    transform: translateY(-2px) scale(1.05);
    border-color: var(--av-tone, var(--about-brand));
    box-shadow: 0 4px 12px color-mix(in srgb, var(--av-tone, var(--about-brand)) 28%, transparent);
  }
}

.avatar-btn.is-active,
.avatar-btn.is-hovered {
  transform: translateY(-2px) scale(1.04);
  border-color: var(--av-tone, var(--about-brand));
  box-shadow: 0 0 0 2px color-mix(in srgb, var(--av-tone, var(--about-brand)) 24%, transparent);
}

.avatar-btn:active {
  transform: translateY(-1px) scale(0.97);
}

.avatar-btn:focus-visible {
  outline: 2px solid var(--about-brand);
  outline-offset: 2px;
}

.dock-sep {
  width: 1px;
  height: 16px;
  background: var(--ds-border-subtle);
}

.dock-tools {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.dock-tool-btn {
  appearance: none;
  display: inline-flex;
  height: 26px;
  align-items: center;
  justify-content: center;
  gap: 5px;
  padding: 0 10px;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  background: color-mix(in srgb, var(--about-panel-elevated) 68%, transparent);
  color: var(--ds-text-secondary);
  font-family: inherit;
  font-size: 11.5px;
  cursor: pointer;
  transition:
    border-color 180ms ease,
    background-color 180ms ease,
    color 180ms ease,
    transform 160ms var(--dock-ease);
}

.dock-tool-btn:hover,
.dock-tool-btn.is-active {
  border-color: var(--ds-border-strong);
  color: var(--ds-text-primary);
}

.dock-tool-btn:active {
  transform: scale(0.97);
}

.dock-sponsor-btn {
  border-color: color-mix(in srgb, var(--about-gold) 44%, var(--ds-border-default));
  color: var(--ds-text-primary);
}

.dock-sponsor-icon {
  color: var(--about-gold);
}

.dock-sponsor-btn:hover,
.dock-sponsor-btn.is-active {
  border-color: var(--about-gold);
  background: color-mix(in srgb, var(--about-gold) 14%, var(--about-panel-elevated));
  color: var(--ds-text-primary);
}

// =============== 量化蓝图 .fnode 切角浮卡容器 ===============
.dock-popover {
  position: absolute;
  top: calc(100% + 10px);
  right: 0;
  z-index: 80;
  width: 378px;
  opacity: 0;
  transform: translate3d(0, -6px, 0) scale(0.97);
  transform-origin: top right;
  filter: drop-shadow(var(--about-shadow));
  pointer-events: none;
  transition:
    opacity 200ms var(--dock-ease),
    transform 240ms var(--dock-ease);
}

.dock-popover.is-open {
  opacity: 1;
  transform: translate3d(0, 0, 0) scale(1);
  pointer-events: auto;
}

.dock-popover-credits {
  width: 396px;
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
}

.fnode-card::after {
  inset: 1px;
  background: var(--about-panel-elevated);
}

.fn-head {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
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
}

.dp-av-lg {
  width: 40px;
  height: 40px;
  flex: none;
  overflow: hidden;
  border: 1px solid var(--ds-border-strong);
  border-radius: 50%;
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
  align-items: center;
  gap: 5px;
  color: var(--ds-text-muted);
  font-size: 10px;
}

.fn-kind b {
  color: var(--card-accent);
  font-weight: 600;
}

.dp-profile-link {
  appearance: none;
  display: inline-flex;
  align-items: center;
  gap: 3px;
  margin-left: 4px;
  padding: 0 4px;
  border: 0;
  background: transparent;
  color: var(--about-brand);
  font-family: inherit;
  font-size: 10px;
  cursor: pointer;
}

.dp-profile-link:hover {
  text-decoration: underline;
  text-underline-offset: 2px;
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
  transition: transform 320ms var(--dock-ease);
}

.fn-body {
  padding: 10px 13px 11px;
}

.fn-desc {
  margin: 0;
  color: var(--ds-text-secondary);
  font-size: 12px;
  line-height: 1.62;
}

.dp-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
  margin-top: 9px;
}

.dp-tag {
  appearance: none;
  display: inline-flex;
  height: 22px;
  align-items: center;
  padding: 0 8px;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  background: var(--about-recess);
  color: var(--ds-text-secondary);
  font-family: inherit;
  font-size: 11px;
  cursor: pointer;
  transition:
    border-color 160ms ease,
    background-color 160ms ease,
    transform 160ms var(--dock-ease);
}

.dp-tag.is-cert {
  border-color: var(--about-gold);
  color: var(--about-gold);
  font-weight: 600;
}

.dp-tag.is-career {
  border-color: var(--about-purple);
  color: var(--about-purple);
}

.dp-tag.is-eng {
  border-color: var(--about-teal);
  color: var(--about-teal);
}

.dp-tag.is-selected {
  background: color-mix(in srgb, currentColor 11%, var(--about-recess));
}

.dp-tip {
  min-height: 40px;
  margin-top: 8px;
  padding: 7px 9px;
  border-left: 2px solid var(--card-accent);
  border-radius: 2px;
  background: var(--about-recess);
  color: var(--ds-text-secondary);
  font-size: 11px;
  line-height: 1.56;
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
  padding-left: 13px;
}

.dp-hint {
  color: var(--ds-text-muted);
  font-size: 10.5px;
  white-space: nowrap;
}

.dp-action-btn {
  appearance: none;
  position: relative;
  z-index: 1;
  height: 100%;
  padding: 0 12px 0 15px;
  border: 0;
  background: transparent;
  color: var(--card-accent);
  font-family: inherit;
  font-size: 11px;
  font-weight: 600;
  white-space: nowrap;
  cursor: pointer;
  transition: color 160ms ease;
}

.dp-action-btn::before {
  content: '';
  position: absolute;
  inset: 0;
  z-index: -1;
  background: var(--about-recess);
  clip-path: polygon(6px 0, 100% 0, 100% 100%, 0 100%, 0 6px);
  transition: background-color 180ms ease;
}

.dp-action-btn:hover {
  color: var(--about-shell);
}

.dp-action-btn:hover::before {
  background: var(--card-accent);
}

// =============== 致谢频段内容 ===============
.cr-body {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.cr-group {
  display: flex;
  flex-direction: column;
}

.cr-group-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  padding-bottom: 3px;
  border-bottom: 1px solid var(--ds-border-subtle);
}

.cr-group-title {
  color: var(--ds-text-primary);
  font-size: 11px;
  font-weight: 650;
}

.cr-group-sub {
  color: var(--ds-text-muted);
  font-size: 10px;
}

.cr-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 10px;
  padding: 4px 0;
  font-size: 11.5px;
}

.cr-row-main {
  display: inline-flex;
  min-width: 0;
  align-items: center;
  gap: 6px;
}

.cr-name {
  color: var(--ds-text-primary);
  line-height: 1.45;
}

.cr-link {
  appearance: none;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--about-brand);
  font-family: inherit;
  font-size: 11.5px;
  cursor: pointer;
  transition: opacity 160ms ease;
}

.cr-link:hover {
  text-decoration: underline;
  text-underline-offset: 2px;
}

.cr-tag {
  padding: 0 5px;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  color: var(--ds-text-muted);
  font-size: 10px;
  line-height: 16px;
  white-space: nowrap;
}

.cr-role {
  flex: none;
  color: var(--ds-text-muted);
  font-size: 10.5px;
}

.cr-disclaimer {
  margin: 4px 0 0;
  padding-top: 7px;
  border-top: 1px dashed var(--ds-border-subtle);
  color: var(--ds-text-muted);
  font-size: 10.5px;
  line-height: 1.55;
}

// 动效关闭与系统减少动态兜底
.dev-dock.is-motion-off .avatar-btn,
.dev-dock.is-motion-off .dock-popover,
.dev-dock.is-motion-off .fn-meter-fill {
  transition: none;
}

@media (prefers-reduced-motion: reduce) {
  .avatar-btn,
  .dock-popover,
  .fn-meter-fill {
    transition: none;
  }
}
</style>
