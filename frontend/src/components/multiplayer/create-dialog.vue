<script setup lang="ts">
import {Plus, Trash2, X} from '@lucide/vue'
import {computed, reactive, ref, watch} from 'vue'
import type {GamePortPreset, PortProto, RoomCreateForm} from '../../types/multiplayer'

// =============== 创建房间表单与端口校验 ===============
// 说明：保持原生桌面表单结构，控制链路在线时编辑和提交，关闭或断线保留草稿。
const props = defineProps<{
  show: boolean
  online: boolean
  loading: boolean
  busy: boolean
  maxMembers: number
  maxPorts: number
  gamePortPresets: GamePortPreset[]
  presetsLoading: boolean
}>()

const emit = defineEmits<{
  (event: 'create', form: RoomCreateForm): void
  (event: 'update:show', value: boolean): void
}>()

type PortMode = PortProto | `game:${string}`
interface PortDraft {
  id: number
  mode: PortMode
  proto: PortProto
  port: number | null
  count: number | null
  label: string
}

const form = reactive<{name: string; visibility: 'public' | 'private'; password: string; maxMembers: number | null}>({
  name: '',
  visibility: 'public',
  password: '',
  maxMembers: 8,
})
const ports = ref<PortDraft[]>([{id: 0, mode: 'tcp', proto: 'tcp', port: 8469, count: 1, label: '游戏'}])
let nextPortId = 1
const attempted = ref(false)

// =============== 游戏端口自动识别选项 ===============
type PortModeOption = {label: string; value: string; disabled?: boolean}
type PortModeGroup = {type: 'group'; key: string; label: string; children: PortModeOption[]}
const manualModeOptions: PortModeOption[] = [
  {label: 'TCP', value: 'tcp'},
  {label: 'UDP', value: 'udp'},
  {label: 'TCP + UDP', value: 'both'},
]
const protoLabels: Record<PortProto, string> = {tcp: 'TCP', udp: 'UDP', both: 'TCP + UDP'}
const GAME_MODE_PREFIX = 'game:'

function gameMode(id: string): PortMode { return `${GAME_MODE_PREFIX}${id}` }
function isGameMode(mode: string): boolean { return mode.startsWith(GAME_MODE_PREFIX) }
function asPortProto(value: string): PortProto { return value === 'udp' || value === 'both' ? value : 'tcp' }
function presetLabel(preset: GamePortPreset): string {
  if (!preset.available) return `${preset.name}（${preset.reason || '不可用'}）`
  const first = preset.ports[0]
  return first ? `${preset.name}（${protoLabels[asPortProto(first.proto)]}）` : preset.name
}
function portModeOptions(decl: PortDraft): PortModeGroup[] {
  const used = new Set(ports.value.filter((item) => item.id !== decl.id && isGameMode(item.mode)).map((item) => item.mode))
  const gameOptions: PortModeOption[] = props.gamePortPresets.map((preset) => {
    const value = gameMode(preset.id)
    const usedByOther = used.has(value)
    return {
      label: usedByOther ? `${presetLabel(preset)}（已使用）` : presetLabel(preset),
      value,
      disabled: props.presetsLoading || !preset.available || usedByOther,
    }
  })
  if (!gameOptions.length) {
    gameOptions.push({
      label: props.presetsLoading ? '正在检测游戏…' : '暂不可用',
      value: `${GAME_MODE_PREFIX}unavailable`,
      disabled: true,
    })
  }
  return [
    {type: 'group', key: 'manual', label: '手动设置', children: manualModeOptions},
    {type: 'group', key: 'game', label: '游戏自动识别', children: gameOptions},
  ]
}
function onModeChange(decl: PortDraft, value: unknown): void {
  if (typeof value !== 'string') return
  if (value.startsWith(GAME_MODE_PREFIX)) {
    const preset = props.gamePortPresets.find((item) => gameMode(item.id) === value)
    if (preset) applyGamePreset(decl, preset)
    return
  }
  if (value === 'tcp' || value === 'udp' || value === 'both') {
    decl.mode = value
    decl.proto = value
  }
}
function applyGamePreset(decl: PortDraft, preset: GamePortPreset): void {
  const first = preset.ports[0]
  if (!preset.available || !first) return
  if (ports.value.some((item) => item.id !== decl.id && item.mode === gameMode(preset.id))) return
  decl.mode = gameMode(preset.id)
  decl.proto = asPortProto(first.proto)
  decl.port = first.port
  for (const extra of preset.ports.slice(1)) {
    if (ports.value.length >= props.maxPorts) break
    const proto = asPortProto(extra.proto)
    if (ports.value.some((item) => item.proto === proto && item.port === extra.port)) continue
    ports.value.push({id: nextPortId++, mode: proto, proto, port: extra.port, count: 1, label: ''})
  }
}

