<script setup lang="ts">
import {
  AlertCircle,
  AlertTriangle,
  Ban,
  Clock,
  EyeOff,
  History,
  MessageSquareOff,
  ShieldAlert,
  ShieldCheck,
  Undo2,
} from '@lucide/vue'
import {useMessage} from 'naive-ui'
import {computed, ref, watch} from 'vue'
import {useForumModeration} from '../../composables/forum/useForumModeration'
import {MUTE_DURATION_PRESETS} from '../../types/cocreator'
import {formatGovernanceDateTime, formatMuteDeadline} from '../../utils/forum-moderation'

// =============== 论坛内容与账号治理弹窗 ===============
// 说明：统一承接内容治理（隐藏帖子、隐藏回复、版务撤回回复）与账号治理（禁言、解除禁言、高危封禁、解除封禁）。
// 交互：打开账号治理时自动加载目标用户实时治理状态与最近治理历史；必填 2–200 字原因；封禁账号强制二次勾选高危确认。
// 边界：是否显示触发入口由调用方依据服务端下发的 governanceCapabilities / governanceTarget 决定；服务端仍做最终多角色 Casbin 与防越权校验。

export type GovernanceModalIntent =
  | {readonly kind: 'hide-post'; readonly postId: number; readonly title: string}
  | {readonly kind: 'hide-reply'; readonly postId: number; readonly replyId: number; readonly authorName: string; readonly excerpt?: string}
  | {readonly kind: 'withdraw-reply'; readonly postId: number; readonly replyId: number; readonly authorName: string; readonly excerpt?: string; readonly subReplyCount?: number}
  | {readonly kind: 'mute'; readonly userId: number; readonly nickName: string}
  | {readonly kind: 'unmute'; readonly userId: number; readonly nickName: string}
  | {readonly kind: 'ban'; readonly userId: number; readonly nickName: string}
  | {readonly kind: 'unban'; readonly userId: number; readonly nickName: string}

const props = defineProps<{
  readonly show: boolean
  readonly intent: GovernanceModalIntent | null
}>()

const emit = defineEmits<{
  (event: 'update:show', value: boolean): void
  (event: 'done', intent: GovernanceModalIntent): void
}>()

const message = useMessage()

const isUserIntent = computed(() => {
  const kind = props.intent?.kind
  return kind === 'mute' || kind === 'unmute' || kind === 'ban' || kind === 'unban'
})

const targetUserId = computed<number | undefined>(() => {
  const current = props.intent
  if (!props.show || !current) return undefined
  if (current.kind === 'mute' || current.kind === 'unmute' || current.kind === 'ban' || current.kind === 'unban') {
    return current.userId
  }
  return undefined
})

const moderation = useForumModeration(() => targetUserId.value)
const {status, statusLoading, statusError, statusUnsupported, loading} = moderation

// =============== 表单状态与快捷理由 ===============
const reason = ref('')
const durationSeconds = ref<number>(86400)
const banConfirmed = ref(false)
const submitError = ref('')

watch(() => [props.show, props.intent] as const, ([open]) => {
  if (!open) return
  reason.value = ''
  durationSeconds.value = 86400
  banConfirmed.value = false
  submitError.value = ''
})

const reasonLength = computed(() => Array.from(reason.value.trim()).length)
const reasonValid = computed(() => reasonLength.value >= 2 && reasonLength.value <= 200)

const presetReasons = computed<readonly string[]>(() => {
  switch (props.intent?.kind) {
    case 'hide-post':
      return ['内容违反社区规范或包含不当言论', '广告引流、重复灌水或与板块无关', '包含失效/恶意资源或侵犯他人原创权益']
    case 'hide-reply':
      return ['回复包含人身攻击、引战或不当内容', '无意义刷屏或广告引流', '泄露隐私或违规外链']
    case 'withdraw-reply':
      return ['回复包含违规言论，已版务撤回并清理互动通知', '恶意刷屏、引战或骚扰他人', '发布违规链接或无关广告内容']
    case 'mute':
      return ['多次发布违规或引战言论，予以限时禁言警示', '恶意刷屏灌水干扰社区正常讨论', '严重违反社区行为准则']
    case 'unmute':
      return ['已完成核实，提前解除禁言限制', '误判申诉通过，恢复社区发言权限']
    case 'ban':
      return ['严重违反社区安全与行为准则，予以封禁处理', '多次恶意违规且经警示无效', '发布恶意程序或严重破坏联机与社区秩序']
    case 'unban':
      return ['申诉核验通过，解除账号封禁状态', '误封核实完毕，恢复正常账号权限']
    default:
      return []
  }
})

