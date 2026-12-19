<script setup lang="ts">
import {
  Check,
  ExternalLink,
  Heart,
  LogIn,
  ReceiptText,
  RefreshCw,
} from '@lucide/vue'
import {computed, toRef} from 'vue'
import {formatSponsorCents, useSponsorCard} from '../../../composables/system/useSponsorCard'
import {renderSponsorMarkdown} from '../../../utils/sponsor-markdown'

// =============== 星纪页赞助切角浮卡 ===============
// 说明：复用 developer-dock 统一的 10px 切角 .fnode-card 视觉语言，支持未登录态通过
//       GET /open/sponsor/catalog 自动展示服务端实时赞助档位与价格，并支持选档后无缝引导登录续接、
//       已登录态权益展示、爱发电跳链支付、回流自动刷新权益及订单号认领补救入口。
// 使用：由 components/system/about/developer-dock.vue 挂载，响应右上角「赞助」按钮开关状态。
// 边界：不在 <style scoped> 内使用 :global()；不持有账号凭据，所有外链均经父组件 open-url 交由系统浏览器打开。

interface SponsorPopoverProps {
  readonly open: boolean
  readonly animationsEnabled: boolean
}

const props = defineProps<SponsorPopoverProps>()

const emit = defineEmits<{
  (e: 'open-url', url: string): void
}>()

const {
  catalogError,
  verification,
  levels,
  hasLevelsData,
  membership,
  binding,
  loading,
  refreshing,
  loadError,
  isVerifiedAccount,
  needsPasswordChange,
  isAccountOffline,
  selectedOption,
  selectedLevel,
  selectionNotice,
  selectionNoticeTone,
  checkingOut,
  checkoutError,
  canReopenActiveCheckout,
  paymentFeedback,
  membershipUpdated,
  nextTierGapCents,
  progressMeterRatio,
  claimExpanded,
  claimOrderNo,
  claiming,
  claimError,
  claimNotice,
  claimCooldownSeconds,
  loadSponsorData,
  selectOption,
  submitCheckout,
  reopenActiveCheckout,
  submitClaim,
  toggleClaimPanel,
  openLoginDialog,
} = useSponsorCard({
  isOpen: toRef(props, 'open'),
  onOpenUrl: (url) => emit('open-url', url),
})

// =============== 展示文案派生 ===============
// 说明：将服务端状态机、绑定昵称、累计金额、游客状态与升级差额映射为紧凑准确的界面文案。
const guestPillText = computed(() => {
  if (needsPasswordChange.value) return '需改密'
  if (isAccountOffline.value) return '待验证'
  return '游客预览'
})

const membershipHeadline = computed(() => {
  const m = membership.value
  if (!m) return ''
  if (m.state === 'unlocked' && m.isActive) {
    return m.levelName || (m.level > 0 ? `赞助档位 Lv.${m.level}` : '永久赞助权益已生效')
  }
  if (m.state === 'bound_pending') {
    return '已绑定爱发电 · 当前无生效权益'
  }
  return '尚未绑定爱发电账号'
})

const membershipSubline = computed(() => {
  const m = membership.value
  if (!m) return ''
  if (m.state === 'unlocked' && m.isActive) {
    if (m.nextLevelCents !== null && nextTierGapCents.value !== null) {
      if (nextTierGapCents.value === 0) {
        return `累计金额已达下一档门槛（${formatSponsorCents(m.nextLevelCents)}），等待账本更新`
      }
      return `距下一档门槛 ${formatSponsorCents(m.nextLevelCents)} 还差 ${formatSponsorCents(nextTierGapCents.value)}`
    }
    return '永久赞助权益已生效，感谢对戴森球盒子的长期支持'
  }
  if (m.state === 'bound_pending') {
    if (m.nextLevelCents !== null && m.remainingCents > 0) {
      return `距首档门槛 ${formatSponsorCents(m.nextLevelCents)} 还差 ${formatSponsorCents(m.remainingCents)}`
    }
    return '当前账号暂未满足生效门槛，或权益状态已调整'
  }
  if (m.nextLevelCents !== null) {
    return `首档永久权益门槛 ${formatSponsorCents(m.nextLevelCents)}，赞助完成后将自动关联当前账号`
  }
  return '在爱发电完成赞助后，系统将自动关联至当前盒子账号'
})

const boundIdentityLabel = computed(() => {
  const b = binding.value
  if (!b || !b.bound) return ''
  if (b.afdianName.trim()) return `爱发电：${b.afdianName.trim()}`
  if (b.afdianUserId.trim()) return `爱发电 ID：${b.afdianUserId.trim()}`
  return '已绑定爱发电账号'
})

