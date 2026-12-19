<script setup lang="ts">
import {
  Activity,
  AlertCircle,
  KeyRound,
  LockKeyhole,
  Plus,
  RefreshCw,
  Search,
  X,
} from '@lucide/vue'
import {computed, ref, watch} from 'vue'
import type {LobbyQuery, MultiplayerState, RoomSummary} from '../../types/multiplayer'
import {portText} from '../../utils/multiplayer'
import MultiplayerAvatar from './avatar.vue'

// =============== 联机大厅房间网格与顶栏 ===============
// 说明：沿用盒子克制的顶部命令轨与无冗余标签的房间网格，单卡直呈房间名、人数、房主与端口，整卡点击即可加入。
export interface LobbyNotice {
  readonly tone: 'warning' | 'info'
  readonly text: string
}

const props = defineProps<{
  state: MultiplayerState | null
  query: LobbyQuery
  online: boolean
  admissionEnabled: boolean
  loading: boolean
  connecting: boolean
  ready: boolean
  error: string
  selected: string
  busy: boolean
  hasNetworkAlert: boolean
  notice: LobbyNotice | null
  connectionTitle: string
  connectionHint: string
}>()

const emit = defineEmits<{
  (event: 'search', value: string): void
  (event: 'sort', value: LobbyQuery['sort']): void
  (event: 'page' | 'pageSize', value: number): void
  (event: 'join', roomId: string): void
  (event: 'refresh' | 'create' | 'invite' | 'connect' | 'diagnostics'): void
}>()

const searchDraft = ref(props.query.keyword)
watch(() => props.query.keyword, (value) => {
  searchDraft.value = value
})

const sortTabs: ReadonlyArray<{readonly label: string; readonly value: LobbyQuery['sort']}> = [
  {label: '最新创建', value: 'createdAt'},
  {label: '人数最多', value: 'memberCount'},
]
const pageSizeOptions = [10, 20, 50].map((value) => ({label: `${value} 条/页`, value}))
const skeletonTiles = [
  {titleWidth: '58%', hostWidth: '54px'},
  {titleWidth: '76%', hostWidth: '68px'},
  {titleWidth: '64%', hostWidth: '48px'},
  {titleWidth: '72%', hostWidth: '62px'},
  {titleWidth: '52%', hostWidth: '56px'},
  {titleWidth: '68%', hostWidth: '64px'},
] as const

const list = computed<RoomSummary[]>(() => {
  if (!props.online || !props.ready) return []
  return [...props.state?.lobby.list ?? []]
    .sort((a, b) => props.query.sort === 'createdAt'
      ? b.createdAtMs - a.createdAtMs
      : b.memberCount - a.memberCount || b.createdAtMs - a.createdAtMs)
    .slice(0, props.query.pageSize)
})

const total = computed(() => props.state?.lobby.total ?? 0)
const pageCount = computed(() => Math.max(1, Math.ceil(total.value / props.query.pageSize)))

const emptyKind = computed<'offline' | 'error' | 'search' | 'empty'>(() => {
  if (!props.online) return 'offline'
  if (props.error) return 'error'
  if (props.query.keyword) return 'search'
  return 'empty'
})

const emptyTitle = computed(() => {
  if (emptyKind.value === 'offline') return props.connectionTitle
  if (emptyKind.value === 'error') return '暂时无法读取大厅房间'
  if (emptyKind.value === 'search') return `没有找到与「${props.query.keyword}」匹配的房间`
  return '当前没有公开房间'
})
const emptyHint = computed(() => {
  if (emptyKind.value === 'offline') return props.connectionHint
  if (emptyKind.value === 'error') return props.error
  if (emptyKind.value === 'search') return '换个关键词试试，或清空搜索查看全部公开房间。'
  return '可以新建一个房间，或使用好友分享的邀请码加入私密房间。'
})

const connectionState = computed(() => props.state?.connection.state ?? 'offline')
const isConnecting = computed(() => props.connecting || connectionState.value === 'connecting' || connectionState.value === 'reconnecting')
const canConnect = computed(() => connectionState.value === 'offline' && Boolean(props.state?.account.loggedIn) && !props.connecting)
const connectionBadgeText = computed(() => {
  if (connectionState.value === 'online') return '在线'
  if (connectionState.value === 'reconnecting') return '重连中'
  if (isConnecting.value) return '连接中'
  return '未连接'
})

