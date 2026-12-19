<script setup lang="ts">
import {
  Check,
  Eye,
  EyeOff,
  Heart,
  LogIn,
  RefreshCw,
  ShieldCheck,
  UserRound,
} from '@lucide/vue'
import {computed} from 'vue'
import {
  MAX_ACK_DISPLAY_NAME_RUNES,
  MAX_ACK_MESSAGE_RUNES,
} from '../../../composables/system/useCreditsPage'
import type {
  SponsorAcknowledgmentVisibility,
  SponsorMyAcknowledgment,
} from '../../../types/sponsor'

// =============== 致谢页 · 我的致谢设置切角浮卡 ===============
// 说明：复用星纪页赞助浮卡同源的 10px 切角 .fnode-card 几何语言，将个人致谢上榜意愿、
//       公开署名（≤24 字符）与高档位星际寄语（≤80 字符）收敛为右上角按需展开的操作浮层，
//       释放全幅视口给横向致谢展墙本身。
// 使用：由 pages/system/credits.vue 锚定在右上角「我的致谢」按钮下方，与 SponsorPopover 互斥展开。
// 边界：不直接发起网络请求，全部读写经父页面 useCreditsPage 编排；携带 data-wall-vertical-scroll
//       防止滚轮被横向展墙劫持；不渲染任何用户输入的 HTML。

interface MyAcknowledgmentPopoverProps {
  readonly open: boolean
  readonly animationsEnabled: boolean
  readonly isVerifiedAccount: boolean
  readonly needsPasswordChange: boolean
  readonly isAccountOffline: boolean
  readonly settings: SponsorMyAcknowledgment | null
  readonly loading: boolean
  readonly saving: boolean
  readonly errorMessage: string
  readonly saveFeedback: string
  readonly draftVisibility: SponsorAcknowledgmentVisibility
  readonly draftDisplayName: string
  readonly draftMessage: string
  readonly displayNameRunes: number
  readonly messageRunes: number
  readonly localValidationError: string
  readonly hasPendingDraftChange: boolean
}

const props = defineProps<MyAcknowledgmentPopoverProps>()

const emit = defineEmits<{
  (e: 'update:draftVisibility', value: SponsorAcknowledgmentVisibility): void
  (e: 'update:draftDisplayName', value: string): void
  (e: 'update:draftMessage', value: string): void
  (e: 'save', overrideVisibility?: SponsorAcknowledgmentVisibility): void
  (e: 'refresh'): void
  (e: 'login'): void
  (e: 'retry-verify'): void
  (e: 'open-sponsor'): void
}>()

interface VisibilityOption {
  readonly value: SponsorAcknowledgmentVisibility
  readonly label: string
  readonly hint: string
}

const visibilityOptions: readonly VisibilityOption[] = [
  {value: 'hidden', label: '隐私隐藏', hint: '不公开展示'},
  {value: 'anonymous', label: '匿名致谢', hint: '以匿名呈现'},
  {value: 'named', label: '署名致谢', hint: '展示公开署名'},
]

const statusBadge = computed<{readonly label: string; readonly tone: 'active' | 'neutral' | 'warn'}>(() => {
  if (!props.isVerifiedAccount) {
    if (props.needsPasswordChange) return {label: '需改密', tone: 'warn'}
    if (props.isAccountOffline) return {label: '待验证', tone: 'warn'}
    return {label: '未登录', tone: 'neutral'}
  }
  const s = props.settings
  if (!s) return {label: '同步中', tone: 'neutral'}
  if (!s.eligible) return {label: '未解锁权益', tone: 'neutral'}
  if (s.visibility === 'named' && s.listed) return {label: '已署名上榜', tone: 'active'}
  if (s.visibility === 'anonymous' && s.listed) return {label: '已匿名上榜', tone: 'active'}
  return {label: '当前隐藏', tone: 'neutral'}
})