const checkoutButtonLabel = computed(() => {
  if (!isVerifiedAccount.value) {
    if (needsPasswordChange.value) return '前往修改密码'
    const prefix = isAccountOffline.value ? '验证账号后赞助' : '登录后赞助'
    if (selectedLevel.value) {
      return `${prefix} · ${formatSponsorCents(selectedLevel.value.minAmountCents)}`
    }
    return hasLevelsData.value
      ? (isAccountOffline.value ? '验证后自选金额赞助' : '登录后自选金额赞助')
      : (isAccountOffline.value ? '重新验证账号' : '登录账号查看方案')
  }
  if (checkingOut.value) return '正在生成链接…'
  const isReturningSponsor = Boolean(membership.value?.isActive)
  if (selectedLevel.value) {
    const price = formatSponsorCents(selectedLevel.value.minAmountCents)
    return isReturningSponsor ? `继续赞助 · ${price}` : `前往爱发电 · ${price}`
  }
  return isReturningSponsor ? '自选金额继续赞助' : '自选金额去赞助'
})

const activeErrorText = computed(() => (
  isVerifiedAccount.value ? loadError.value : catalogError.value
))

const showFooterDock = computed(() => (
  isVerifiedAccount.value ? Boolean(verification.value) : true
))

// =============== 方案说明 Markdown 渲染与外链拦截 ===============
// 说明：为每个赞助档位卡片渲染独立的 Markdown 权益正文（含中文列表分行），
//       点击正文中的安全 HTTPS 链接时交由父组件 open-url 在系统浏览器中打开，不触发卡片外层跳转。
const renderedLevelDescriptions = computed<Readonly<Record<number, string>>>(() => {
  const map: Record<number, string> = {}
  for (const tier of levels.value) {
    if (tier.description.trim()) {
      map[tier.level] = renderSponsorMarkdown(tier.description)
    }
  }
  return map
})

const customDescriptionHtml = renderSponsorMarkdown(
  '在爱发电收银台自由输入任意金额，实付金额同样按账号累计：\n\n- 灵活支持：不限固定档位金额，随心支持戴森球盒子持续研发与运维。\n- 累计达标：累计实付达到任意启用档位门槛后，自动解锁对应永久赞助权益。',
)

const handleDetailLinkClick = (event: MouseEvent | KeyboardEvent): void => {
  if (!(event.target instanceof Element)) return
  const target = event.target.closest<HTMLAnchorElement>('a[data-external-href]')
  const href = target?.dataset.externalHref
  if (!href || (event instanceof MouseEvent && event.button > 1)) return
  event.preventDefault()
  event.stopPropagation()
  emit('open-url', href)
}

const claimButtonLabel = computed(() => {
  if (claiming.value) return '核验中…'
  if (claimCooldownSeconds.value > 0) return `${claimCooldownSeconds.value}s 后重试`
  return '提交认领'
})

const handleManualRefresh = (): void => {
  if (refreshing.value || loading.value) return
  void loadSponsorData('refresh')
}
</script>

