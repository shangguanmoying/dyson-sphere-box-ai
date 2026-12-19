<script setup lang="ts">
import {useDialog, useMessage} from 'naive-ui'
import {computed, onDeactivated, ref, watch} from 'vue'
import PageTransition from '../../components/layout/page-transition.vue'
import CreateDialog from '../../components/multiplayer/create-dialog.vue'
import CurrentRoom from '../../components/multiplayer/current-room.vue'
import JoinDialog from '../../components/multiplayer/join-dialog.vue'
import LobbyBrowser from '../../components/multiplayer/lobby-browser.vue'
import NetworkDiagnostics from '../../components/multiplayer/network-diagnostics.vue'
import {useMultiplayerState} from '../../composables/multiplayer/useMultiplayerState'
import {codeText, type LobbyQuery} from '../../types/multiplayer'

definePage({meta: {layout: 'main', title: '联机', keepAlive: true}})

// =============== 联机页面编排与连接反馈 ===============
// 说明：页面编排大厅与房间视图切换、全局策略横幅及弹窗生命周期；
//       房间快照、连接态和网络诊断始终来自 Go 投影。
const mp = useMultiplayerState()
const {
  state,
  lastAction,
  resolved,
  online,
  admissionEnabled,
  room,
  isHost,
  pending,
  roomBusy,
  query,
  lobbyReady,
  lobbyLoading,
  lobbyError,
  gamePortPresets,
  gamePortPresetsLoading,
} = mp
const message = useMessage()
const dialog = useDialog()

const createOpen = ref(false)
const joinOpen = ref(false)
const diagnosticsOpen = ref(false)
const joinMode = ref<'invite' | 'room'>('invite')
const joinTarget = ref('')

const connectionState = computed(() => state.value?.connection.state ?? 'offline')
const connectionError = computed(() => {
  const code = state.value?.connection.lastErrorCode ?? 0
  return code ? [codeText(code), state.value?.connection.lastErrorMessage].filter(Boolean).join('：') : ''
})

// 说明：空状态文案直述当前阻塞原因与下一步动作，避免装饰性口号。
const connectionTitle = computed(() => {
  if (!state.value) return '正在读取联机状态'
  if (!state.value.account.loggedIn) return '登录后使用联机大厅'
  if (connectionState.value === 'reconnecting') return '正在重新连接大厅'
  if (connectionState.value === 'connecting') return '正在连接联机大厅'
  return connectionError.value ? '大厅连接已断开' : '尚未连接联机大厅'
})
const connectionHint = computed(() => {
  if (!state.value) return '请在戴森球盒子桌面应用中使用联机功能。'
  if (!state.value.account.loggedIn) return '点击左侧栏头像登录戴森球盒子账号，即可浏览公开房间或创建房间。'
  if (connectionState.value === 'reconnecting') return '控制链路暂时中断，盒子正在自动重试，恢复后可继续浏览或加入房间。'
  if (connectionState.value === 'connecting') return '连接建立后将自动加载当前公开房间列表。'
  return connectionError.value || '连接大厅后可浏览公开房间、创建房间或使用邀请码加入。'
})

// 说明：仅在存在维护策略、房间通知或房间内离线/具体连接报错时展示单行提示条；
//       大厅空态本身已展示的普通未登录/连接中状态不重复占行。
const policyNotice = computed(() => {
  const policy = state.value?.session?.policy
  if (!policy || (!policy.maintenance && policy.admissionEnabled)) return ''
  const status = policy.maintenance ? '服务器维护中' : '服务器已暂停创建和加入房间，已有房间可继续退出或关闭'
  return [status, policy.message].filter(Boolean).join('：')
})
const roomNotice = computed(() => {
  const notice = state.value?.notice
  if (!notice || (!notice.code && !notice.message)) return ''
  return [notice.code ? codeText(notice.code) : '', notice.message].filter(Boolean).join('：')
})
const bannerNotice = computed(() => {
  if (policyNotice.value) return {tone: 'warning' as const, text: policyNotice.value}
  if (!online.value && room.value) {
    const suffix = connectionError.value
      ? `${connectionError.value}`
      : connectionState.value === 'reconnecting'
        ? '正在自动重试连接大厅'
        : '控制链路离线，当前房间状态暂停同步'
    return {tone: 'warning' as const, text: suffix}
  }
  if (roomNotice.value) return {tone: 'info' as const, text: roomNotice.value}
  return null
})