watch([() => props.gamePortPresets, () => props.presetsLoading], ([presets, loading]) => {
  if (loading) return
  for (const decl of ports.value) {
    if (!isGameMode(decl.mode)) continue
    const preset = presets.find((item) => gameMode(item.id) === decl.mode)
    const first = preset?.ports[0]
    if (preset?.available && first) {
      decl.proto = asPortProto(first.proto)
      decl.port = first.port
    } else {
      decl.mode = decl.proto
    }
  }
})

const PORT_OPTIONS_VISIBLE = false

const error = computed(() => {
  const nameLength = Array.from(form.name.trim()).length
  if (!nameLength || nameLength > 32) return '房间名需填写 1–32 个字符。'
  const passwordLength = Array.from(form.password).length
  if (passwordLength && (passwordLength < 4 || passwordLength > 32)) return '房间密码需填写 4–32 个字符，或留空。'
  if (!form.maxMembers || !Number.isInteger(form.maxMembers) || form.maxMembers < 2 || form.maxMembers > props.maxMembers) {
    return `人数上限需为 2–${props.maxMembers} 人（含房主）。`
  }
  if (!ports.value.length || ports.value.length > props.maxPorts) return `请保留 1–${props.maxPorts} 条端口声明。`
  const occupied = new Set<string>()
  for (const [index, decl] of ports.value.entries()) {
    if (!decl.port || !Number.isInteger(decl.port) || decl.port < 1 || decl.port > 65535) {
      return `第 ${index + 1} 条端口需为 1–65535 的整数。`
    }
    if (!decl.count || !Number.isInteger(decl.count) || decl.count < 1 || decl.count > 32 || decl.port + decl.count - 1 > 65535) {
      return `第 ${index + 1} 条连续端口数需为 1–32，末端不能超过 65535。`
    }
    if (Array.from(decl.label).length > 16) return `第 ${index + 1} 条端口名称不能超过 16 个字符。`
    for (const proto of decl.proto === 'both' ? ['tcp', 'udp'] : [decl.proto]) {
      for (let port = decl.port; port < decl.port + decl.count; port++) {
        const key = `${proto}:${port}`
        if (occupied.has(key)) return `第 ${index + 1} 条端口与已有 ${proto.toUpperCase()} 端口重叠。`
        occupied.add(key)
      }
    }
  }
  return ''
})

function addPort(): void {
  if (props.online && !props.loading && ports.value.length < props.maxPorts) {
    ports.value.push({id: nextPortId++, mode: 'udp', proto: 'udp', port: null, count: 1, label: ''})
  }
}
function submit(): void {
  attempted.value = true
  if (!props.online || props.busy || error.value) return
  emit('create', {
    ...form,
    name: form.name.trim(),
    maxMembers: form.maxMembers ?? 0,
    ports: ports.value.map(({proto, port, count, label}) => ({proto, port: port ?? 0, count: count ?? 0, label})),
  })
}
function close(): void {
  if (!props.loading) emit('update:show', false)
}
</script>