const modalTitle = computed(() => {
  switch (props.intent?.kind) {
    case 'hide-post':
      return '隐藏帖子'
    case 'hide-reply':
      return '隐藏回复'
    case 'withdraw-reply':
      return '版务撤回回复'
    case 'mute':
      return '禁言社区用户'
    case 'unmute':
      return '解除用户禁言'
    case 'ban':
      return '封禁用户账号'
    case 'unban':
      return '解除账号封禁'
    default:
      return '社区治理操作'
  }
})

const confirmText = computed(() => {
  switch (props.intent?.kind) {
    case 'hide-post':
      return '确认隐藏帖子'
    case 'hide-reply':
      return '确认隐藏回复'
    case 'withdraw-reply':
      return '确认版务撤回'
    case 'mute':
      return durationSeconds.value === 0 ? '确认永久禁言' : '确认执行禁言'
    case 'unmute':
      return '确认解除禁言'
    case 'ban':
      return '确认封禁账号'
    case 'unban':
      return '确认解除封禁'
    default:
      return '确认提交'
  }
})

const isDangerAction = computed(() => (
  props.intent?.kind === 'hide-post'
  || props.intent?.kind === 'hide-reply'
  || props.intent?.kind === 'withdraw-reply'
  || props.intent?.kind === 'ban'
))

const isWarningAction = computed(() => props.intent?.kind === 'mute')

const canSubmit = computed(() => {
  if (!props.intent || loading.value || !reasonValid.value) return false
  if (props.intent.kind === 'ban' && !banConfirmed.value) return false
  return true
})

// 说明：把服务端治理动作映射为弹窗历史记录的展示文案，未知动作保留原值。
function formatGovernanceActionLabel(action: string): string {
  switch (action) {
    case 'mute':
      return '禁言'
    case 'unmute':
      return '解除禁言'
    case 'ban':
      return '封禁账号'
    case 'unban':
      return '解除封禁'
    default:
      return action || '治理记录'
  }
}

async function handleSubmit(): Promise<void> {
  const current = props.intent
  if (!current || !canSubmit.value) return
  const cleanReason = reason.value.trim()
  submitError.value = ''

  try {
    if (current.kind === 'hide-post') {
      await moderation.hideTarget('post', current.postId, cleanReason)
      message.success('帖子已隐藏并写入版务留痕')
    } else if (current.kind === 'hide-reply') {
      await moderation.hideTarget('reply', current.replyId, cleanReason, current.postId)
      message.success('回复已隐藏并写入版务留痕')
    } else if (current.kind === 'withdraw-reply') {
      await moderation.withdrawReplyByModerator(current.postId, current.replyId, cleanReason)
      message.success('已撤回该回复并同步撤回相关互动通知')
    } else if (current.kind === 'mute') {
      await moderation.muteUser(current.userId, durationSeconds.value, cleanReason)
      message.success(`已对「${current.nickName}」执行禁言`)
    } else if (current.kind === 'unmute') {
      await moderation.unmuteUser(current.userId, cleanReason)
      message.success(`已解除「${current.nickName}」的禁言状态`)
    } else if (current.kind === 'ban') {
      await moderation.banUser(current.userId, cleanReason)
      message.success(`已封禁账号「${current.nickName}」`)
    } else if (current.kind === 'unban') {
      await moderation.unbanUser(current.userId, cleanReason)
      message.success(`已解除账号「${current.nickName}」的封禁`)
    }
    emit('done', current)
    emit('update:show', false)
  } catch (error) {
    submitError.value = error instanceof Error ? error.message : String(error)
  }
}
</script>