const canSubmitForm = computed(() => {
  if (!props.isVerifiedAccount || !props.settings?.eligible || props.saving) return false
  if (!props.hasPendingDraftChange) return false
  if (props.draftVisibility === 'named' && Boolean(props.localValidationError)) return false
  return true
})

const displayNameOverLimit = computed(() => (
  props.displayNameRunes > MAX_ACK_DISPLAY_NAME_RUNES
))

const messageOverLimit = computed(() => (
  props.messageRunes > MAX_ACK_MESSAGE_RUNES
))

const handleDisplayNameInput = (event: Event): void => {
  const target = event.target as HTMLInputElement | null
  if (!target) return
  emit('update:draftDisplayName', target.value.replace(/[\r\n]+/g, ' '))
}

const handleMessageInput = (event: Event): void => {
  const target = event.target as HTMLInputElement | null
  if (!target) return
  emit('update:draftMessage', target.value.replace(/[\r\n]+/g, ' '))
}

const handleGuestAction = (): void => {
  if (props.isAccountOffline) {
    emit('retry-verify')
    return
  }
  emit('login')
}

const handleFormSubmit = (): void => {
  if (!canSubmitForm.value) return
  emit('save')
}
</script>

<template>
  <!-- ~ 我的致谢设置切角浮卡 -->
  <!-- * 说明：提供隐私优先的个人公开上榜意愿管理（隐藏/匿名/署名）与高档位星际寄语编辑 -->
  <!-- * 交互：未登录时引导打开账号窗口；已登录赞助者切换模式并提交后立即同步刷新公开致谢墙 -->
  <!-- * 依赖：父组件传入 useCreditsPage 状态与事件；共用 pages/system/credits.vue 局部主题变量 -->
  <!-- * 边界：星际寄语输入框严格以 settings.canSetMessage 为门控；外层标注 data-wall-vertical-scroll 隔离滚轮 -->
  <div
    class="ack-popover"
    :class="{ 'is-open': open, 'is-motion-off': !animationsEnabled }"
    :aria-hidden="!open"
    role="dialog"
    aria-label="我的致谢设置"
    data-wall-vertical-scroll
  >
    <div class="fnode-card">
      <header class="fn-head">
        <div class="fn-titles">
          <strong class="fn-name">我的致谢设置</strong>
        </div>

        <div class="ack-head-right">
          <span class="ack-status-pill" :class="`is-${statusBadge.tone}`">
            <span v-if="statusBadge.tone === 'active'" class="ack-status-dot" aria-hidden="true" />
            <span>{{ statusBadge.label }}</span>
          </span>
          <button
            v-if="isVerifiedAccount"
            type="button"
            class="ack-icon-btn"
            :class="{ 'is-spinning': loading }"
            :disabled="loading || saving"
            title="刷新我的致谢状态"
            aria-label="刷新我的致谢状态"
            @click.stop="emit('refresh')"
          >
            <RefreshCw :size="12" :stroke-width="1.9" />
          </button>
        </div>
      </header>

      <div class="fn-divider" aria-hidden="true" />

      <div class="ack-body">
        <!-- ~ 未登录 / 未验证账号引导 -->
        <section v-if="!isVerifiedAccount" class="ack-state-panel" aria-label="登录引导">
          <div class="ack-privacy-note">
            <ShieldCheck :size="14" :stroke-width="1.9" class="ack-note-icon" />
            <p class="ack-note-text">
              赞助者默认不公开展示。
              <template v-if="needsPasswordChange">
                当前账号需先完成密码修改，再管理公开署名与寄语。
              </template>
              <template v-else-if="isAccountOffline">
                当前登录态尚未验证，重新验证后即可选择署名、匿名上榜或撤回。
              </template>
              <template v-else>
                登录后可选择署名、匿名上榜，或随时撤回展示。
              </template>
            </p>
          </div>
        </section>

        <!-- ~ 首次加载状态 -->
        <div v-else-if="loading && !settings" class="ack-loading-box">
          <RefreshCw :size="14" :stroke-width="1.9" class="ack-spin-icon" />
          <span>正在同步我的致谢展示状态…</span>
        </div>

        <!-- ~ 读取失败状态 -->
        <div v-else-if="errorMessage && !settings" class="ack-callout is-error">
          <p class="ack-callout-text">{{ errorMessage }}</p>
          <button type="button" class="ack-inline-btn" @click.stop="emit('refresh')">
            重新加载
          </button>
        </div>

        <!-- ~ 已验证账号 · 未解锁赞助权益 -->
        <section v-else-if="settings && !settings.eligible" class="ack-state-panel" aria-label="未解锁赞助权益">
          <div class="ack-privacy-note">
            <Heart :size="14" :stroke-width="1.9" class="ack-note-icon is-gold" />
            <p class="ack-note-text">
              当前账号尚未解锁生效中的永久赞助档位。完成任意启用档位赞助并自动关联账号后，即可在此开启署名或匿名上榜。
            </p>
          </div>

          <div v-if="settings.visibility !== 'hidden'" class="ack-callout">
            <p class="ack-callout-text">
              检测到历史公开偏好记录，如需彻底清空可一键撤回为隐藏状态。
            </p>
            <button
              type="button"
              class="ack-inline-btn"
              :disabled="saving"
              @click.stop="emit('save', 'hidden')"
            >
              {{ saving ? '处理中…' : '清除原展示设置' }}
            </button>
          </div>

          <p v-if="errorMessage" class="ack-feedback is-error">{{ errorMessage }}</p>
          <p v-else-if="saveFeedback" class="ack-feedback is-success">{{ saveFeedback }}</p>
        </section>

        <!-- ~ 已验证账号 · 已具备赞助上榜资格 -->
        <form v-else-if="settings && settings.eligible" class="ack-form" @submit.prevent="handleFormSubmit">
          <div class="ack-field">
            <span class="ack-label">公开展示方式</span>
            <div class="ack-mode-grid" role="radiogroup" aria-label="公开展示方式">
              <button
                v-for="opt in visibilityOptions"
                :key="opt.value"
                type="button"
                role="radio"
                class="ack-mode-btn"
                :class="{ 'is-selected': draftVisibility === opt.value }"
                :aria-checked="draftVisibility === opt.value"
                :disabled="saving"
                @click.stop="emit('update:draftVisibility', opt.value)"
              >
                <span class="ack-mode-top">
                  <EyeOff v-if="opt.value === 'hidden'" :size="12" :stroke-width="1.9" />
                  <UserRound v-else-if="opt.value === 'anonymous'" :size="12" :stroke-width="1.9" />
                  <Eye v-else :size="12" :stroke-width="1.9" />
                  <span class="ack-mode-label">{{ opt.label }}</span>
                </span>
                <span class="ack-mode-hint">{{ opt.hint }}</span>
              </button>
            </div>
          </div>

          <!-- 署名模式输入区 -->
          <template v-if="draftVisibility === 'named'">
            <div class="ack-field">
              <div class="ack-label-row">
                <label class="ack-label" for="ack-display-name">公开署名</label>
                <span class="ack-counter type-mono" :class="{ 'is-over': displayNameOverLimit }">
                  {{ displayNameRunes }} / {{ MAX_ACK_DISPLAY_NAME_RUNES }}
                </span>
              </div>
              <input
                id="ack-display-name"
                type="text"
                class="ack-input"
                :value="draftDisplayName"
                placeholder="留空时默认展示当前账号昵称"
                autocomplete="off"
                :disabled="saving"
                @input="handleDisplayNameInput"
              />
              <span class="ack-hint">仅支持单行纯文本，保存后实时更新至对应赞助档位墙。</span>
            </div>

            <div v-if="settings.canSetMessage" class="ack-field">
              <div class="ack-label-row">
                <label class="ack-label" for="ack-message">自定义寄语</label>
                <span class="ack-counter type-mono" :class="{ 'is-over': messageOverLimit }">
                  {{ messageRunes }} / {{ MAX_ACK_MESSAGE_RUNES }}
                </span>
              </div>
              <input
                id="ack-message"
                type="text"
                class="ack-input"
                :value="draftMessage"
                placeholder="写一句寄语（选填，最多 80 字）"
                autocomplete="off"
                :disabled="saving"
                @input="handleMessageInput"
              />
              <span class="ack-hint">当前档位支持填写寄语，保存后将随署名一同展示。</span>
            </div>

            <div v-else class="ack-tier-tip">
              <span>更高档位支持在署名下方附带自定义寄语。</span>
              <button type="button" class="ack-text-link" @click.stop="emit('open-sponsor')">
                了解档位
              </button>
            </div>
          </template>

          <p v-else-if="draftVisibility === 'anonymous'" class="ack-mode-summary">
            在对应档位中显示为「匿名赞助者」，不公开账号昵称与寄语。
          </p>

          <p v-else class="ack-mode-summary">
            不会在公开致谢名单中显示，随时可重新开启。
          </p>

          <p v-if="localValidationError" class="ack-feedback is-error">{{ localValidationError }}</p>
          <p v-else-if="errorMessage" class="ack-feedback is-error">{{ errorMessage }}</p>
          <p v-else-if="saveFeedback" class="ack-feedback is-success">{{ saveFeedback }}</p>
        </form>
      </div>

      <!-- 底部操作舱 -->
      <footer class="fn-dock">
        <div class="fn-dock-left">
          <button
            v-if="isVerifiedAccount && settings?.eligible && settings.listed"
            type="button"
            class="ack-dock-link"
            :disabled="saving"
            @click.stop="emit('save', 'hidden')"
          >
            <EyeOff :size="11" :stroke-width="1.9" />
            <span>撤回公开展示</span>
          </button>
          <button
            v-else
            type="button"
            class="ack-dock-link"
            @click.stop="emit('open-sponsor')"
          >
            <Heart :size="11" :stroke-width="1.9" />
            <span>查看赞助方案</span>
          </button>
        </div>

        <button
          v-if="!isVerifiedAccount"
          type="button"
          class="dp-action-btn"
          @click.stop="handleGuestAction"
        >
          <span>
            {{
              needsPasswordChange
                ? '前往修改密码'
                : isAccountOffline
                  ? '重新验证账号'
                  : '登录管理致谢'
            }}
          </span>
          <LogIn :size="11" :stroke-width="1.9" />
        </button>

        <button
          v-else-if="settings && !settings.eligible"
          type="button"
          class="dp-action-btn is-gold"
          @click.stop="emit('open-sponsor')"
        >
          <span>前往赞助支持</span>
          <Heart :size="11" :stroke-width="1.9" />
        </button>

        <button
          v-else-if="settings && settings.eligible"
          type="button"
          class="dp-action-btn"
          :disabled="!canSubmitForm"
          @click.stop="handleFormSubmit"
        >
          <span>{{ saving ? '正在保存…' : '保存展示设置' }}</span>
          <Check v-if="!saving" :size="11" :stroke-width="2.1" />
        </button>
      </footer>
    </div>
  </div>
