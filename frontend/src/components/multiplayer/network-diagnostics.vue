<script setup lang="ts">
import {AlertCircle, Check, Copy} from '@lucide/vue'
import {useMessage} from 'naive-ui'
import {computed, onBeforeUnmount, ref} from 'vue'
import type {ClassifiedAddr, MultiplayerState} from '../../types/multiplayer'
import {copyMultiplayerText} from '../../utils/multiplayer'

// =============== 网络诊断抽屉 ===============
// 说明：直接呈现 Go 观测事实与服务端授权；采用平面键值表格与等宽地址行，不堆砌卡片与装饰徽标。
const props = defineProps<{show: boolean; state: MultiplayerState | null; online: boolean}>()
const emit = defineEmits<{'update:show': [show: boolean]}>()

const message = useMessage()
const network = computed(() => props.state?.network)

const copiedAddr = ref('')
let copiedTimer: number | undefined

function clearCopiedTimer(): void {
  if (copiedTimer !== undefined) {
    window.clearTimeout(copiedTimer)
    copiedTimer = undefined
  }
}

async function copyAddress(value: string): Promise<void> {
  try {
    await copyMultiplayerText(value)
    copiedAddr.value = value
    clearCopiedTimer()
    copiedTimer = window.setTimeout(() => {
      if (copiedAddr.value === value) copiedAddr.value = ''
    }, 1500)
    message.success('已复制地址')
  } catch {
    message.error('复制失败')
  }
}

onBeforeUnmount(() => {
  clearCopiedTimer()
})

const overviewRows = computed(() => {
  const net = network.value
  if (!net || !props.online) return []
  const autoNat = net.autoNatReachability === 'public'
    ? {value: '公网可达', tone: 'ok' as const}
    : net.autoNatReachability === 'private'
      ? {value: '内网受限', tone: 'warn' as const}
      : {value: '检测中', tone: 'muted' as const}
  return [
    {key: 'firewall', label: '防火墙入站', value: net.firewallRule ? '已放行' : '未放行', tone: net.firewallRule ? 'ok' as const : 'warn' as const},
    {key: 'autonat', label: 'AutoNAT 观测', value: autoNat.value, tone: autoNat.tone},
    {key: 'ipv6', label: '公网 IPv6', value: net.ipv6 ? '可用' : '未检测到', tone: net.ipv6 ? 'ok' as const : 'muted' as const},
    {key: 'upnp', label: 'UPnP 映射', value: net.upnp ? '可用' : '未开启', tone: net.upnp ? 'ok' as const : 'muted' as const},
  ]
})

const relayModeText = computed(() => {
  const caps = props.state?.session?.capabilities
  if (!caps?.nativeDcutr || !caps?.relayV2) return '中继未开启，尝试直接连接'
  return caps.relayFallback
    ? '允许中继游戏连接，后台持续尝试升级直连'
    : '中继仅用于直连协商，升级失败后不转发游戏流量'
})
const relayReservations = computed(() => props.state?.session?.relays ?? [])

const diagnostics = computed(() => {
  const net = network.value
  if (!net || !props.online) return []
  const items: string[] = []
  if (!net.firewallRule) {
    items.push('Windows 防火墙已开启且未允许盒子入站，作为房主时成员可能连不上；请在防火墙中允许 DysonSphereBox（开发构建为 DysonSphereBox-dev.exe），或使用安装包安装。')
  }
  if (!net.ipv6) items.push('本机未检测到公网 IPv6 地址。')
  if (!net.upnp) items.push('路由器未提供 UPnP 端口映射，可依赖原生直连升级或管理员授权的中继。')
  return items
})

const addrKindTexts: Record<string, string> = {
  public: '公网',
  private: '私网',
  loopback: '回环',
  cgnat: 'CGNAT',
  unknown: '未知',
  relay: '中继',
}
const addrGroups = computed(() => {
  const net = network.value
  if (!net || !props.online) return []
  const groups: {key: string; title: string; addrs: ClassifiedAddr[]; empty: string; errors: string[]}[] = [
    {key: 'reported', title: '本机上报地址', addrs: net.reportedAddrs ?? [], empty: '尚未上报', errors: []},
    {key: 'observed', title: '观测地址（外部节点视角）', addrs: net.observed ?? [], empty: '暂未获取', errors: net.observeErrors ?? []},
  ]
  if (props.state?.room && props.state.room.role !== 'host') {
    groups.push({key: 'host', title: '房主下发地址', addrs: net.hostAddrs ?? [], empty: '房主尚未下发地址', errors: []})
  }
  return groups
})