const updatedAt = ref(0)
const listSignature = computed(() => props.ready ? `${total.value}|${list.value.map((item) => `${item.roomId}:${item.memberCount}`).join(',')}` : '')
watch(() => props.ready, (ready) => {
  if (ready) updatedAt.value = Date.now()
})
watch(listSignature, (signature) => {
  if (signature) updatedAt.value = Date.now()
})
const updatedText = computed(() => updatedAt.value ? new Date(updatedAt.value).toLocaleTimeString('zh-CN', {hour12: false}) : '')

function submitSearch(): void {
  if (!props.online) return
  emit('search', searchDraft.value.trim())
}
function clearSearch(): void {
  searchDraft.value = ''
  if (props.query.keyword) emit('search', '')
}
function handleSearchKeydown(event: KeyboardEvent): void {
  if (event.isComposing) return
  if (event.key === 'Enter') {
    event.preventDefault()
    submitSearch()
  } else if (event.key === 'Escape' && (searchDraft.value || props.query.keyword)) {
    event.preventDefault()
    clearSearch()
  }
}

function full(item: RoomSummary): boolean {
  return item.memberCount >= item.maxMembers
}
function roomDotTone(item: RoomSummary): 'full' | 'almost' | 'open' {
  if (full(item)) return 'full'
  if (item.maxMembers - item.memberCount === 1) return 'almost'
  return 'open'
}
function primaryPortSummary(item: RoomSummary): string {
  const ports = item.ports ?? []
  if (!ports.length) return ''
  const first = portText(ports[0])
  return ports.length > 1 ? `${first} +${ports.length - 1}` : first
}
function allPortsTooltip(item: RoomSummary): string {
  return (item.ports ?? []).map((decl) => portText(decl)).join(' · ')
}
function canJoinCard(item: RoomSummary): boolean {
  return props.admissionEnabled && !props.busy && !full(item)
}
function handleCardActivate(item: RoomSummary): void {
  if (!canJoinCard(item)) return
  emit('join', item.roomId)
}