<template>
  <n-modal :show="show" :mask-closable="!loading" :close-on-esc="!loading" @update:show="emit('update:show', $event)">
    <!-- ~ 创建房间弹窗 -->
    <!-- * 说明：原生简洁三段表单，复用 Naive UI 单选与数字输入，无装饰胶囊与多余预设按钮 -->
    <!-- * 边界：当前 vueuc 焦点锁定只识别 div 根节点，保留外层 div 结构以支持 Tab 导航与 Esc 关闭 -->
    <div class="mp-modal create-dialog" role="dialog" aria-modal="true" aria-labelledby="create-title">
      <header class="modal-head">
        <h2 id="create-title">创建房间</h2>
        <button type="button" class="modal-close-btn" aria-label="关闭" :disabled="loading" @click="close">
          <X :size="16" aria-hidden="true" />
        </button>
      </header>

      <form class="modal-form" @submit.prevent="submit">
        <div class="modal-body">
          <div class="form-fields">
            <label class="field">
              <span>房间名</span>
              <n-input
                v-model:value="form.name"
                placeholder="例如：戴森球开荒联机"
                maxlength="32"
                :disabled="!online || loading"
              />
            </label>

            <div class="field">
              <span>可见性</span>
              <n-radio-group v-model:value="form.visibility" :disabled="!online || loading" class="vis-radio-group">
                <n-radio value="public">公开（大厅可见）</n-radio>
                <n-radio value="private">私密（仅限邀请码）</n-radio>
              </n-radio-group>
            </div>

            <div class="fields-pair">
              <label class="field">
                <span>人数上限<small>含房主</small></span>
                <n-input-number
                  v-model:value="form.maxMembers"
                  class="type-display"
                  :min="2"
                  :max="maxMembers"
                  :precision="0"
                  :disabled="!online || loading"
                />
              </label>
              <label class="field">
                <span>房间密码<small>可选</small></span>
                <n-input
                  v-model:value="form.password"
                  type="password"
                  show-password-on="click"
                  placeholder="留空则无需密码"
                  maxlength="32"
                  :disabled="!online || loading"
                />
              </label>
            </div>
          </div>

          <div class="ports-block">
            <div class="ports-heading">
              <h3>游戏端口</h3>
              <span class="ports-count type-display">{{ ports.length }}/{{ maxPorts }}</span>
            </div>
            <p class="port-hint">填写游戏实际监听的端口，或在协议下拉中选择「戴森球计划」自动识别。</p>

            <div class="ports-list">
              <div v-for="(decl, index) in ports" :key="decl.id" class="port-editor">
                <div class="port-row">
                  <n-select
                    :value="decl.mode"
                    :options="portModeOptions(decl)"
                    to="body"
                    :menu-props="{class: 'port-mode-menu'}"
                    :disabled="!online || loading"
                    :aria-label="`第 ${index + 1} 条端口类型`"
                    @update:value="onModeChange(decl, $event)"
                  />
                  <n-input-number
                    v-model:value="decl.port"
                    class="type-mono"
                    :min="1"
                    :max="65535"
                    :precision="0"
                    placeholder="端口号"
                    :show-button="false"
                    :disabled="!online || loading || isGameMode(decl.mode)"
                    :input-props="{'aria-label': `第 ${index + 1} 条端口号`}"
                  />
                  <n-tooltip>
                    <template #trigger>
                      <button
                        type="button"
                        class="port-delete-btn"
                        :disabled="!online || loading || ports.length <= 1"
                        :aria-label="`删除第 ${index + 1} 条端口`"
                        @click="ports = ports.filter((item) => item.id !== decl.id)"
                      >
                        <Trash2 :size="14" aria-hidden="true" />
                      </button>
                    </template>
                    删除端口
                  </n-tooltip>
                </div>

                <details v-if="PORT_OPTIONS_VISIBLE" class="port-options">
                  <summary>连续端口与名称</summary>
                  <div class="fields-pair">
                    <label class="field">
                      <span>连续端口数</span>
                      <n-input-number v-model:value="decl.count" :min="1" :max="32" :precision="0" :disabled="!online || loading" />
                    </label>
                    <label class="field">
                      <span>端口名称</span>
                      <n-input v-model:value="decl.label" placeholder="例如：游戏" maxlength="16" :disabled="!online || loading" />
                    </label>
                  </div>
                </details>
              </div>
            </div>

            <button
              type="button"
              class="add-port-btn"
              :disabled="!online || loading || ports.length >= maxPorts"
              @click="addPort"
            >
              <Plus :size="13" aria-hidden="true" />
              <span>添加端口</span>
            </button>
          </div>

          <p class="privacy-hint">
            {{ form.visibility === 'public' ? '公开房间会在大厅展示，加入者可以看到你的网络地址；' : '私密房间不在大厅展示，创建后可生成邀请码分享给好友；' }}房间创建后不可修改端口。
          </p>

          <p v-if="attempted && error" class="form-error" role="alert">{{ error }}</p>
          <p v-if="!online" class="offline-hint">控制链路已断开，已填写内容会保留，恢复连接后可继续创建。</p>
        </div>

        <footer class="modal-foot">
          <n-button secondary :disabled="loading" @click="close">取消</n-button>
          <n-button type="primary" attr-type="submit" :loading="loading" :disabled="!online || busy">
            创建房间
          </n-button>
        </footer>
      </form>
    </div>
  </n-modal>