// 说明：在命令栏诊断入口上提供轻量提醒点，仅在线且检测到防火墙未放行或 AutoNAT 受限时高亮。
const hasNetworkAlert = computed(() => {
  if (!online.value || !state.value?.network) return false
  const net = state.value.network
  return !net.firewallRule || net.autoNatReachability === 'private' || Boolean(net.hostNoPublic && room.value && !isHost.value)
})

const maxPorts = computed(() => state.value?.session?.limits.maxPorts || 8)
const maxMembers = computed(() => state.value?.session?.limits.maxMembers || 16)

watch(lastAction, (action) => {
  if (!action) return
  if (action.ok) message.success(action.text)
  else message.error(action.text)
})
// 说明：目标变化即使尚在 resolve 请求中也使旧预览失效，防止使用 A 房间密码加入 B 房间。
watch(joinTarget, () => mp.clearResolved(), {flush: 'sync'})
// 说明：进入房间（创建或加入成功）后收起对话框；断线时关闭加入对话框，创建草稿仍保留在组件内。
watch(room, (next) => {
  if (next) {
    createOpen.value = false
    joinOpen.value = false
  }
})
watch(admissionEnabled, (next) => {
  if (!next) {
    createOpen.value = false
    joinOpen.value = false
    mp.clearResolved()
  }
})
watch(online, (next) => {
  if (!next) joinOpen.value = false
})
// 说明：关闭大厅选房对话框时放弃该房间目标，邀请码草稿则保留供下次继续输入。
watch(joinOpen, (open) => {
  if (!open && joinMode.value === 'room') joinTarget.value = ''
})
// 说明：缓存页面切走时关闭诊断抽屉与建房/加入弹窗并作废房间预览，避免传送到 body 的遮罩挡住目标页；建房草稿仍保留。
onDeactivated(() => {
  diagnosticsOpen.value = false
  createOpen.value = false
  joinOpen.value = false
  mp.clearResolved()
})

// =============== 大厅搜索与房间选择 ===============
// 说明：服务器负责筛选和分页；明确提交搜索，修改排序或每页条数回到第一页。
function search(keyword: string): void {
  if (!online.value) return
  if (query.keyword === keyword && query.page === 1) {
    void mp.refreshLobby()
    return
  }
  query.keyword = keyword
  query.page = 1
}
function sort(value: LobbyQuery['sort']): void {
  if (!online.value) return
  query.sort = value
  query.page = 1
}
function pageSize(value: number): void {
  if (!online.value) return
  query.pageSize = value
  query.page = 1
}
// 说明：打开创建弹窗时同步探测本机游戏端口；探测失败只禁用游戏选项，不阻塞手动填写。
function openCreate(): void {
  if (!admissionEnabled.value || roomBusy.value) return
  createOpen.value = true
  void mp.refreshGamePortPresets()
}
function openInvite(): void {
  if (!admissionEnabled.value || roomBusy.value) return
  if (joinMode.value === 'room') joinTarget.value = ''
  joinMode.value = 'invite'
  joinOpen.value = true
}
// 说明：大厅选房直接查询房间详情，在对话框中确认密码与网络地址共享后再加入。
async function openRoom(roomId: string): Promise<void> {
  if (!admissionEnabled.value || roomBusy.value) return
  joinMode.value = 'room'
  joinTarget.value = roomId
  joinOpen.value = true
  await mp.resolve(roomId)
}
async function preview(): Promise<void> {
  const target = joinTarget.value.trim()
  if (online.value && target) await mp.resolve(target)
}
async function join(password: string): Promise<void> {
  await mp.join(joinTarget.value.trim(), password)
}