function createdText(ms: number): string {
  if (!ms) return '—'
  const date = new Date(ms)
  const sameDay = date.toDateString() === new Date().toDateString()
  return sameDay
    ? date.toLocaleTimeString('zh-CN', {hour12: false, hour: '2-digit', minute: '2-digit'})
    : date.toLocaleString('zh-CN', {hour12: false, month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit'})
}
</script>

<template>
  <!-- ~ 公开大厅主舞台 -->
  <!-- * 说明：沿用社区 44px 极简命令轨与原生 Naive 按钮；下方为紧凑三列房间网格，零冗余标签与重复按钮 -->
  <!-- * 交互：整卡点击或键盘回车打开加入确认框；顶栏完成排序、检索、邀请码加入与创建房间 -->
  <!-- * 依赖：Go 联机大厅投影状态 -->
  <!-- * 边界：满员房间退为静默态不可点击；空态/离线态直接落于画布中央，不套装饰外框 -->
  <section class="lobby-browser" aria-label="联机大厅" :aria-busy="loading">
    <!-- ~ 单行命令轨 -->
    <header class="lobby-rail">
      <div class="rail-left">
        <nav class="sort-tabs" role="tablist" aria-label="房间排序">
          <button
            v-for="tab in sortTabs"
            :key="tab.value"
            type="button"
            role="tab"
            class="sort-tab"
            :class="{'is-active': query.sort === tab.value}"
            :aria-selected="query.sort === tab.value"
            :disabled="!online || loading"
            @click="emit('sort', tab.value)"
          >
            {{ tab.label }}
          </button>
        </nav>

        <span class="rail-sep" aria-hidden="true" />

        <div class="lobby-meta" aria-live="polite">
          <span class="conn-text" :class="`state-${connectionState}`">
            <i aria-hidden="true" />
            <span>{{ connectionBadgeText }}</span>
          </span>
          <span v-if="online && ready" class="room-total">
            <strong class="type-display">{{ total }}</strong> 个房间
          </span>
          <n-button v-if="canConnect" size="tiny" secondary @click="emit('connect')">
            {{ state?.connection.lastErrorCode ? '重连' : '连接' }}
          </n-button>
        </div>
      </div>

      <div class="rail-right">
        <div class="search-box" :class="{'is-disabled': !online}">
          <Search :size="13" :stroke-width="1.85" class="search-icon" aria-hidden="true" />
          <input
            v-model="searchDraft"
            type="text"
            maxlength="64"
            placeholder="搜索房间或房主"
            aria-label="搜索房间名"
            :disabled="!online"
            @keydown="handleSearchKeydown"
          />
          <button
            v-if="searchDraft || query.keyword"
            type="button"
            class="search-clear"
            aria-label="清空搜索"
            :disabled="!online"
            @click="clearSearch"
          >
            <X :size="12" />
          </button>
        </div>

        <n-tooltip>
          <template #trigger>
            <n-button
              quaternary
              size="small"
              class="rail-icon-btn"
              :class="{'is-spinning': loading}"
              :disabled="!online || loading"
              aria-label="刷新大厅"
              @click="emit('refresh')"
            >
              <template #icon><RefreshCw :size="14" /></template>
            </n-button>
          </template>
          刷新大厅
        </n-tooltip>

        <n-tooltip>
          <template #trigger>
            <n-button
              quaternary
              size="small"
              class="rail-icon-btn"
              :class="{'has-alert': hasNetworkAlert}"
              aria-label="连接诊断"
              aria-haspopup="dialog"
              @click="emit('diagnostics')"
            >
              <template #icon><Activity :size="14" /></template>
            </n-button>
          </template>
          {{ hasNetworkAlert ? '连接诊断（有网络提醒）' : '连接诊断' }}
        </n-tooltip>

        <span class="rail-sep" aria-hidden="true" />

        <n-button
          size="small"
          secondary
          :disabled="!admissionEnabled || busy"
          aria-haspopup="dialog"
          @click="emit('invite')"
        >
          <template #icon><KeyRound :size="13" /></template>
          邀请码
        </n-button>

        <n-button
          size="small"
          type="primary"
          :disabled="!admissionEnabled || busy"
          aria-haspopup="dialog"
          @click="emit('create')"
        >
          <template #icon><Plus :size="14" /></template>
          创建房间
        </n-button>
      </div>
    </header>

    <!-- ~ 页面级异常或服务策略提示 -->
    <div v-if="notice" class="lobby-notice" :class="`is-${notice.tone}`" role="status">
      <AlertCircle :size="14" aria-hidden="true" />
      <span>{{ notice.text }}</span>
    </div>

    <!-- ~ 房间网格舞台 -->
    <div class="room-stage">
      <div class="room-scroll">
        <!-- 骨架态 -->
        <div v-if="loading" class="room-grid" role="status" aria-label="正在读取房间列表">
          <div v-for="(tile, index) in skeletonTiles" :key="index" class="room-tile is-skeleton" aria-hidden="true">
            <div class="tile-top">
              <span class="ds-skel ds-skel-strong" :style="{width: tile.titleWidth, height: '16px'}" />
              <span class="ds-skel" style="width: 34px; height: 16px;" />
            </div>
            <div class="tile-bottom">
              <div class="tile-host">
                <span class="host-avatar ds-skel ds-skel-round" />
                <span class="ds-skel" :style="{width: tile.hostWidth, height: '12px'}" />
              </div>
              <span class="ds-skel ds-skel-soft" style="width: 84px; height: 12px;" />
            </div>
          </div>
        </div>

        <!-- 房间卡片网格 -->
        <div v-else-if="list.length && !error" class="room-grid" role="list" aria-label="公开房间列表">
          <article
            v-for="item in list"
            :key="item.roomId"
            role="listitem"
            class="room-tile"
            :class="{
              'ds-bracket-hover': canJoinCard(item),
              'is-selected': selected === item.roomId,
              'is-full': full(item),
              'is-disabled': !canJoinCard(item),
            }"
            :tabindex="canJoinCard(item) ? 0 : -1"
            :aria-label="`${item.name}，房主 ${item.hostNickname}，${item.memberCount} / ${item.maxMembers} 人${item.hasPassword ? '，需要密码' : ''}`"
            @click="handleCardActivate(item)"
            @keydown.enter.prevent="handleCardActivate(item)"
            @keydown.space.prevent="handleCardActivate(item)"
          >
            <div class="tile-top">
              <div class="tile-title-group">
                <h2 class="tile-title" :title="item.name">{{ item.name }}</h2>
                <LockKeyhole
                  v-if="item.hasPassword"
                  :size="13"
                  class="tile-lock"
                  aria-label="需要密码"
                />
              </div>

              <div class="tile-occupancy" :class="`tone-${roomDotTone(item)}`">
                <i v-if="!full(item)" aria-hidden="true" />
                <span class="occupancy-ratio type-display">
                  <strong>{{ item.memberCount }}</strong><span>/{{ item.maxMembers }}</span>
                </span>
              </div>
            </div>

            <div class="tile-bottom">
              <div class="tile-host" :title="`房主：${item.hostNickname}`">
                <span class="host-avatar">
                  <MultiplayerAvatar :source="item.hostHeaderImg" :identity="item.roomId" />
                </span>
                <span class="host-name">{{ item.hostNickname }}</span>
              </div>

              <div class="tile-meta type-mono">
                <span v-if="full(item)" class="meta-full">已满</span>
                <span v-else-if="primaryPortSummary(item)" :title="allPortsTooltip(item)">
                  {{ primaryPortSummary(item) }}
                </span>
                <span v-if="primaryPortSummary(item) || full(item)" class="meta-dot" aria-hidden="true">·</span>
                <time>{{ createdText(item.createdAtMs) }}</time>
              </div>
            </div>
          </article>
        </div>

        <!-- 空态 / 离线态 / 报错态（直接落于画布，不套外框） -->
        <div v-else class="lobby-empty" :class="{'is-error': emptyKind === 'error'}" role="status">
          <h3>{{ emptyTitle }}</h3>
          <p>{{ emptyHint }}</p>
          <div class="empty-actions">
            <template v-if="emptyKind === 'empty'">
              <n-button size="small" type="primary" :disabled="!admissionEnabled || busy" @click="emit('create')">
                <template #icon><Plus :size="14" /></template>
                创建房间
              </n-button>
              <n-button size="small" secondary :disabled="!admissionEnabled || busy" @click="emit('invite')">
                <template #icon><KeyRound :size="13" /></template>
                邀请码加入
              </n-button>
            </template>
            <n-button v-else-if="emptyKind === 'error'" size="small" secondary @click="emit('refresh')">
              重新读取大厅
            </n-button>
            <n-button v-else-if="emptyKind === 'search'" size="small" secondary @click="clearSearch">
              清空搜索
            </n-button>
            <n-button
              v-else-if="state?.connection.state === 'offline' && state.account.loggedIn"
              size="small"
              type="primary"
              :loading="connecting"
              @click="emit('connect')"
            >
              {{ state.connection.lastErrorCode ? '重新连接' : '连接大厅' }}
            </n-button>
          </div>
        </div>
      </div>

      <!-- ~ 底部信息与分页 -->
      <footer class="lobby-footer">
        <div class="footer-meta">
          <span>仅显示公开房间</span>
          <span v-if="updatedText" class="type-mono">更新于 {{ updatedText }}</span>
        </div>
        <div v-if="online && ready && total > 0" class="footer-pager">
          <n-pagination
            :page="query.page"
            :page-count="pageCount"
            :page-slot="5"
            :disabled="loading"
            @update:page="emit('page', $event)"
          />
          <n-select
            :value="query.pageSize"
            size="small"
            :options="pageSizeOptions"
            :disabled="loading"
            aria-label="每页条数"
            class="size-select"
            @update:value="emit('pageSize', $event)"
          />
        </div>
      </footer>
    </div>
  </section>
</template>

<style scoped lang="scss">
.lobby-browser {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
  min-height: 0;
}

// =============== 单行大厅命令轨（对齐论坛 44px 规格） ===============
.lobby-rail {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 16px;
  min-height: 44px;
  border-bottom: 1px solid var(--ds-border-subtle);
  flex-shrink: 0;
}

.rail-left {
  display: flex;
  align-items: stretch;
  gap: 14px;
  min-width: 0;
}

.sort-tabs {
  display: flex;
  align-items: stretch;
  gap: 20px;
}

.sort-tab {
  position: relative;
  display: inline-flex;
  align-items: center;
  min-height: 44px;
  padding: 0 2px;
  border: none;
  background: transparent;
  color: var(--ds-text-muted);
  font: inherit;
  font-size: 13.5px;
  font-weight: 500;
  white-space: nowrap;
  cursor: pointer;
  transition: color 140ms ease;

  &:hover:not(:disabled) {
    color: var(--ds-text-primary);
  }

  &:disabled {
    opacity: 0.45;
    cursor: default;
  }

  &.is-active {
    color: var(--ds-text-primary);
    font-weight: 600;

    &::after {
      content: '';
      position: absolute;
      left: 0;
      right: 0;
      bottom: -1px;
      height: 2px;
      background: var(--ds-brand);
    }
  }
}

.rail-sep {
  align-self: center;
  width: 1px;
  height: 14px;
  background: var(--ds-border-default);
  flex-shrink: 0;
}

.lobby-meta {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  font-size: 12px;
  color: var(--ds-text-muted);
  white-space: nowrap;
}

.conn-text {
  display: inline-flex;
  align-items: center;
  gap: 6px;

  i {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--ds-text-muted);
  }

  &.state-online {
    color: var(--ds-success);
    i { background: var(--ds-success); }
  }

  &.state-connecting,
  &.state-reconnecting {
    color: var(--ds-warning);
    i {
      background: var(--ds-warning);
      animation: mp-dot-pulse 1.4s ease-in-out infinite;
    }
  }
}