</template>

<style scoped lang="scss">
// =============== 切角浮卡容器（与 SponsorPopover 同源几何） ===============
.ack-popover {
  --dock-ease: cubic-bezier(0.23, 1, 0.32, 1);
  --card-accent: var(--about-teal);

  position: absolute;
  top: calc(100% + 10px);
  right: 0;
  z-index: 84;
  width: min(408px, calc(100vw - 44px));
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

.ack-popover.is-open {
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

  position: relative;
  display: flex;
  max-height: var(--ack-max-height, calc(100vh - 122px));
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
  background: var(--ds-border-strong);
}

.fnode-card::after {
  inset: 1px;
  background: var(--about-panel-elevated);
}

// =============== 抬头区 ===============
.fn-head {
  display: flex;
  flex: none;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 12px 14px 10px;
}

.fn-titles {
  display: flex;
  min-width: 0;
  align-items: center;
}

.fn-name {
  color: var(--ds-text-primary);
  font-size: 13.5px;
  font-weight: 650;
  line-height: 1.25;
}

.ack-head-right {
  display: flex;
  flex: none;
  align-items: center;
  gap: 7px;
}

.ack-status-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 2px 7px;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  background: var(--about-recess);
  color: var(--ds-text-muted);
  font-size: 10.5px;
  line-height: 1.3;
}