const hostNoPublic = computed(() => (
  Boolean(network.value?.hostNoPublic && props.state?.room && props.state.room.role !== 'host')
))
</script>

<template>
  <!-- ~ 网络诊断抽屉 -->
  <!-- * 说明：采用平铺键值读数与等宽地址行，展示本机网络观测、中继策略与分类地址 -->
  <!-- * 交互：每条地址支持一键复制便于反馈排障 -->
  <!-- * 依赖：Go 状态投影中的 network 与 session 能力数据 -->
  <!-- * 边界：离线时不展示失效地址，仅提示先连接大厅 -->
  <n-drawer :show="show" width="min(480px, 100vw)" placement="right" @update:show="emit('update:show', $event)">
    <n-drawer-content title="连接诊断与网络地址" closable>
      <section class="diag-panel" aria-label="网络诊断">
        <p v-if="!online" class="diag-empty" role="status">
          联机大厅尚未连接。请先登录账号并连接大厅，再查看网络观测与地址信息。
        </p>

        <template v-else>
          <dl class="check-grid">
            <div v-for="item in overviewRows" :key="item.key">
              <dt>{{ item.label }}</dt>
              <dd :class="`tone-${item.tone}`">
                <i aria-hidden="true" />
                <span>{{ item.value }}</span>
              </dd>
            </div>
          </dl>

          <div v-if="network?.autoNatReachability === 'private'" class="diag-callout" role="status">
            <AlertCircle :size="14" aria-hidden="true" />
            <span>官方 AutoNAT 暂未确认本机可公网入站；仍会继续尝试原生直连升级，并按服务器授权使用中继。</span>
          </div>
          <div v-else-if="network?.autoNatReachability === 'unknown'" class="diag-callout" role="status">
            <AlertCircle :size="14" aria-hidden="true" />
            <span>官方 AutoNAT 尚未完成公网入站判断；仍会继续尝试原生直连升级。</span>
          </div>
          <div v-if="hostNoPublic" class="diag-callout" role="alert">
            <AlertCircle :size="14" aria-hidden="true" />
            <span>房主没有直接公网地址：请检查观测节点、安全组或路由器 UPnP；服务器授权的中继可作为备用连接路径。</span>
          </div>

          <ul v-if="diagnostics.length" class="diag-notes" aria-label="网络提醒">
            <li v-for="item in diagnostics" :key="item">{{ item }}</li>
          </ul>

          <section class="diag-section">
            <h3>连接策略</h3>
            <p class="diag-text">{{ relayModeText }}</p>
            <ul v-if="relayReservations.length" class="relay-list">
              <li v-for="reservation in relayReservations" :key="reservation.peerId" class="relay-row">
                <span class="type-mono">
                  {{ reservation.expiresAtMs ? `预约至 ${new Date(reservation.expiresAtMs).toLocaleTimeString('zh-CN', {hour12: false})}` : '尚未预约' }}
                </span>
                <span v-if="reservation.limitDurationSeconds" class="relay-limit type-mono">
                  上限 {{ reservation.limitDurationSeconds }}s / {{ Math.floor(reservation.limitDataBytes / 1048576) }} MiB
                </span>
                <span v-if="reservation.error" class="relay-error">{{ reservation.error }}</span>
              </li>
            </ul>
          </section>

          <section v-for="group in addrGroups" :key="group.key" class="diag-section">
            <div class="section-head">
              <h3>{{ group.title }}</h3>
              <span class="section-count type-display">{{ group.addrs.length }}</span>
            </div>

            <ul v-if="group.addrs.length" class="addr-list">
              <li v-for="item in group.addrs" :key="item.addr" class="addr-row" :title="item.addr">
                <span class="addr-kind" :class="`kind-${item.kind}`">
                  {{ addrKindTexts[item.kind] ?? item.kind }}
                </span>
                <code class="addr-code">{{ item.display }}</code>
                <button
                  type="button"
                  class="addr-copy-btn"
                  :class="{'is-copied': copiedAddr === item.addr}"
                  :aria-label="`复制地址 ${item.display}`"
                  @click="copyAddress(item.addr)"
                >
                  <Check v-if="copiedAddr === item.addr" :size="13" aria-hidden="true" />
                  <Copy v-else :size="13" aria-hidden="true" />
                </button>
              </li>
            </ul>
            <p v-else class="diag-muted">{{ group.empty }}</p>

            <p v-for="errText in group.errors" :key="errText" class="addr-error">{{ errText }}</p>
          </section>
        </template>
      </section>
    </n-drawer-content>
  </n-drawer>