.room-total strong {
  color: var(--ds-text-secondary);
  font-size: 13px;
  font-weight: 600;
}

.rail-right {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-left: auto;
  min-width: 0;
}

.search-box {
  display: inline-flex;
  align-items: center;
  width: clamp(168px, 18vw, 224px);
  height: 28px;
  padding: 0 6px 0 8px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 4px;
  background: color-mix(in srgb, var(--ds-text-primary) 3.5%, transparent);
  transition: border-color 140ms ease, background-color 140ms ease;

  &:hover:not(.is-disabled) {
    border-color: var(--ds-border-default);
  }

  &:focus-within {
    border-color: var(--ds-border-strong);
    background: var(--ds-bg-panel-elevated);
  }

  &.is-disabled {
    opacity: 0.48;
  }

  input {
    flex: 1;
    min-width: 0;
    border: none;
    outline: none;
    background: transparent;
    color: var(--ds-text-primary);
    font: inherit;
    font-size: 12px;
    padding: 0 5px;

    &::placeholder {
      color: var(--ds-text-muted);
    }
  }
}

.search-icon {
  color: var(--ds-text-muted);
  flex-shrink: 0;
}

.search-clear {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  padding: 0;
  border: none;
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;

  &:hover {
    color: var(--ds-text-primary);
  }
}