</template>

<style scoped lang="scss">
.mp-modal {
  width: 468px;
  max-width: calc(100vw - 32px);
  max-height: calc(100vh - 56px);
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
  flex-shrink: 0;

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

.modal-form {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  overflow: hidden;
}

.modal-body {
  flex: 1;
  min-height: 0;
  padding: 18px 20px;
  overflow-y: auto;
}

.form-fields {
  display: grid;
  gap: 14px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  font-size: 12px;
  color: var(--ds-text-secondary);

  small {
    margin-left: 6px;
    color: var(--ds-text-muted);
    font-size: 11px;
  }

  :deep(.n-input-number) { width: 100%; }
}

.vis-radio-group {
  display: flex;
  flex-wrap: wrap;
  gap: 16px;
  padding-top: 2px;
}

.fields-pair {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.15fr);
  gap: 12px;
}

.ports-block {
  margin-top: 18px;
  padding-top: 16px;
  border-top: 1px solid var(--ds-border-subtle);
}

.ports-heading {
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  margin-bottom: 4px;

  h3 {
    margin: 0;
    font-size: 13px;
    font-weight: 600;
    color: var(--ds-text-primary);
  }
}

.ports-count {
  color: var(--ds-text-muted);
  font-size: 12px;
}

.port-hint {
  margin: 0 0 11px;
  color: var(--ds-text-muted);
  font-size: 12px;
  line-height: 1.55;
}

.ports-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-bottom: 10px;
}

.port-row {
  display: grid;
  grid-template-columns: minmax(0, 1.2fr) minmax(0, 0.8fr) 30px;
  gap: 8px;
  align-items: center;
}

:global(.port-mode-menu .n-scrollbar) {
  max-height: 240px;
}

.port-delete-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  padding: 0;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
  transition: color 140ms ease, background-color 140ms ease;

  &:hover:not(:disabled) {
    color: var(--ds-error);
    background: var(--ds-error-bg);
  }

  &:disabled { opacity: 0.32; cursor: default; }
}

.add-port-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 0;
  border: none;
  background: transparent;
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 12px;
  cursor: pointer;
  transition: color 140ms ease;

  &:hover:not(:disabled) { color: var(--ds-brand); }
  &:disabled { opacity: 0.42; cursor: default; }
}

.port-options {
  margin-top: 8px;
  font-size: 11px;
  color: var(--ds-text-secondary);

  summary { cursor: pointer; padding: 4px 0; }
  .fields-pair { margin-top: 8px; }
}

.privacy-hint {
  margin: 14px 0 0;
  font-size: 11.5px;
  color: var(--ds-text-muted);
  line-height: 1.6;
}

.form-error {
  margin: 12px 0 0;
  padding: 8px 10px;
  border: 1px solid var(--ds-error-border);
  border-radius: 4px;
  background: var(--ds-error-bg);
  color: var(--ds-error);
  font-size: 12px;
  line-height: 1.55;
}

.offline-hint {
  margin: 12px 0 0;
  color: var(--ds-warning);
  font-size: 12px;
  line-height: 1.55;
}

.modal-foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 14px 20px;
  border-top: 1px solid var(--ds-border-subtle);
  flex-shrink: 0;
}
</style>