</template>

<style scoped lang="scss">
.diag-panel {
  color: var(--ds-text-primary);
}

.diag-empty {
  margin: 0;
  padding: 12px 0;
  color: var(--ds-text-muted);
  font-size: 12.5px;
  line-height: 1.7;
}

.check-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0 20px;
  margin: 0;

  > div {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 9px 0;
    border-bottom: 1px solid var(--ds-border-subtle);
    font-size: 12px;
  }

  dt {
    color: var(--ds-text-muted);
    white-space: nowrap;
  }

  dd {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    margin: 0;
    font-weight: 500;
    color: var(--ds-text-primary);
    white-space: nowrap;

    i {
      width: 6px;
      height: 6px;
      border-radius: 50%;
      background: currentColor;
    }

    &.tone-ok { color: var(--ds-success); }
    &.tone-warn { color: var(--ds-warning); }
    &.tone-muted { color: var(--ds-text-muted); }

    span { color: var(--ds-text-primary); }
  }
}

.diag-callout {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin-top: 14px;
  padding: 9px 12px;
  border: 1px solid var(--ds-warning-border);
  border-radius: 4px;
  background: var(--ds-warning-bg);
  color: var(--ds-warning);
  font-size: 12px;
  line-height: 1.65;

  svg { flex-shrink: 0; margin-top: 3px; }
}

.diag-notes {
  margin: 12px 0 0;
  padding-left: 18px;
  color: var(--ds-text-secondary);
  font-size: 12px;
  line-height: 1.75;
}

.diag-section {
  margin-top: 18px;
  padding-top: 16px;
  border-top: 1px solid var(--ds-border-subtle);

  h3 {
    margin: 0;
    font-size: 12.5px;
    font-weight: 600;
    color: var(--ds-text-primary);
  }
}

.section-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  margin-bottom: 8px;
}

.section-count {
  font-size: 12px;
  color: var(--ds-text-muted);
}

.diag-text {
  margin: 6px 0 0;
  color: var(--ds-text-secondary);
  font-size: 12px;
  line-height: 1.7;
}

.diag-muted {
  margin: 0;
  color: var(--ds-text-muted);
  font-size: 12px;
}

.relay-list {
  list-style: none;
  margin: 8px 0 0;
  padding: 0;
}

.relay-row {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 4px 12px;
  padding: 7px 0;
  border-bottom: 1px solid var(--ds-border-subtle);
  font-size: 11.5px;
  color: var(--ds-text-secondary);

  &:last-child { border-bottom: none; padding-bottom: 0; }
}

.relay-limit { color: var(--ds-text-muted); }
.relay-error { color: var(--ds-warning); width: 100%; }

.addr-list {
  list-style: none;
  margin: 0;
  padding: 0;
}

.addr-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 7px 0;
  border-bottom: 1px solid var(--ds-border-subtle);

  &:last-child { border-bottom: none; padding-bottom: 0; }
}

.addr-kind {
  flex: none;
  width: 36px;
  font-size: 11px;
  color: var(--ds-text-muted);

  &.kind-public { color: var(--ds-success); }
  &.kind-private,
  &.kind-cgnat { color: var(--ds-warning); }
}

.addr-code {
  flex: 1;
  min-width: 0;
  font-size: 11.5px;
  color: var(--ds-text-primary);
  overflow-wrap: anywhere;
}

.addr-copy-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  flex: none;
  padding: 0;
  border: none;
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
  transition: color 140ms ease, background-color 140ms ease;

  &:hover {
    color: var(--ds-text-primary);
    background: var(--ds-hover-bg);
  }

  &.is-copied { color: var(--ds-success); }
}

.addr-error {
  margin: 6px 0 0;
  color: var(--ds-warning);
  font-size: 11.5px;
  word-break: break-all;
}
</style>
