<script setup lang="ts">
import {LockKeyhole, X} from '@lucide/vue'
import {computed, ref, watch} from 'vue'
import type {RoomResolveResult} from '../../types/multiplayer'
import {portText} from '../../utils/multiplayer'
import MultiplayerAvatar from './avatar.vue'

// =============== 加入房间对话框 ===============
// 说明：父页面保存目标并执行 resolve/join；改目标立即清除旧预览，密码仅存在于此表单。
const props = defineProps<{
  show: boolean
  mode: 'invite' | 'room'
  target: string
  resolved: RoomResolveResult | null
  online: boolean
  resolving: boolean
  joining: boolean
  busy: boolean
  maxMembers: number
}>()

const emit = defineEmits<{
  (event: 'update:show', value: boolean): void
  (event: 'update:target', value: string): void
  (event: 'preview'): void
  (event: 'join', password: string): void
}>()

const password = ref('')
watch(() => [props.target, props.online, props.show], () => {
  password.value = ''
})

const full = computed(() => (
  !!props.resolved
  && props.resolved.room.memberCount >= Math.min(props.resolved.room.maxMembers, props.maxMembers)
))
const canJoin = computed(() => (
  props.online
  && !!props.resolved
  && !props.busy
  && !props.resolving
  && !full.value
  && (!props.resolved.needPassword || !!password.value)
))
const title = computed(() => props.mode === 'invite' ? '邀请码加入' : '加入房间')

const portsLine = computed(() => (
  (props.resolved?.room.ports ?? []).map((decl) => portText(decl)).join(' · ')
))

function submit(): void {
  if (canJoin.value) emit('join', password.value)
}
function close(): void {
  if (!props.joining) emit('update:show', false)
}
</script>

<template>
  <n-modal :show="show" :mask-closable="!joining" :close-on-esc="!joining" @update:show="emit('update:show', $event)">
    <!-- ~ 加入房间弹窗 -->
    <!-- * 说明：简洁平面确认弹窗，不嵌套内部卡片框，直接展示房间信息与密码输入 -->
    <!-- * 边界：当前 vueuc 焦点锁定只识别 div 根节点，保留外层 div 结构以支持 Tab 与 Esc -->
    <div class="mp-modal join-dialog" role="dialog" aria-modal="true" aria-labelledby="join-title">
      <header class="modal-head">
        <h2 id="join-title">{{ title }}</h2>
        <button type="button" class="modal-close-btn" aria-label="关闭" :disabled="joining" @click="close">
          <X :size="16" aria-hidden="true" />
        </button>
      </header>

      <div class="modal-body">
        <form v-if="mode === 'invite'" class="invite-form" @submit.prevent="emit('preview')">
          <label for="mp-invite">邀请码或房间 ID</label>
          <div class="invite-row">
            <n-input
              :value="target"
              class="type-mono"
              placeholder="例如：DSBX-8469 或 r_…"
              :input-props="{id: 'mp-invite'}"
              :disabled="!online || joining"
              autofocus
              @update:value="emit('update:target', $event)"
            />
            <n-button
              attr-type="submit"
              secondary
              :disabled="!online || !target.trim() || busy || resolving"
              :loading="resolving"
            >
              查找
            </n-button>
          </div>
          <p class="hint">输入好友分享的邀请码查找房间，核对信息后再加入。</p>
        </form>

        <p v-if="!online" class="offline-hint">连接大厅后即可查找和加入房间。</p>

        <div v-if="resolving && !resolved" class="room-preview" role="status" aria-label="正在读取房间信息">
          <span class="ds-skel ds-skel-strong" style="width: 62%; height: 19px; margin-bottom: 12px;" />
          <dl class="preview-dl" aria-hidden="true">
            <div><dt>房主</dt><dd><span class="ds-skel" style="width: 78px; height: 13px;" /></dd></div>
            <div><dt>成员</dt><dd><span class="ds-skel" style="width: 44px; height: 13px;" /></dd></div>
            <div><dt>游戏端口</dt><dd><span class="ds-skel ds-skel-soft" style="width: 88px; height: 13px;" /></dd></div>
          </dl>
        </div>

        <div v-else-if="resolved" class="room-preview" aria-live="polite">
          <div class="preview-title-row">
            <h3 class="preview-name">{{ resolved.room.name }}</h3>
            <LockKeyhole v-if="resolved.needPassword" :size="14" class="preview-lock" aria-label="需要密码" />
          </div>

          <dl class="preview-dl">
            <div>
              <dt>房主</dt>
              <dd>
                <span class="preview-avatar">
                  <MultiplayerAvatar :source="resolved.room.hostHeaderImg" :identity="resolved.room.roomId" />
                </span>
                <span class="preview-host-name">{{ resolved.room.hostNickname }}</span>
              </dd>
            </div>
            <div>
              <dt>成员</dt>
              <dd class="type-display preview-count">
                <strong>{{ resolved.room.memberCount }}</strong><span>/{{ resolved.room.maxMembers }}</span>
              </dd>
            </div>
            <div>
              <dt>游戏端口</dt>
              <dd class="type-mono preview-ports">{{ portsLine || '—' }}</dd>
            </div>
          </dl>

          <form id="mp-join-submit-form" @submit.prevent="submit">
            <div v-if="resolved.needPassword" class="password-field">
              <label for="mp-room-password">房间密码</label>
              <n-input
                v-model:value="password"
                :input-props="{id: 'mp-room-password'}"
                type="password"
                show-password-on="click"
                placeholder="请输入房主设置的密码"
                :disabled="!online || joining"
              />
            </div>

            <p class="hint">加入后，房主可以看到你的网络地址，用于建立游戏连接。</p>
          </form>
        </div>

        <div v-else-if="mode === 'room' && !resolving" class="room-preview-empty">
          <p class="hint">未能读取房间信息，可重试或关闭后刷新大厅。</p>
          <n-button size="small" secondary :disabled="!online || !target.trim() || busy" @click="emit('preview')">
            重试
          </n-button>
        </div>
      </div>

      <footer v-if="resolved || (resolving && !resolved)" class="modal-foot">
        <n-button secondary :disabled="joining" @click="close">取消</n-button>
        <span v-if="resolving && !resolved" class="preview-cta-skel ds-skel ds-skel-round" aria-hidden="true" />
        <n-button
          v-else
          type="primary"
          attr-type="submit"
          form="mp-join-submit-form"
          :loading="joining"
          :disabled="!canJoin"
        >
          {{ full ? '房间已满' : '加入房间' }}
        </n-button>
      </footer>
    </div>
  </n-modal>