.rail-icon-btn {
  position: relative;
  width: 28px;
  padding: 0;

  &.is-spinning :deep(svg) {
    animation: mp-spin 0.85s linear infinite;
  }

  &.has-alert::after {
    content: '';
    position: absolute;
    top: 4px;
    right: 4px;
    width: 5px;
    height: 5px;
    border-radius: 50%;
    background: var(--ds-warning);
  }
}

// =============== 单行提示条 ===============
.lobby-notice {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 10px;
  padding: 8px 12px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 4px;
  background: var(--ds-bg-panel);
  color: var(--ds-text-secondary);
  font-size: 12px;
  flex-shrink: 0;

  svg { flex-shrink: 0; }

  &.is-warning {
    border-color: var(--ds-warning-border);
    background: var(--ds-warning-bg);
    color: var(--ds-warning);
  }
}

// =============== 紧凑房间网格 ===============
.room-stage {
  container: mp-lobby / inline-size;
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
}

.room-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 18px 4px 24px 0;
  scrollbar-width: thin;
}

.room-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(312px, 1fr));
  gap: 10px;
  align-content: start;
}

.room-tile {
  --bracket-inset: -1px;
  --bracket-size: 13px;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: 14px;
  min-width: 0;
  padding: 14px 16px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 4px;
  background: var(--ds-bg-panel);
  cursor: pointer;
  outline: none;
  transition: background-color 140ms ease, border-color 140ms ease;

  &:hover:not(.is-skeleton):not(.is-disabled),
  &:focus-visible:not(.is-skeleton):not(.is-disabled) {
    border-color: var(--ds-border-default);
    background: var(--ds-bg-panel-elevated);

    .tile-title {
      color: var(--ds-brand);
    }
  }

  &.is-selected {
    border-color: var(--ds-border-strong);
    background: var(--ds-bg-panel-elevated);
  }

  &.is-full {
    background: transparent;
    cursor: default;

    .tile-title,
    .occupancy-ratio strong {
      color: var(--ds-text-muted);
    }
  }

  &.is-disabled,
  &.is-skeleton {
    cursor: default;
  }
}