<template>
  <!-- ~ 论坛治理操作弹窗 -->
  <!-- * 说明：承接隐藏帖子/回复、版务撤回回复及用户禁言/解禁/封禁/解封，统一校验 2–200 字必填理由 -->
  <!-- * 交互：账号治理自动拉取实时状态与最近 10 条治理记录；封禁操作提供高危警示与二次勾选确认 -->
  <!-- * 依赖：useForumModeration 与 MUTE_DURATION_PRESETS -->
  <!-- * 边界：服务端仍复核多角色 Casbin 权限与防越权规则，报错直接回显在弹窗内且不清空理由 -->
  <n-modal
    :show="show"
    preset="card"
    :title="modalTitle"
    style="width: min(94vw, 540px);"
    :mask-closable="!loading"
    @update:show="emit('update:show', $event)"
  >
    <div v-if="intent" class="gov-body">
      <!-- 目标对象摘要 -->
      <div class="gov-target-box">
        <span class="target-icon" aria-hidden="true">
          <EyeOff v-if="intent.kind === 'hide-post' || intent.kind === 'hide-reply'" :size="15" />
          <Undo2 v-else-if="intent.kind === 'withdraw-reply'" :size="15" />
          <MessageSquareOff v-else-if="intent.kind === 'mute'" :size="15" />
          <Ban v-else-if="intent.kind === 'ban'" :size="15" />
          <ShieldCheck v-else :size="15" />
        </span>
        <div class="target-copy">
          <template v-if="intent.kind === 'hide-post'">
            <span class="target-label">处置帖子</span>
            <strong class="target-value">{{ intent.title }}</strong>
          </template>
          <template v-else-if="intent.kind === 'hide-reply' || intent.kind === 'withdraw-reply'">
            <span class="target-label">处置回复（作者：{{ intent.authorName }}）</span>
            <strong v-if="intent.excerpt" class="target-value">{{ intent.excerpt }}</strong>
          </template>
          <template v-else>
            <span class="target-label">目标用户（ID #{{ intent.userId }}）</span>
            <strong class="target-value">{{ intent.nickName }}</strong>
          </template>
        </div>
      </div>

      <!-- 版务撤回专项提醒 -->
      <div v-if="intent.kind === 'withdraw-reply'" class="gov-callout is-warning">
        <AlertTriangle :size="15" class="callout-icon" aria-hidden="true" />
        <p>
          版务撤回将移除该条回复
          <template v-if="intent.subReplyCount && intent.subReplyCount > 0">及其楼下 {{ intent.subReplyCount }} 条直接子回复</template>
          ，同步撤回相关站内互动通知，并将你的社区昵称与处置理由记入审计日志并通知原回复作者。
        </p>
      </div>

      <!-- 封禁高危警示 -->
      <div v-if="intent.kind === 'ban'" class="gov-callout is-danger">
        <ShieldAlert :size="16" class="callout-icon" aria-hidden="true" />
        <div class="callout-stack">
          <strong>高危账号处置警示</strong>
          <p>封禁后目标账号将无法继续登录社区，正在进行的联机连接会被立即断开并下发下线提示。处置记录与你的昵称将完整留痕。</p>
        </div>
      </div>

      <!-- 目标用户当前禁言摘要（解禁时直观呈现） -->
      <div v-if="intent.kind === 'unmute' && status?.muteStatus?.muted" class="gov-callout is-info">
        <Clock :size="15" class="callout-icon" aria-hidden="true" />
        <div class="callout-stack">
          <span>
            当前禁言：<strong>{{ formatMuteDeadline(status.muteStatus.permanent, status.muteStatus.expiresAt) }}</strong>
            <template v-if="status.muteStatus.actorName">（操作人：{{ status.muteStatus.actorName }}）</template>
          </span>
          <p v-if="status.muteStatus.reason">原理由：{{ status.muteStatus.reason }}</p>
        </div>
      </div>

      <!-- 禁言预设时长选择 -->
      <div v-if="intent.kind === 'mute'" class="gov-field">
        <div class="field-head">
          <span>禁言时长</span>
          <span class="field-note">仅拦截发帖、编帖、回复与反馈提交，不影响登录与本地功能</span>
        </div>
        <div class="duration-grid" role="radiogroup" aria-label="选择禁言时长">
          <button
            v-for="preset in MUTE_DURATION_PRESETS"
            :key="preset.value"
            type="button"
            role="radio"
            class="duration-pill"
            :class="{
              'is-active': durationSeconds === preset.value,
              'is-permanent': preset.value === 0,
            }"
            :aria-checked="durationSeconds === preset.value"
            :disabled="loading"
            @click="durationSeconds = preset.value"
          >
            {{ preset.label }}
          </button>
        </div>
      </div>

      <!-- 处置理由（2-200 字必填） -->
      <div class="gov-field">
        <div class="field-head">
          <span>处置理由（必填，将附带在桌面通知与留痕中）</span>
          <span class="field-counter type-mono" :class="{'is-warn': reasonLength > 0 && reasonLength < 2, 'is-ok': reasonValid}">
            {{ reasonLength }} / 200
          </span>
        </div>

        <div v-if="presetReasons.length > 0" class="preset-chips">
          <button
            v-for="item in presetReasons"
            :key="item"
            type="button"
            class="preset-chip"
            :class="{'is-active': reason === item}"
            :disabled="loading"
            @click="reason = item"
          >
            {{ item }}
          </button>
        </div>

        <n-input
          v-model:value="reason"
          type="textarea"
          :autosize="{minRows: 3, maxRows: 5}"
          maxlength="200"
          :disabled="loading"
          placeholder="请输入 2 至 200 字的具体处置原因…"
        />
      </div>

      <!-- 高危封禁二次确认 -->
      <label v-if="intent.kind === 'ban'" class="ban-confirm-check">
        <n-checkbox v-model:checked="banConfirmed" :disabled="loading" />
        <span>我已核实该账号的违规事实，确认执行账号封禁操作</span>
      </label>

      <!-- 账号治理最近历史记录 -->
      <div v-if="isUserIntent" class="gov-history-box">
        <div class="history-head">
          <History :size="13.5" aria-hidden="true" />
          <span>最近治理记录</span>
        </div>

        <div v-if="statusUnsupported" class="history-empty">
          当前服务器暂不支持读取用户治理历史。
        </div>
        <div v-else-if="statusError && !status" class="history-empty is-error">
          {{ statusError.message }}
        </div>
        <div v-else-if="statusLoading && !status" class="history-empty">
          正在读取目标账号治理记录…
        </div>
        <div v-else-if="!status?.history?.length" class="history-empty">
          该账号暂无历史治理记录。
        </div>
        <ul v-else class="history-list">
          <li v-for="entry in status.history" :key="entry.id" class="history-item">
            <div class="history-item-top">
              <span class="history-action-tag" :class="`act-${entry.action}`">
                {{ formatGovernanceActionLabel(entry.action) }}
              </span>
              <span class="history-actor">{{ entry.actorName || `管理员 #${entry.actorId}` }}</span>
              <span v-if="entry.authorityName" class="history-role">{{ entry.authorityName }}</span>
              <time class="history-time type-mono">{{ formatGovernanceDateTime(entry.createdAt) }}</time>
            </div>
            <p class="history-reason">{{ entry.reason || '未填写理由' }}</p>
            <div v-if="entry.action === 'mute'" class="history-expiry type-mono">
              时效：{{ entry.expiresAt ? `至 ${formatGovernanceDateTime(entry.expiresAt)}` : '永久' }}
            </div>
          </li>
        </ul>
      </div>

      <!-- 错误提示 -->
      <div v-if="submitError" class="gov-error" role="alert">
        <AlertCircle :size="14" aria-hidden="true" />
        <span>{{ submitError }}</span>
      </div>
    </div>

    <template #footer>
      <div class="gov-footer">
        <n-button secondary :disabled="loading" @click="emit('update:show', false)">取消</n-button>
        <n-button
          :type="isDangerAction ? 'error' : isWarningAction ? 'warning' : 'primary'"
          :loading="loading"
          :disabled="!canSubmit"
          @click="handleSubmit"
        >
          {{ confirmText }}
        </n-button>
      </div>
    </template>
  </n-modal>