</template>

<style scoped lang="scss">
.mp-modal {
  width: 428px;
  max-width: calc(100vw - 32px);
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--ds-border-default);
  border-radius: 4px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-primary);
  box-shadow: 0 18px 44px rgb(0 0 0 / 0.22);
}

:root[data-theme='dark'] .mp-modal {
  box-shadow: 0 22px 54px rgb(0 0 0 / 0.56);
}

.modal-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 14px 20px;
  border-bottom: 1px solid var(--ds-border-subtle);

  h2 {
    margin: 0;
    font-size: 15px;
    font-weight: 700;
    line-height: 1.4;
  }
}

.modal-close-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  padding: 0;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
  transition: color 140ms ease, background-color 140ms ease;

  &:hover:not(:disabled) {
    color: var(--ds-text-primary);
    background: var(--ds-hover-bg);
  }

  &:disabled { opacity: 0.4; cursor: default; }
}

.modal-body {
  padding: 18px 20px;
}

.invite-form {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.invite-row {
  display: flex;
  gap: 8px;
}

label {
  font-size: 12px;
  color: var(--ds-text-secondary);
}

.hint {
  margin: 12px 0 0;
  color: var(--ds-text-muted);
  font-size: 11.5px;
  line-height: 1.6;
}

.invite-form .hint { margin-top: 2px; }

.offline-hint {
  margin: 12px 0 0;
  color: var(--ds-warning);
  font-size: 12px;
}

.invite-form + .room-preview,
.offline-hint + .room-preview {
  margin-top: 16px;
  padding-top: 16px;
  border-top: 1px solid var(--ds-border-subtle);
}

.preview-title-row {
  display: flex;
  align-items: center;
  gap: 7px;
  margin-bottom: 10px;
}

.preview-name {
  margin: 0;
  font-size: 15.5px;
  font-weight: 700;
  line-height: 1.4;
  overflow-wrap: anywhere;
}

.preview-lock {
  flex: none;
  color: var(--ds-folder-accent);
}

.preview-dl {
  margin: 0 0 12px;

  > div {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    padding: 8px 0;
    border-bottom: 1px solid var(--ds-border-subtle);
    font-size: 12.5px;

    &:last-child { border-bottom: none; }
  }

  dt { color: var(--ds-text-muted); flex-shrink: 0; }

  dd {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 6px;
    min-width: 0;
    margin: 0;
    color: var(--ds-text-primary);
    text-align: right;
  }
}

.preview-avatar {
  width: 20px;
  height: 20px;
  flex: none;
  overflow: hidden;
  border-radius: 3px;
  background: var(--ds-bg-panel);
}

.preview-host-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.preview-count {
  strong { font-size: 15px; font-weight: 600; }
  span { font-size: 12px; color: var(--ds-text-muted); }
}

.preview-ports {
  font-size: 12px;
  color: var(--ds-text-secondary);
}

.password-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 12px;
}

.preview-cta-skel {
  width: 84px;
  height: 34px;
}

.room-preview-empty {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.modal-foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 14px 20px;
  border-top: 1px solid var(--ds-border-subtle);
}
</style>