.tile-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-width: 0;
}

.tile-title-group {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  flex: 1;
}

.tile-title {
  margin: 0;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 14.5px;
  font-weight: 600;
  line-height: 1.4;
  color: var(--ds-text-primary);
  transition: color 140ms ease;
}

.tile-lock {
  flex: none;
  color: var(--ds-folder-accent);
}

.tile-occupancy {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex: none;

  i {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--ds-res-on);
  }

  &.tone-almost i {
    background: var(--ds-warning);
  }
}

.occupancy-ratio {
  display: inline-flex;
  align-items: baseline;
  gap: 1px;
  line-height: 1;

  strong {
    font-size: 16px;
    font-weight: 600;
    color: var(--ds-text-primary);
  }

  span {
    font-size: 12px;
    color: var(--ds-text-muted);
  }
}

.tile-bottom {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-width: 0;
}

.tile-host {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
  flex: 1;
}

.host-avatar {
  width: 20px;
  height: 20px;
  flex: none;
  overflow: hidden;
  border-radius: 3px;
  background: var(--ds-bg-shell);
}

.host-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
  color: var(--ds-text-secondary);
}

.tile-meta {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex: none;
  font-size: 11px;
  color: var(--ds-text-muted);
  white-space: nowrap;
}

.meta-dot {
  opacity: 0.45;
}

.meta-full {
  font-family: var(--ds-font-ui);
}

// =============== 空态 / 离线态 / 报错态 ===============
.lobby-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  min-height: 100%;
  padding: 48px 20px 64px;
  text-align: center;

  h3 {
    margin: 0;
    font-size: 15.5px;
    font-weight: 600;
    color: var(--ds-text-primary);
  }

  p {
    margin: 0;
    max-width: 380px;
    color: var(--ds-text-muted);
    font-size: 12.5px;
    line-height: 1.7;
  }

  &.is-error h3 {
    color: var(--ds-error);
  }
}

.empty-actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 8px;
  margin-top: 8px;
}

// =============== 底栏与分页 ===============
.lobby-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px 16px;
  min-height: 52px;
  padding: 10px 0 12px;
  border-top: 1px solid var(--ds-border-subtle);
  flex-shrink: 0;
}

.footer-meta {
  display: inline-flex;
  align-items: center;
  gap: 12px;
  color: var(--ds-text-muted);
  font-size: 11.5px;
}

.footer-pager {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin-left: auto;
}

.size-select {
  width: 98px;
}

@keyframes mp-spin {
  to { transform: rotate(360deg); }
}

@keyframes mp-dot-pulse {
  50% { opacity: 0.32; }
}

@container mp-lobby (max-width: 660px) {
  .room-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 920px) {
  .lobby-rail {
    padding-bottom: 8px;
  }

  .rail-right {
    width: 100%;
    margin-left: 0;
  }

  .search-box {
    flex: 1;
    width: auto;
  }
}

@media (prefers-reduced-motion: reduce) {
  .room-tile,
  .tile-title,
  .conn-text i {
    transition: none;
    animation: none;
  }
}

.ds-page-animations-off {
  .rail-icon-btn.is-spinning :deep(svg),
  .conn-text i {
    animation: none;
  }
}
</style>