.ack-status-pill.is-active {
  border-color: color-mix(in srgb, var(--about-teal) 48%, var(--ds-border-default));
  color: var(--about-teal);
}

.ack-status-pill.is-warn {
  border-color: var(--ds-warning-border);
  color: var(--ds-warning);
}

.ack-status-dot {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--about-teal);
}

.ack-icon-btn {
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
    color 160ms ease;
}

.ack-icon-btn:hover:not(:disabled) {
  border-color: var(--ds-border-strong);
  color: var(--ds-text-primary);
}

.ack-icon-btn:disabled {
  opacity: 0.5;
  cursor: default;
}

.ack-icon-btn.is-spinning svg,
.ack-spin-icon {
  animation: ack-rotate 0.9s linear infinite;
}

.fn-divider {
  height: 1px;
  flex: none;
  margin: 0 1px;
  background: var(--ds-border-subtle);
}

// =============== 内容区 ===============
.ack-body {
  display: flex;
  min-height: 0;
  flex: 1;
  flex-direction: column;
  gap: 12px;
  padding: 12px 14px 13px;
  overflow-y: auto;
  scrollbar-width: thin;
}

.ack-state-panel {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.ack-privacy-note {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  padding: 10px 11px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 3px;
  background: var(--about-recess);
}

.ack-note-icon {
  flex: none;
  margin-top: 2px;
  color: var(--about-teal);
}

.ack-note-icon.is-gold {
  color: var(--about-gold);
}

.ack-note-text {
  margin: 0;
  color: var(--ds-text-secondary);
  font-size: 11.5px;
  line-height: 1.62;
}

.ack-loading-box {
  display: flex;
  min-height: 68px;
  align-items: center;
  justify-content: center;
  gap: 8px;
  color: var(--ds-text-muted);
  font-size: 11.5px;
}

.ack-callout {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 8px;
  padding: 9px 11px;
  border: 1px solid var(--ds-border-default);
  border-radius: 3px;
  background: var(--about-recess);
}

.ack-callout.is-error {
  border-color: var(--ds-error-border);
}

.ack-callout-text {
  margin: 0;
  color: var(--ds-text-secondary);
  font-size: 11px;
  line-height: 1.55;
}

.ack-inline-btn {
  appearance: none;
  display: inline-flex;
  height: 26px;
  align-items: center;
  justify-content: center;
  padding: 0 10px;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  background: var(--about-panel-elevated);
  color: var(--ds-text-primary);
  font-family: inherit;
  font-size: 11px;
  font-weight: 500;
  cursor: pointer;
  transition: border-color 160ms ease;
}

.ack-inline-btn:hover:not(:disabled) {
  border-color: var(--ds-border-strong);
}

.ack-inline-btn:disabled {
  opacity: 0.55;
  cursor: default;
}

// =============== 展示意愿表单 ===============
.ack-form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.ack-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.ack-label-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}