<template>
  <!-- ~ 赞助选择切角浮卡 -->
  <!-- * 说明：展示项目赞助说明、实时赞助档位、当前账号赞助权益及爱发电跳链与订单认领入口 -->
  <!-- * 交互：游客打开即自动加载实时档位并支持先选档再登录续接；已登录选档后生成爱发电跳链并唤起系统浏览器 -->
  <!-- * 依赖：依赖 useSponsorCard、SponsorService（Catalog/Verify/Checkout/Claim）与父组件 open-url 通道 -->
  <!-- * 边界：服务端未就绪或旧服不支持匿名目录时保留项目说明与登录入口；空目录或未配置爱发电时保留自选金额与清晰提示 -->
  <div
    class="sp-popover"
    :class="{ 'is-open': open, 'is-motion-off': !animationsEnabled }"
    :aria-hidden="!open"
    role="dialog"
    aria-label="项目赞助"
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
          <span class="fn-kind"><b>赞助频段</b> · 爱发电共创支持</span>
          <strong class="fn-name">支持戴森球盒子</strong>
        </div>

        <div class="sp-head-right">
          <div v-if="isVerifiedAccount && membership" class="fn-metric">
            <span class="fn-day type-mono">{{ formatSponsorCents(membership.accumulatedCents) }}</span>
            <span class="fn-date">累计实付</span>
          </div>
          <span v-else-if="!isVerifiedAccount" class="sp-guest-pill">
            {{ guestPillText }}
          </span>
          <button
            type="button"
            class="sp-icon-btn"
            :class="{ 'is-spinning': refreshing }"
            :disabled="refreshing || loading"
            :title="isVerifiedAccount ? '刷新赞助权益与目录' : '刷新赞助档位目录'"
            :aria-label="isVerifiedAccount ? '刷新赞助权益与目录' : '刷新赞助档位目录'"
            @click.stop="handleManualRefresh"
          >
            <RefreshCw :size="12" :stroke-width="1.9" />
          </button>
        </div>
      </header>

      <div class="fn-meter" aria-hidden="true">
        <div class="fn-meter-fill" :style="{ transform: `scaleX(${progressMeterRatio.toFixed(3)})` }" />
      </div>

      <div class="fn-body sp-body">
        <!-- ~ 游客 / 未验证账号精简说明条 -->
        <section v-if="!isVerifiedAccount" class="sp-guest-panel" aria-label="赞助说明">
          <div class="sp-guest-lead">
            <Heart :size="13" :stroke-width="1.9" class="sp-guest-icon" />
            <span>戴森球盒子由社区维护，实付按账号累计解锁永久权益；登录后可自动关联当前账号并跳转爱发电赞助。</span>
          </div>
        </section>

        <!-- ~ 首屏加载态 -->
        <div v-if="loading && !hasLevelsData" class="sp-state-box">
          <RefreshCw :size="14" :stroke-width="1.9" class="sp-spin-icon" />
          <span>{{ isVerifiedAccount ? '正在同步赞助方案与权益状态…' : '正在自动获取最新赞助档位…' }}</span>
        </div>

        <!-- ~ 首次拉取失败态 -->
        <div v-else-if="activeErrorText && !hasLevelsData" class="sp-error-box">
          <p class="sp-error-text">{{ activeErrorText }}</p>
          <button type="button" class="sp-secondary-btn" @click.stop="handleManualRefresh">
            重新加载
          </button>
        </div>

        <!-- ~ 主内容：已登录个人状态条 + 实时可选方案列表 -->
        <template v-else-if="hasLevelsData">
          <!-- 已登录态：个人赞助权益状态条 -->
          <section
            v-if="isVerifiedAccount && membership"
            class="sp-status-band"
            :class="{
              'is-active': membership.state === 'unlocked' && membership.isActive,
              'is-pending': membership.state === 'bound_pending',
            }"
            aria-label="当前赞助状态"
          >
            <div class="sp-status-top">
              <span class="sp-status-dot" aria-hidden="true" />
              <strong class="sp-status-title">{{ membershipHeadline }}</strong>
              <span v-if="membership.isActive && membership.isPermanent" class="sp-perm-badge">
                永久生效
              </span>
            </div>
            <p class="sp-status-sub">{{ membershipSubline }}</p>
            <div v-if="boundIdentityLabel" class="sp-status-meta">
              <span>{{ boundIdentityLabel }}</span>
            </div>
          </section>

          <!-- 刷新错误（保留已有数据时内联展示，不清空目录） -->
          <div v-if="activeErrorText" class="sp-notice is-error">
            <span>{{ activeErrorText }}</span>
          </div>

          <!-- 游客登录后方案价格变化 / 下架 / 保留核对提示 -->
          <div
            v-if="selectionNotice"
            class="sp-notice"
            :class="selectionNoticeTone === 'warning' ? 'is-warning' : 'is-info'"
          >
            <span>{{ selectionNotice }}</span>
          </div>

          <!-- 可选赞助方案列表（服务端启用档位 + 独立自选金额） -->
          <section class="sp-section" aria-label="可选赞助方案">
            <div class="sp-section-head">
              <span class="sp-section-title">选择赞助方案</span>
              <span class="sp-section-sub type-mono">
                {{ levels.length > 0 ? `${levels.length} 档可选` : '支持自选金额' }}
              </span>
            </div>

            <div class="sp-option-list" role="radiogroup" aria-label="赞助方案选项">
              <div
                v-for="tier in levels"
                :key="tier.level"
                role="radio"
                class="sp-option"
                :class="{
                  'is-selected': selectedOption === tier.level,
                  'is-current': Boolean(membership?.isActive && membership.level === tier.level),
                  'is-disabled': !tier.hasPlanId,
                }"
                :tabindex="tier.hasPlanId ? 0 : -1"
                :aria-checked="selectedOption === tier.level"
                :aria-disabled="!tier.hasPlanId"
                @click.stop="selectOption(tier.level)"
                @keydown.enter.prevent="selectOption(tier.level)"
                @keydown.space.prevent="selectOption(tier.level)"
              >
                <div class="sp-option-header">
                  <span class="sp-radio" aria-hidden="true">
                    <Check v-if="selectedOption === tier.level" :size="9" :stroke-width="2.6" />
                  </span>
                  <div class="sp-option-top">
                    <span class="sp-option-name">{{ tier.name || `赞助方案 ${tier.level}` }}</span>
                    <span
                      v-if="membership?.isActive && membership.level === tier.level"
                      class="sp-option-tag is-gold"
                    >
                      当前档位
                    </span>
                    <span v-if="!tier.hasPlanId" class="sp-option-tag">
                      暂未开放直购
                    </span>
                  </div>
                  <span class="sp-option-price type-display">
                    {{ formatSponsorCents(tier.minAmountCents) }}
                  </span>
                </div>

                <!-- 档位 Markdown 权益卡片：位于金额行下方，支持标准 Markdown 与列表分行 -->
                <div
                  v-if="renderedLevelDescriptions[tier.level]"
                  class="sp-option-card sp-md"
                  v-html="renderedLevelDescriptions[tier.level]"
                  @click="handleDetailLinkClick"
                  @auxclick.prevent="handleDetailLinkClick"
                  @keydown.enter="handleDetailLinkClick"
                />
              </div>

              <p v-if="levels.length === 0" class="sp-empty-levels">
                暂无固定方案，仍可通过下方自选金额支持项目发展。
              </p>

              <!-- 独立自选金额入口：目录为空、档位下架或希望自定义金额时均可直接发起 -->
              <div
                role="radio"
                tabindex="0"
                class="sp-option sp-option-custom"
                :class="{ 'is-selected': selectedOption === 'custom' }"
                :aria-checked="selectedOption === 'custom'"
                @click.stop="selectOption('custom')"
                @keydown.enter.prevent="selectOption('custom')"
                @keydown.space.prevent="selectOption('custom')"
              >
                <div class="sp-option-header">
                  <span class="sp-radio" aria-hidden="true">
                    <Check v-if="selectedOption === 'custom'" :size="9" :stroke-width="2.6" />
                  </span>
                  <div class="sp-option-top">
                    <span class="sp-option-name">自选金额赞助</span>
                    <span class="sp-option-tag">自由填写</span>
                  </div>
                  <span class="sp-option-price sp-option-price-custom">自定义</span>
                </div>
                <div
                  class="sp-option-card sp-md"
                  v-html="customDescriptionHtml"
                  @click="handleDetailLinkClick"
                  @auxclick.prevent="handleDetailLinkClick"
                  @keydown.enter="handleDetailLinkClick"
                />
              </div>
            </div>
          </section>

          <!-- 跳链回流提示与重开入口 -->
          <div
            v-if="isVerifiedAccount && paymentFeedback"
            class="sp-notice"
            :class="membershipUpdated ? 'is-success' : 'is-info'"
          >
            <span>{{ paymentFeedback }}</span>
            <button
              v-if="canReopenActiveCheckout && !membershipUpdated"
              type="button"
              class="sp-inline-link"
              @click.stop="reopenActiveCheckout"
            >
              重新打开付款页
            </button>
          </div>

          <!-- 建链错误提示 -->
          <div v-if="isVerifiedAccount && checkoutError" class="sp-notice is-error">
            <span>{{ checkoutError }}</span>
          </div>

          <!-- 订单号认领补救区（已登录态折叠按需展开） -->
          <section v-if="isVerifiedAccount && claimExpanded" class="sp-claim-box" aria-label="爱发电订单号认领">
            <div class="sp-claim-head">
              <span class="sp-claim-title">用爱发电订单号认领</span>
              <span class="sp-claim-hint">仅填爱发电成功订单号，勿填关联标识</span>
            </div>
            <form class="sp-claim-form" @submit.prevent="submitClaim">
              <input
                v-model="claimOrderNo"
                type="text"
                class="sp-claim-input type-mono"
                maxlength="64"
                placeholder="输入爱发电 out_trade_no 订单号"
                autocomplete="off"
                spellcheck="false"
                :disabled="claiming"
              />
              <button
                type="submit"
                class="sp-claim-submit"
                :disabled="claiming || claimCooldownSeconds > 0 || !claimOrderNo.trim()"
              >
                {{ claimButtonLabel }}
              </button>
            </form>
            <p v-if="claimError" class="sp-claim-msg is-error">{{ claimError }}</p>
            <p v-else-if="claimNotice" class="sp-claim-msg is-success">{{ claimNotice }}</p>
          </section>
        </template>
      </div>

      <!-- 底部操作舱：游客提供登录引导，已登录提供订单认领入口与爱发电跳转按钮 -->
      <footer v-if="showFooterDock" class="fn-dock">
        <div class="fn-dock-left">
          <button
            v-if="isVerifiedAccount"
            type="button"
            class="sp-dock-link"
            :class="{ 'is-active': claimExpanded }"
            @click.stop="toggleClaimPanel"
          >
            <ReceiptText :size="11" :stroke-width="1.9" />
            <span>{{ claimExpanded ? '收起订单认领' : '订单号认领' }}</span>
          </button>
          <button
            v-else
            type="button"
            class="sp-dock-link"
            @click.stop="openLoginDialog"
          >
            <LogIn :size="11" :stroke-width="1.9" />
            <span>打开账号窗口</span>
          </button>
        </div>

        <button
          type="button"
          class="dp-action-btn sp-checkout-btn"
          :disabled="isVerifiedAccount && checkingOut"
          @click.stop="submitCheckout"
        >
          <span>{{ checkoutButtonLabel }}</span>
          <ExternalLink v-if="isVerifiedAccount && !checkingOut" :size="11" :stroke-width="1.9" />
          <LogIn v-else-if="!isVerifiedAccount" :size="11" :stroke-width="1.9" />
        </button>
      </footer>
    </div>
  </div>