</template>

<style scoped lang="scss">
.gov-body {
  display: flex;
  flex-direction: column;
  gap: 13px;
  max-height: min(70vh, 620px);
  overflow-y: auto;
  padding-right: 2px;
}

.gov-target-box {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 10px 12px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
}

.target-icon {
  margin-top: 2px;
  color: var(--ds-text-secondary);
  flex-shrink: 0;
}

.target-copy {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.target-label {
  font-size: 11.5px;
  color: var(--ds-text-muted);
}

.target-value {
  font-size: 13.5px;
  color: var(--ds-text-primary);
  word-break: break-word;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.gov-callout {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  padding: 10px 12px;
  border-radius: 4px;
  font-size: 12.5px;
  line-height: 1.6;

  p {
    margin: 0;
    color: var(--ds-text-secondary);
  }

  &.is-warning {
    border: 1px solid var(--ds-warning-border);
    background: var(--ds-warning-bg);

    .callout-icon {
      color: var(--ds-warning);
    }
  }

  &.is-danger {
    border: 1px solid var(--ds-error-border);
    background: var(--ds-error-bg);

    .callout-icon {
      color: var(--ds-error);
    }

    strong {
      color: var(--ds-error);
    }
  }

  &.is-info {
    border: 1px solid var(--ds-border-default);
    background: var(--ds-bg-panel);

    .callout-icon {
      color: var(--ds-brand);
    }
  }
}

.callout-icon {
  margin-top: 2px;
  flex-shrink: 0;
}

.callout-stack {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.gov-field {
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.field-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 4px 10px;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ds-text-primary);
}

.field-note {
  font-size: 11px;
  font-weight: 400;
  color: var(--ds-text-muted);
}

.field-counter {
  font-size: 11px;
  font-weight: 400;
  color: var(--ds-text-muted);

  &.is-warn {
    color: var(--ds-warning);
  }

  &.is-ok {
    color: var(--ds-success);
  }
}

.duration-grid {
  display: flex;
  flex-wrap: wrap;
  gap: 7px;
}

.duration-pill {
  height: 30px;
  padding: 0 12px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel);
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 12.5px;
  cursor: pointer;
  transition: border-color 140ms ease, background-color 140ms ease, color 140ms ease;

  &:hover:enabled {
    border-color: var(--ds-border-strong);
    color: var(--ds-text-primary);
  }

  &.is-active {
    border-color: var(--ds-warning-border);
    background: var(--ds-warning-bg);
    color: var(--ds-warning);
    font-weight: 600;
  }

  &.is-permanent.is-active {
    border-color: var(--ds-error-border);
    background: var(--ds-error-bg);
    color: var(--ds-error);
  }
}

.preset-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.preset-chip {
  padding: 4px 9px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-default);
  background: transparent;
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 11.5px;
  cursor: pointer;

  &:hover:enabled {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &.is-active {
    border-color: var(--ds-brand);
    background: var(--ds-active-bg);
    color: var(--ds-text-primary);
    font-weight: 600;
  }
}

.ban-confirm-check {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  border-radius: 4px;
  border: 1px solid var(--ds-error-border);
  background: var(--ds-error-bg);
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ds-error);
  cursor: pointer;
}