.ack-label {
  color: var(--ds-text-primary);
  font-size: 11.5px;
  font-weight: 600;
}

.ack-counter {
  color: var(--ds-text-muted);
  font-size: 10.5px;
  font-variant-numeric: tabular-nums;
}

.ack-counter.is-over {
  color: var(--ds-error);
  font-weight: 600;
}

.ack-mode-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 7px;
}

.ack-mode-btn {
  appearance: none;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 3px;
  padding: 8px 9px;
  border: 1px solid var(--ds-border-default);
  border-radius: 3px;
  background: var(--about-recess);
  color: var(--ds-text-secondary);
  font-family: inherit;
  text-align: left;
  cursor: pointer;
  transition:
    border-color 160ms ease,
    background-color 160ms ease,
    color 160ms ease;
}

.ack-mode-btn:hover:not(:disabled) {
  border-color: var(--ds-border-strong);
  color: var(--ds-text-primary);
}

.ack-mode-btn.is-selected {
  border-color: var(--card-accent);
  background: color-mix(in srgb, var(--card-accent) 12%, var(--about-recess));
  color: var(--ds-text-primary);
}

.ack-mode-btn.is-selected .ack-mode-top svg {
  color: var(--card-accent);
}

.ack-mode-top {
  display: flex;
  align-items: center;
  gap: 5px;
}