</template>

<style scoped lang="scss">
// =============== 切角浮卡容器（与 developer-dock 同源） ===============
.sp-popover {
  --dock-ease: cubic-bezier(0.23, 1, 0.32, 1);

  position: absolute;
  top: calc(100% + 10px);
  right: 0;
  z-index: 82;
  width: min(444px, calc(100vw - 44px));
  opacity: 0;
  visibility: hidden;
  transform: translate3d(0, -6px, 0) scale(0.97);
  transform-origin: top right;
  filter: drop-shadow(var(--about-shadow));
  pointer-events: none;
  transition:
    opacity 200ms var(--dock-ease),
    transform 240ms var(--dock-ease),
    visibility 0ms linear 240ms;
}

.sp-popover.is-open {
  opacity: 1;
  visibility: visible;
  transform: translate3d(0, 0, 0) scale(1);
  pointer-events: auto;
  transition:
    opacity 200ms var(--dock-ease),
    transform 240ms var(--dock-ease),
    visibility 0ms;
}

.fnode-card {
  --chamfer: 10px;
  --card-accent: var(--about-gold);

  position: relative;
  display: flex;
  max-height: var(--sp-max-height, calc(100vh - 122px));
  flex-direction: column;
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
  flex: none;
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

.fn-name {
  color: var(--ds-text-primary);
  font-size: 13.5px;
  font-weight: 650;
  line-height: 1.28;
}

.sp-head-right {
  display: flex;
  flex: none;
  align-items: center;
  gap: 8px;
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
  font-variant-numeric: tabular-nums;
}

.fn-date {
  color: var(--ds-text-muted);
  font-size: 10px;
}

.sp-icon-btn {
  appearance: none;
  display: grid;
  width: 24px;
  height: 24px;
  place-items: center;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  background: var(--about-recess);
  color: var(--ds-text-secondary);
  cursor: pointer;
  transition:
    border-color 160ms ease,
    color 160ms ease,
    transform 160ms var(--dock-ease);
}

.sp-icon-btn:hover:not(:disabled) {
  border-color: var(--ds-border-strong);
  color: var(--ds-text-primary);
}

.sp-icon-btn:disabled {
  opacity: 0.55;
  cursor: default;
}

.sp-icon-btn.is-spinning svg,
.sp-spin-icon {
  animation: sp-rotate 0.9s linear infinite;
}

.sp-guest-pill {
  padding: 2px 6px;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  background: var(--about-recess);
  color: var(--ds-text-muted);
  font-size: 10px;
  line-height: 1.3;
}

.fn-meter {
  position: relative;
  height: 2px;
  flex: none;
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

.sp-body {
  display: flex;
  min-height: 0;
  flex: 1;
  flex-direction: column;
  gap: 9px;
  overflow-y: auto;
  scrollbar-width: thin;
}

// =============== 游客态精简说明条 ===============
.sp-guest-panel {
  padding: 7px 9px;
  border-left: 2px solid var(--card-accent);
  border-radius: 2px;
  background: var(--about-recess);
}

.sp-guest-lead {
  display: flex;
  align-items: flex-start;
  gap: 7px;
  color: var(--ds-text-secondary);
  font-size: 11px;
  line-height: 1.54;
}

.sp-guest-icon {
  flex: none;
  margin-top: 2px;
  color: var(--card-accent);
}

.sp-secondary-btn {
  appearance: none;
  display: inline-flex;
  height: 26px;
  align-items: center;
  justify-content: center;
  padding: 0 10px;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  background: transparent;
  color: var(--ds-text-secondary);
  font-family: inherit;
  font-size: 11px;
  cursor: pointer;
  transition:
    border-color 160ms ease,
    color 160ms ease;
}

.sp-secondary-btn:hover {
  border-color: var(--ds-border-strong);
  color: var(--ds-text-primary);
}

// =============== 加载与错误占位 ===============
.sp-state-box {
  display: flex;
  min-height: 62px;
  align-items: center;
  justify-content: center;
  gap: 8px;
  color: var(--ds-text-muted);
  font-size: 11.5px;
}

.sp-error-box {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 7px;
  padding: 8px 10px;
  border-left: 2px solid var(--ds-error);
  border-radius: 2px;
  background: var(--about-recess);
}

.sp-error-text {
  margin: 0;
  color: var(--ds-text-secondary);
  font-size: 11px;
  line-height: 1.52;
}

// =============== 个人赞助权益状态条 ===============
.sp-status-band {
  display: flex;
  flex-direction: column;
  gap: 3px;
  padding: 8px 10px;
  border-left: 2px solid var(--ds-border-strong);
  border-radius: 2px;
  background: var(--about-recess);
}

.sp-status-band.is-active {
  border-left-color: var(--about-teal);
}

.sp-status-band.is-pending {
  border-left-color: var(--about-gold);
}

.sp-status-top {
  display: flex;
  align-items: center;
  gap: 6px;
}

.sp-status-dot {
  width: 6px;
  height: 6px;
  flex: none;
  border-radius: 50%;
  background: var(--ds-text-muted);
}

.sp-status-band.is-active .sp-status-dot {
  background: var(--about-teal);
}

.sp-status-band.is-pending .sp-status-dot {
  background: var(--about-gold);
}

.sp-status-title {
  color: var(--ds-text-primary);
  font-size: 11.5px;
  font-weight: 650;
}

.sp-perm-badge {
  margin-left: auto;
  padding: 0 5px;
  border: 1px solid color-mix(in srgb, var(--about-teal) 50%, transparent);
  border-radius: 2px;
  color: var(--about-teal);
  font-size: 9.5px;
  line-height: 16px;
}

.sp-status-sub {
  margin: 0;
  color: var(--ds-text-secondary);
  font-size: 10.5px;
  line-height: 1.5;
}

.sp-status-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 1px;
  color: var(--ds-text-muted);
  font-size: 10px;
}

// =============== 可选赞助方案列表 ===============
.sp-section {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.sp-section-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  padding-bottom: 3px;
  border-bottom: 1px solid var(--ds-border-subtle);
}

.sp-section-title {
  color: var(--ds-text-primary);
  font-size: 11px;
  font-weight: 650;
}

.sp-section-sub {
  color: var(--ds-text-muted);
  font-size: 10px;
}

.sp-option-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.sp-option {
  display: flex;
  width: 100%;
  flex-direction: column;
  gap: 7px;
  padding: 8px 10px;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  background: color-mix(in srgb, var(--about-recess) 52%, transparent);
  color: var(--ds-text-primary);
  font-family: inherit;
  text-align: left;
  cursor: pointer;
  outline: none;
  transition:
    border-color 160ms ease,
    background-color 160ms ease,
    transform 160ms var(--dock-ease);
}

.sp-option:focus-visible {
  outline: 2px solid var(--card-accent);
  outline-offset: 1px;
}

.sp-option:hover:not(.is-disabled) {
  border-color: var(--ds-border-strong);
  background: var(--about-recess);
}

.sp-option.is-selected {
  border-color: var(--card-accent);
  background: color-mix(in srgb, var(--card-accent) 10%, var(--about-recess));
}

.sp-option.is-disabled {
  opacity: 0.62;
  cursor: not-allowed;
}

.sp-option-header {
  display: flex;
  width: 100%;
  align-items: center;
  gap: 8px;
}

.sp-radio {
  display: grid;
  width: 14px;
  height: 14px;
  flex: none;
  place-items: center;
  border: 1px solid var(--ds-border-strong);
  border-radius: 2px;
  background: var(--about-panel-elevated);
  color: var(--about-shell);
  transition:
    border-color 160ms ease,
    background-color 160ms ease;
}

.sp-option.is-selected .sp-radio {
  border-color: var(--card-accent);
  background: var(--card-accent);
}

.sp-option-top {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px;
}

.sp-option-name {
  color: var(--ds-text-primary);
  font-size: 12px;
  font-weight: 650;
  line-height: 1.35;
}

.sp-option-tag {
  padding: 0 4px;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  color: var(--ds-text-muted);
  font-size: 9.5px;
  line-height: 15px;
  white-space: nowrap;
}

.sp-option-tag.is-gold {
  border-color: color-mix(in srgb, var(--card-accent) 55%, transparent);
  color: var(--card-accent);
}

.sp-option-price {
  flex: none;
  color: var(--card-accent);
  font-size: 13.5px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  line-height: 1.35;
  white-space: nowrap;
}

.sp-option-price-custom {
  color: var(--ds-text-secondary);
  font-size: 11px;
  font-weight: 600;
}

// =============== 每个档位金额下方的 Markdown 内容卡片 ===============
.sp-option-card {
  padding: 7px 9px;
  border-left: 2px solid color-mix(in srgb, var(--ds-border-strong) 85%, transparent);
  border-radius: 2px;
  background: color-mix(in srgb, var(--about-panel-elevated) 72%, transparent);
  overflow-wrap: anywhere;
  transition: border-color 160ms ease;
}

.sp-option.is-selected .sp-option-card {
  border-left-color: var(--card-accent);
}

// =============== 方案详情 Markdown 与列表分行排版 ===============
.sp-md {
  color: var(--ds-text-secondary);
  font-size: 11px;
  line-height: 1.58;

  :deep(> :first-child) {
    margin-top: 0;
  }

  :deep(> :last-child) {
    margin-bottom: 0;
  }

  :deep(p) {
    margin: 5px 0;
  }

  :deep(h1),
  :deep(h2),
  :deep(h3),
  :deep(h4),
  :deep(h5),
  :deep(h6) {
    margin: 8px 0 4px;
    color: var(--ds-text-primary);
    font-size: 11.5px;
    font-weight: 650;
    line-height: 1.4;
  }

  :deep(strong),
  :deep(b) {
    color: var(--ds-text-primary);
    font-weight: 600;
  }

  :deep(em),
  :deep(i) {
    font-style: italic;
  }

  :deep(ul),
  :deep(ol) {
    display: flex;
    flex-direction: column;
    gap: 5px;
    margin: 6px 0;
    padding: 0;
    list-style: none;
  }

  :deep(ul > li) {
    position: relative;
    padding: 4px 0 4px 13px;
    border-top: 1px dashed color-mix(in srgb, var(--ds-border-subtle) 78%, transparent);
    line-height: 1.55;
  }

  :deep(ul > li:first-child) {
    padding-top: 2px;
    border-top: 0;
  }

  :deep(ul > li::before) {
    content: '';
    position: absolute;
    top: 10px;
    left: 2px;
    width: 4px;
    height: 4px;
    background: var(--card-accent);
  }

  :deep(ul > li:first-child::before) {
    top: 8px;
  }

  :deep(ol) {
    counter-reset: sp-ol;
  }

  :deep(ol > li) {
    position: relative;
    padding: 4px 0 4px 20px;
    border-top: 1px dashed color-mix(in srgb, var(--ds-border-subtle) 78%, transparent);
    counter-increment: sp-ol;
    line-height: 1.55;
  }

  :deep(ol > li:first-child) {
    padding-top: 2px;
    border-top: 0;
  }

  :deep(ol > li::before) {
    content: counter(sp-ol, decimal-leading-zero);
    position: absolute;
    top: 5px;
    left: 0;
    color: var(--card-accent);
    font-family: var(--ds-font-mono);
    font-size: 9.5px;
    font-weight: 600;
  }

  :deep(ol > li:first-child::before) {
    top: 3px;
  }

  :deep(li > p) {
    margin: 2px 0;
  }

  :deep(li > ul),
  :deep(li > ol) {
    margin-top: 4px;
    padding-left: 4px;
  }

  :deep(blockquote) {
    margin: 6px 0;
    padding: 4px 8px;
    border-left: 2px solid var(--ds-border-strong);
    background: color-mix(in srgb, var(--about-panel-elevated) 55%, transparent);
    color: var(--ds-text-muted);
  }

  :deep(hr) {
    margin: 7px 0;
    border: 0;
    border-top: 1px dashed var(--ds-border-subtle);
  }

  :deep(code) {
    padding: 1px 4px;
    border-radius: 2px;
    background: var(--about-panel-elevated);
    color: var(--ds-text-primary);
    font-family: var(--ds-font-mono);
    font-size: 10px;
  }

  :deep(pre) {
    margin: 6px 0;
    padding: 7px 9px;
    overflow-x: auto;
    border: 1px solid var(--ds-border-subtle);
    border-radius: 2px;
    background: var(--about-panel-elevated);
  }

  :deep(pre code) {
    padding: 0;
    background: transparent;
  }

  :deep(table) {
    width: 100%;
    margin: 6px 0;
    border-collapse: collapse;
    font-size: 10.5px;
  }

  :deep(th),
  :deep(td) {
    padding: 4px 6px;
    border: 1px solid var(--ds-border-subtle);
    text-align: left;
  }

  :deep(th) {
    background: var(--about-panel-elevated);
    color: var(--ds-text-primary);
    font-weight: 600;
  }

  :deep(a[data-external-href]) {
    color: var(--card-accent);
    text-decoration: underline;
    text-underline-offset: 2px;
    cursor: pointer;
  }

  :deep(a[data-external-href]:focus-visible) {
    outline: 2px solid var(--card-accent);
    outline-offset: 2px;
  }
}

.sp-empty-levels {
  margin: 0;
  padding: 5px 8px;
  border: 1px dashed var(--ds-border-subtle);
  border-radius: 2px;
  color: var(--ds-text-muted);
  font-size: 10.5px;
  line-height: 1.5;
}

// =============== 内联状态提示与重开入口 ===============
.sp-notice {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  padding: 6px 8px;
  border-left: 2px solid var(--card-accent);
  border-radius: 2px;
  background: var(--about-recess);
  color: var(--ds-text-secondary);
  font-size: 10.5px;
  line-height: 1.5;
}

.sp-notice.is-warning {
  border-left-color: var(--ds-warning);
  color: var(--ds-text-primary);
}

.sp-notice.is-success {
  border-left-color: var(--about-teal);
  color: var(--ds-text-primary);
}

.sp-notice.is-error {
  border-left-color: var(--ds-error);
  color: var(--ds-error);
}

.sp-inline-link {
  appearance: none;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--card-accent);
  font-family: inherit;
  font-size: 10.5px;
  font-weight: 600;
  white-space: nowrap;
  cursor: pointer;
}

