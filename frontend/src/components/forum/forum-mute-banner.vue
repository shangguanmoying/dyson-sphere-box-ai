<script setup lang="ts">
import {MessageSquareOff} from '@lucide/vue'
import {computed} from 'vue'
import type {AuthorGovernanceTarget, MuteStatus} from '../../types/cocreator'
import {formatMuteDeadline} from '../../utils/forum-moderation'

// =============== 论坛禁言状态提示条 ===============
// 说明：统一渲染本人被禁言与目标用户处于禁言态的克制提示横幅，清晰展示截止时间、理由与处置人。
// 使用：作者主页（本人与治理视角）、帖子回复编辑器与发帖工作台共用。
// 边界：非禁言态自动隐藏不占位；缺失原因或操作人字段时优雅省略。

const props = withDefaults(defineProps<{
  readonly variant?: 'self' | 'target'
  readonly mute?: MuteStatus | null
  readonly target?: AuthorGovernanceTarget | null
  readonly compact?: boolean
}>(), {
  variant: 'self',
  mute: null,
  target: null,
  compact: false,
})

// 说明：将作者治理目标的禁言字段转换为与本人禁言状态相同的结构。
function normalizeMuteFromTarget(target?: AuthorGovernanceTarget | null): MuteStatus | null {
  if (!target?.muted) return null
  return {
    muted: true,
    permanent: target.permanentMute,
    expiresAt: target.mutedUntil,
    reason: target.muteReason,
    actorName: target.muteActorName,
  }
}

const resolvedMute = computed<MuteStatus | null>(() => {
  if (props.mute?.muted) return props.mute
  return normalizeMuteFromTarget(props.target)
})

const deadlineText = computed(() => (
  resolvedMute.value ? formatMuteDeadline(resolvedMute.value.permanent, resolvedMute.value.expiresAt) : ''
))

const headingText = computed(() => (
  props.variant === 'target' ? '该用户当前处于禁言状态' : '当前账号处于禁言状态，暂不可发帖、回复或提交反馈'
))
</script>

<template>
  <!-- ~ 禁言状态提示条 -->
  <!-- * 说明：展示禁言时效、原因与处置人昵称，不阻断阅读与本地功能 -->
  <!-- * 依赖：MuteStatus 或 AuthorGovernanceTarget -->
  <!-- * 边界：仅在确认 muted 为真时渲染 -->
  <div
    v-if="resolvedMute"
    class="mute-banner"
    :class="{'is-compact': compact, 'is-target': variant === 'target'}"
    role="status"
  >
    <span class="mute-icon-wrap" aria-hidden="true">
      <MessageSquareOff :size="compact ? 14 : 16" />
    </span>
    <div class="mute-copy">
      <div class="mute-head">
        <strong class="mute-title">{{ headingText }}</strong>
        <span class="mute-deadline type-mono">{{ deadlineText }}</span>
        <span v-if="resolvedMute.actorName" class="mute-actor">操作人：{{ resolvedMute.actorName }}</span>
      </div>
      <p v-if="resolvedMute.reason" class="mute-reason">原因：{{ resolvedMute.reason }}</p>
    </div>
  </div>
</template>

<style scoped lang="scss">
.mute-banner {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 11px 14px;
  border-radius: 4px;
  border: 1px solid var(--ds-warning-border);
  background: var(--ds-warning-bg);
  color: var(--ds-text-primary);

  &.is-compact {
    padding: 8px 12px;
    gap: 8px;
  }

  &.is-target {
    border-color: var(--ds-error-border);
    background: var(--ds-error-bg);

    .mute-icon-wrap {
      color: var(--ds-error);
    }

    .mute-deadline {
      border-color: var(--ds-error-border);
      color: var(--ds-error);
    }
  }
}

.mute-icon-wrap {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  margin-top: 1px;
  color: var(--ds-warning);
  flex-shrink: 0;
}

.mute-copy {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.mute-head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px 10px;
  line-height: 1.45;
}

.mute-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--ds-text-primary);
}

.mute-deadline {
  display: inline-flex;
  align-items: center;
  height: 20px;
  padding: 0 7px;
  border-radius: 3px;
  border: 1px solid var(--ds-warning-border);
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-warning);
  font-size: 11px;
  white-space: nowrap;
}

.mute-actor {
  font-size: 12px;
  color: var(--ds-text-secondary);
}

.mute-reason {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.55;
  color: var(--ds-text-secondary);
  word-break: break-word;
}
</style>