.ack-mode-label {
  font-size: 11.5px;
  font-weight: 600;
}

.ack-mode-hint {
  color: var(--ds-text-muted);
  font-size: 10px;
  line-height: 1.35;
}

.ack-input {
  width: 100%;
  height: 32px;
  padding: 0 10px;
  border: 1px solid var(--ds-border-default);
  border-radius: 3px;
  background: var(--about-recess);
  color: var(--ds-text-primary);
  font-family: inherit;
  font-size: 12px;
  outline: none;
  transition: border-color 160ms ease;
}

.ack-input:focus {
  border-color: var(--card-accent);
}

.ack-input:disabled {
  opacity: 0.6;
}

.ack-hint {
  color: var(--ds-text-muted);
  font-size: 10.5px;
  line-height: 1.48;
}

.ack-tier-tip {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 7px 10px;
  border: 1px dashed var(--ds-border-default);
  border-radius: 3px;
  color: var(--ds-text-muted);
  font-size: 11px;
}

.ack-text-link {
  appearance: none;
  flex: none;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--about-gold);
  font-family: inherit;
  font-size: 11px;
  font-weight: 600;
  cursor: pointer;
}

.ack-text-link:hover {
  text-decoration: underline;
  text-underline-offset: 2px;
}

.ack-mode-summary {
  margin: 0;
  padding: 8px 10px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 3px;
  background: var(--about-recess);
  color: var(--ds-text-secondary);
  font-size: 11px;
  line-height: 1.56;
}

.ack-feedback {
  margin: 0;
  font-size: 11px;
  line-height: 1.5;
}

.ack-feedback.is-error {
  color: var(--ds-error);
}

.ack-feedback.is-success {
  color: var(--about-teal);
}

// =============== 底部操作舱 ===============
.fn-dock {
  display: flex;
  height: 34px;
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
  padding-left: 12px;
}

.ack-dock-link {
  appearance: none;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 2px 4px;
  border: 0;
  background: transparent;
  color: var(--ds-text-muted);
  font-family: inherit;
  font-size: 11px;
  white-space: nowrap;
  cursor: pointer;
  transition: color 160ms ease;
}

.ack-dock-link:hover:not(:disabled) {
  color: var(--ds-text-primary);
}

.ack-dock-link:disabled {
  opacity: 0.5;
  cursor: default;
}

.dp-action-btn {
  appearance: none;
  position: relative;
  z-index: 1;
  display: inline-flex;
  height: 100%;
  align-items: center;
  gap: 5px;
  padding: 0 14px 0 17px;
  border: 0;
  background: transparent;
  color: var(--card-accent);
  font-family: inherit;
  font-size: 11.5px;
  font-weight: 600;
  white-space: nowrap;
  cursor: pointer;
  transition: color 160ms ease;
}

.dp-action-btn.is-gold {
  color: var(--about-gold);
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

.dp-action-btn.is-gold:hover:not(:disabled)::before {
  background: var(--about-gold);
}

.dp-action-btn:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

@keyframes ack-rotate {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}

.ack-popover.is-motion-off {
  transition: none;
}

@media (prefers-reduced-motion: reduce) {
  .ack-popover {
    transition: none;
  }

  .ack-icon-btn.is-spinning svg,
  .ack-spin-icon {
    animation: none;
  }
}
</style>