.sp-inline-link:hover {
  text-decoration: underline;
  text-underline-offset: 2px;
}

// =============== 订单号认领抽屉 ===============
.sp-claim-box {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 8px 9px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 2px;
  background: var(--about-recess);
}

.sp-claim-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 6px;
}

.sp-claim-title {
  color: var(--ds-text-primary);
  font-size: 11px;
  font-weight: 600;
}

.sp-claim-hint {
  color: var(--ds-text-muted);
  font-size: 9.5px;
}

.sp-claim-form {
  display: flex;
  gap: 6px;
}

.sp-claim-input {
  min-width: 0;
  height: 26px;
  flex: 1;
  padding: 0 8px;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  background: var(--about-panel-elevated);
  color: var(--ds-text-primary);
  font-size: 11px;
  outline: none;
  transition: border-color 160ms ease;
}

.sp-claim-input:focus {
  border-color: var(--card-accent);
}

.sp-claim-submit {
  appearance: none;
  height: 26px;
  flex: none;
  padding: 0 10px;
  border: 1px solid var(--ds-border-strong);
  border-radius: 2px;
  background: var(--about-panel-elevated);
  color: var(--ds-text-primary);
  font-family: inherit;
  font-size: 11px;
  font-weight: 600;
  white-space: nowrap;
  cursor: pointer;
  transition:
    border-color 160ms ease,
    background-color 160ms ease,
    color 160ms ease;
}