// =============== 最近治理历史 ===============
.gov-history-box {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding-top: 10px;
  border-top: 1px solid var(--ds-border-subtle);
}

.history-head {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ds-text-secondary);
}

.history-empty {
  padding: 10px 12px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
  font-size: 12px;
  color: var(--ds-text-muted);

  &.is-error {
    color: var(--ds-error);
  }
}

.history-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 7px;
  max-height: 196px;
  overflow-y: auto;
}

.history-item {
  padding: 8px 10px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.history-item-top {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  font-size: 11.5px;
}

.history-action-tag {
  display: inline-flex;
  align-items: center;
  height: 19px;
  padding: 0 6px;
  border-radius: 3px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-primary);
  font-size: 11px;
  font-weight: 600;

  &.act-mute {
    border-color: var(--ds-warning-border);
    background: var(--ds-warning-bg);
    color: var(--ds-warning);
  }

  &.act-ban {
    border-color: var(--ds-error-border);
    background: var(--ds-error-bg);
    color: var(--ds-error);
  }

  &.act-unmute,
  &.act-unban {
    border-color: var(--ds-success-border);
    background: var(--ds-success-bg);
    color: var(--ds-success);
  }
}

.history-actor {
  font-weight: 600;
  color: var(--ds-text-primary);
}

.history-role {
  color: var(--ds-text-muted);
}

.history-time {
  margin-left: auto;
  font-size: 11px;
  color: var(--ds-text-muted);
}

.history-reason {
  margin: 0;
  font-size: 12px;
  line-height: 1.5;
  color: var(--ds-text-secondary);
  word-break: break-word;
}

.history-expiry {
  font-size: 11px;
  color: var(--ds-text-muted);
}

.gov-error {
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 8px 11px;
  border-radius: 4px;
  border: 1px solid var(--ds-error-border);
  background: var(--ds-error-bg);
  color: var(--ds-error);
  font-size: 12.5px;
}

.gov-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
</style>