// =============== 房主关闭房间 ===============
// 说明：关闭会使所有成员退出，因此在实际操作前说明后果；控制链路始终保持，不提供主动断开。
function closeRoom(): void {
  if (!online.value || roomBusy.value) return
  dialog.warning({
    title: '关闭当前房间？',
    content: '所有成员都会退出房间，当前游戏连接也会断开。',
    positiveText: '关闭房间',
    negativeText: '继续联机',
    onPositiveClick: async () => {
      await mp.close()
    },
  })
}
</script>

<template>
  <!-- ~ 社区联机主容器 -->
  <!-- * 说明：承接公开大厅房间网格与当前房间工作台的平滑切换 -->
  <!-- * 交互：支持在公开大厅与房间工作台间通过 PageTransition 切换，弹窗与诊断抽屉按需弹出 -->
  <!-- * 依赖：useMultiplayerState、LobbyBrowser、CurrentRoom、NetworkDiagnostics、CreateDialog、JoinDialog -->
  <!-- * 边界：离开页面不会主动退出房间 -->
  <section class="mp-view-host" aria-label="多人联机">
    <div class="mp-page">
      <PageTransition>
        <div v-if="room && state" key="room" class="mp-stage-frame">
          <div class="mp-stage-view">
            <CurrentRoom
              :state="state"
              :pending="pending"
              :online="online"
              :busy="roomBusy"
              :has-network-alert="hasNetworkAlert"
              :notice="bannerNotice"
              @invite="mp.invite()"
              @leave="mp.leave()"
              @close="closeRoom"
              @retry="mp.retry()"
              @kick="mp.kick($event)"
              @diagnostics="diagnosticsOpen = true"
            />
          </div>
        </div>

        <div v-else key="lobby" class="mp-stage-frame">
          <div class="mp-stage-view">
            <LobbyBrowser
              :admission-enabled="admissionEnabled"
              :state="state"
              :query="query"
              :online="online"
              :loading="lobbyLoading"
              :connecting="pending.has('connect')"
              :ready="lobbyReady"
              :error="lobbyError"
              :selected="joinOpen && joinMode === 'room' ? joinTarget : ''"
              :busy="roomBusy"
              :has-network-alert="hasNetworkAlert"
              :notice="bannerNotice"
              :connection-title="connectionTitle"
              :connection-hint="connectionHint"
              @search="search"
              @sort="sort"
              @page="query.page = $event"
              @page-size="pageSize"
              @join="openRoom"
              @refresh="mp.refreshLobby(true)"
              @create="openCreate"
              @invite="openInvite"
              @connect="mp.connect()"
              @diagnostics="diagnosticsOpen = true"
            />
          </div>
        </div>
      </PageTransition>
    </div>

    <!-- ~ 技术诊断抽屉：由命令栏入口或房间侧栏打开，网络观测随投影实时更新 -->
    <NetworkDiagnostics v-model:show="diagnosticsOpen" :state="state" :online="online" />

    <!-- ~ 对话框：创建与加入共享克制弹窗规格；创建草稿在关闭或断线后保留 -->
    <CreateDialog
      v-model:show="createOpen"
      :online="admissionEnabled"
      :loading="pending.has('createRoom')"
      :busy="roomBusy"
      :max-members="maxMembers"
      :max-ports="maxPorts"
      :game-port-presets="gamePortPresets"
      :presets-loading="gamePortPresetsLoading"
      @create="mp.create($event)"
    />
    <JoinDialog
      v-model:show="joinOpen"
      v-model:target="joinTarget"
      :max-members="maxMembers"
      :mode="joinMode"
      :resolved="resolved"
      :online="admissionEnabled"
      :resolving="pending.has('resolveRoom')"
      :joining="pending.has('joinRoom')"
      :busy="roomBusy"
      @preview="preview"
      @join="join"
    />
  </section>
</template>

<style scoped lang="scss">
.mp-view-host {
  height: 100%;
}

.mp-page {
  position: relative;
  display: flex;
  flex-direction: column;
  width: 100%;
  height: 100%;
  min-height: 0;
  overflow: hidden;
  padding: 0;
  color: var(--ds-text-primary);
}

.mp-stage-frame {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  padding: clamp(14px, 1.8vw, 22px) var(--ds-page-padding-x) 0;
  overflow: hidden;
}

.mp-stage-view {
  position: relative;
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  overflow: hidden;
}
</style>