.sp-claim-submit:hover:not(:disabled) {
  border-color: var(--card-accent);
  color: var(--card-accent);
}

.sp-claim-submit:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.sp-claim-msg {
  margin: 0;
  font-size: 10.5px;
  line-height: 1.48;
}

.sp-claim-msg.is-error {
  color: var(--ds-error);
}

.sp-claim-msg.is-success {
  color: var(--about-teal);
}

// =============== 底部操作舱 ===============
.fn-dock {
  display: flex;
  height: 32px;
  flex: none;
  align-items: stretch;
  justify-content: space-between;
  border-top: 1px solid var(--ds-border-subtle);
}

.fn-dock-left {
  display: flex;
  min-width: 0;
  flex: 1;
  align-items: center;
  padding-left: 11px;
}

.sp-dock-link {
  appearance: none;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 4px;
  border: 0;
  background: transparent;
  color: var(--ds-text-muted);
  font-family: inherit;
  font-size: 10.5px;
  white-space: nowrap;
  cursor: pointer;
  transition: color 160ms ease;
}

.sp-dock-link:hover,
.sp-dock-link.is-active {
  color: var(--ds-text-primary);
}

.dp-action-btn {
  appearance: none;
  position: relative;
  z-index: 1;
  display: inline-flex;
  height: 100%;
  align-items: center;
  gap: 5px;
  padding: 0 13px 0 16px;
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

.dp-action-btn:hover:not(:disabled) {
  color: var(--about-shell);
}

.dp-action-btn:hover:not(:disabled)::before {
  background: var(--card-accent);
}

.dp-action-btn:disabled {
  opacity: 0.55;
  cursor: default;
}

@keyframes sp-rotate {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}

.sp-popover.is-motion-off,
.sp-popover.is-motion-off .fn-meter-fill {
  transition: none;
}

@media (prefers-reduced-motion: reduce) {
  .sp-popover,
  .fn-meter-fill {
    transition: none;
  }

  .sp-icon-btn.is-spinning svg,
  .sp-spin-icon {
    animation: none;
  }
}
</style>
