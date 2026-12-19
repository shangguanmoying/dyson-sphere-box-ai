<script setup lang="ts">
import {Check} from '@lucide/vue'
import {computed, nextTick, onBeforeUnmount, ref, watch, type CSSProperties} from 'vue'
import {defaultAvatarUrl, resolveAvatarUrl} from '../../pages/services/account'
import {serverAddressReady, serverEffectiveAddress} from '../../pages/services/server'
import {ForumError, searchForumMentionUsers} from '../../services/forum'
import type {ForumMentionCandidate} from '../../types/forum'
import {formatErrorMessage} from '../../utils/format'
import OrbitalLoader from '../common/orbital-loader.vue'
import UserTitleBadge from '../common/user-title-badge.vue'

// =============== 社区论坛内联 @ 用户昵称检索浮层 ===============
// 说明：贴近编辑器光标定位展示候选用户；空关键词零请求优先展示本帖参与者，输入关键词后防抖懒加载服务端检索并支持触底续载。
// 交互：支持上下方向键切换、Enter/Tab 确认插入、Esc 关闭以及鼠标点选（阻止失焦）。
// 边界：空关键词永不请求服务端；竞态请求按序号丢弃；旧服务端不支持检索接口时优雅保留本地筛选结果。

const props = withDefaults(defineProps<{
  open: boolean
  query: string
  coords: {left: number; top: number; bottom: number}
  postId?: number
  localParticipants?: ForumMentionCandidate[]
  maxMentions?: number
  selectedUserIds?: number[]
}>(), {
  postId: 0,
  localParticipants: () => [],
  maxMentions: 5,
  selectedUserIds: () => [],
})

const emit = defineEmits<{
  (event: 'select', candidate: ForumMentionCandidate): void
  (event: 'close'): void
}>()

const PANEL_WIDTH = 280
const PANEL_MAX_HEIGHT = 276
const SEARCH_DEBOUNCE_MS = 220
const SEARCH_PAGE_SIZE = 8

const panelRef = ref<HTMLElement | null>(null)
const listRef = ref<HTMLElement | null>(null)
const activeIndex = ref(0)

const remoteItems = ref<ForumMentionCandidate[]>([])
const remotePage = ref(1)
const remoteHasMore = ref(false)
const remoteLoadedKeyword = ref('')
const loading = ref(false)
const loadingMore = ref(false)
const searchError = ref('')
const searchUnsupported = ref(false)

let debounceTimer: ReturnType<typeof setTimeout> | null = null
let searchSeq = 0

const trimmedQuery = computed(() => props.query.trim())
const selectedSet = computed(() => new Set(props.selectedUserIds))

// 说明：在空关键词或远端结果尚未到达时，对本帖上下文参与者做零延迟本地过滤与排序。
const filteredLocal = computed<ForumMentionCandidate[]>(() => {
  const list = props.localParticipants ?? []
  const kw = trimmedQuery.value.toLowerCase()
  if (!kw) return list
  return list.filter((item) => item.nickName.toLowerCase().includes(kw))
})

const displayItems = computed<ForumMentionCandidate[]>(() => {
  const kw = trimmedQuery.value
  if (!kw) {
    return filteredLocal.value
  }
  if (remoteLoadedKeyword.value === kw && !searchUnsupported.value) {
    return remoteItems.value
  }
  return filteredLocal.value
})

const panelStyle = computed<CSSProperties>(() => {
  const vw = typeof window !== 'undefined' ? window.innerWidth : 1280
  const vh = typeof window !== 'undefined' ? window.innerHeight : 800
  const margin = 10
  const left = Math.max(margin, Math.min(props.coords.left, vw - PANEL_WIDTH - margin))
  const spaceBelow = vh - props.coords.bottom - margin
  const flipAbove = spaceBelow < 220 && props.coords.top > spaceBelow + 40
  if (flipAbove) {
    return {
      left: `${Math.round(left)}px`,
      bottom: `${Math.round(Math.max(margin, vh - props.coords.top + 6))}px`,
      width: `${PANEL_WIDTH}px`,
    }
  }
  return {
    left: `${Math.round(left)}px`,
    top: `${Math.round(Math.min(vh - 120, props.coords.bottom + 6))}px`,
    width: `${PANEL_WIDTH}px`,
  }
})

function resolveAvatar(raw?: string): string {
  if (!raw) return defaultAvatarUrl
  return resolveAvatarUrl(raw, serverEffectiveAddress.value, serverAddressReady.value) || defaultAvatarUrl
}

function handleAvatarError(event: Event): void {
  const img = event.currentTarget as HTMLImageElement | null
  if (img && img.src !== defaultAvatarUrl) {
    img.src = defaultAvatarUrl
  }
}

function splitHighlight(nickName: string): Array<{text: string; matched: boolean}> {
  const kw = trimmedQuery.value
  if (!kw) return [{text: nickName, matched: false}]
  const lowerName = nickName.toLowerCase()
  const lowerKw = kw.toLowerCase()
  const idx = lowerName.indexOf(lowerKw)
  if (idx < 0) return [{text: nickName, matched: false}]
  const parts: Array<{text: string; matched: boolean}> = []
  if (idx > 0) parts.push({text: nickName.slice(0, idx), matched: false})
  parts.push({text: nickName.slice(idx, idx + kw.length), matched: true})
  if (idx + kw.length < nickName.length) parts.push({text: nickName.slice(idx + kw.length), matched: false})
  return parts
}

function clearSearchTimer(): void {
  if (debounceTimer) {
    clearTimeout(debounceTimer)
    debounceTimer = null
  }
}

function resetRemoteState(): void {
  clearSearchTimer()
  searchSeq += 1
  remoteItems.value = []
  remotePage.value = 1
  remoteHasMore.value = false
  remoteLoadedKeyword.value = ''
  loading.value = false
  loadingMore.value = false
  searchError.value = ''
}

// =============== 防抖与触底懒加载远端昵称检索 ===============
async function runRemoteSearch(keyword: string, page: number, append: boolean): Promise<void> {
  const seq = ++searchSeq
  if (append) {
    loadingMore.value = true
  } else {
    loading.value = true
    searchError.value = ''
  }
  try {
    const res = await searchForumMentionUsers({
      keyword,
      postId: props.postId > 0 ? props.postId : 0,
      page,
      pageSize: SEARCH_PAGE_SIZE,
    })
    if (seq !== searchSeq || !props.open || trimmedQuery.value !== keyword) return
    searchUnsupported.value = false
    const incoming = res.list ?? []
    if (append) {
      const seen = new Set(remoteItems.value.map((item) => item.userId))
      remoteItems.value = [...remoteItems.value, ...incoming.filter((item) => !seen.has(item.userId))]
    } else {
      remoteItems.value = incoming
      activeIndex.value = 0
    }
    remotePage.value = res.page || page
    remoteHasMore.value = Boolean(res.hasMore)
    remoteLoadedKeyword.value = keyword
  } catch (error) {
    if (seq !== searchSeq || !props.open) return
    if (error instanceof ForumError && error.reason === 'unsupported') {
      searchUnsupported.value = true
      searchError.value = ''
      remoteHasMore.value = false
      return
    }
    searchError.value = formatErrorMessage(error)
  } finally {
    if (seq === searchSeq) {
      loading.value = false
      loadingMore.value = false
    }
  }
}

watch(
  () => [props.open, trimmedQuery.value, props.postId] as const,
  ([open, keyword]) => {
    activeIndex.value = 0
    if (!open) {
      resetRemoteState()
      return
    }
    if (!keyword) {
      resetRemoteState()
      return
    }
    clearSearchTimer()
    searchError.value = ''
    debounceTimer = setTimeout(() => {
      debounceTimer = null
      void runRemoteSearch(keyword, 1, false)
    }, SEARCH_DEBOUNCE_MS)
  },
  {immediate: true},
)

watch(displayItems, (items) => {
  if (!items.length) {
    activeIndex.value = 0
  } else if (activeIndex.value >= items.length) {
    activeIndex.value = items.length - 1
  }
})

function scrollActiveItemIntoView(): void {
  void nextTick(() => {
    const container = listRef.value
    if (!container) return
    const target = container.querySelector<HTMLElement>(`[data-mention-index="${activeIndex.value}"]`)
    target?.scrollIntoView({block: 'nearest'})
  })
}

function handleListScroll(): void {
  const el = listRef.value
  const kw = trimmedQuery.value
  if (!el || !kw || !remoteHasMore.value || loading.value || loadingMore.value || searchUnsupported.value) return
  if (el.scrollTop + el.clientHeight >= el.scrollHeight - 28) {
    void runRemoteSearch(kw, remotePage.value + 1, true)
  }
}

function handleSelectCandidate(candidate: ForumMentionCandidate): void {
  emit('select', candidate)
}

// 说明：由编辑器 ProseMirror 键盘钩子调用，在浮层打开且非 IME 组词期间接管导航与确认快捷键。
function handleKeyDown(event: KeyboardEvent): boolean {
  if (!props.open) return false
  const items = displayItems.value
  if (event.key === 'ArrowDown') {
    if (!items.length) return false
    event.preventDefault()
    activeIndex.value = (activeIndex.value + 1) % items.length
    scrollActiveItemIntoView()
    return true
  }
  if (event.key === 'ArrowUp') {
    if (!items.length) return false
    event.preventDefault()
    activeIndex.value = (activeIndex.value - 1 + items.length) % items.length
    scrollActiveItemIntoView()
    return true
  }
  if (event.key === 'Enter' || event.key === 'Tab') {
    const chosen = items[activeIndex.value]
    if (!chosen) return false
    event.preventDefault()
    handleSelectCandidate(chosen)
    return true
  }
  if (event.key === 'Escape') {
    event.preventDefault()
    emit('close')
    return true
  }
  return false
}

defineExpose({handleKeyDown})

onBeforeUnmount(() => {
  clearSearchTimer()
  searchSeq += 1
})
</script>

<template>
  <!-- ~ 内联 @ 用户昵称检索浮层 -->
  <!-- * 说明：紧贴光标弹出候选用户列表，空关键词零请求展示本帖参与者，输入关键词后防抖懒加载服务端昵称检索 -->
  <!-- * 交互：支持键盘上下切换、Enter/Tab 确认与触底加载更多；鼠标点击阻止失焦确保准确替换当前 @ 区间 -->
  <!-- * 依赖：searchForumMentionUsers、localParticipants 与 ForumMentionNode 触发坐标 -->
  <!-- * 边界：超出视口底部自动向上翻转；旧服务端不支持检索接口时仅展示本地参与者并给出提示 -->
  <Teleport to="body">
    <div
      v-if="open"
      ref="panelRef"
      class="forum-mention-picker"
      :style="panelStyle"
      role="listbox"
      aria-label="选择要提及的用户"
      @mousedown.prevent
    >
      <div
        ref="listRef"
        class="picker-body"
        :style="{maxHeight: `${PANEL_MAX_HEIGHT}px`}"
        @scroll.passive="handleListScroll"
      >
        <div
          v-if="displayItems.length > 0 || selectedUserIds.length >= maxMentions"
          class="picker-caption"
        >
          <span class="picker-caption-text">
            <template v-if="!trimmedQuery">本帖参与 · 输入昵称可搜全站</template>
            <template v-else-if="searchUnsupported">仅匹配本帖参与者</template>
            <template v-else>匹配用户</template>
          </span>
          <span
            v-if="selectedUserIds.length >= maxMentions"
            class="picker-limit-note type-mono"
          >
            {{ selectedUserIds.length }}/{{ maxMentions }}
          </span>
        </div>

        <div v-if="!trimmedQuery && displayItems.length === 0" class="picker-state">
          <span>输入昵称搜索社区用户</span>
        </div>

        <template v-else-if="displayItems.length > 0">
          <button
            v-for="(item, idx) in displayItems"
            :key="item.userId"
            type="button"
            role="option"
            :aria-selected="idx === activeIndex"
            :data-mention-index="idx"
            class="picker-option"
            :class="{'is-active': idx === activeIndex}"
            @mouseenter="activeIndex = idx"
            @click="handleSelectCandidate(item)"
          >
            <img
              class="picker-avatar"
              :src="resolveAvatar(item.avatar)"
              alt=""
              loading="lazy"
              @error="handleAvatarError"
            />
            <span class="picker-main">
              <span class="picker-name">
                <template v-for="(seg, segIdx) in splitHighlight(item.nickName)" :key="segIdx">
                  <mark v-if="seg.matched" class="picker-mark">{{ seg.text }}</mark>
                  <template v-else>{{ seg.text }}</template>
                </template>
              </span>
              <UserTitleBadge
                v-if="item.equippedTitle"
                :title="item.equippedTitle"
                size="xs"
                :rich-tooltip="false"
              />
            </span>
            <span class="picker-trailing">
              <span v-if="item.isPostAuthor" class="picker-role is-op">楼主</span>
              <span v-else-if="item.isParticipant" class="picker-role">本帖</span>
              <Check v-if="selectedSet.has(item.userId)" :size="13" class="picker-picked" aria-hidden="true" />
            </span>
          </button>

          <div v-if="loading || loadingMore" class="picker-inline-status">
            <OrbitalLoader size="xs" inline label="检索中…" />
          </div>
          <div v-else-if="searchError" class="picker-inline-status is-error">
            <span>{{ searchError }}</span>
            <button type="button" class="picker-retry-btn" @click="runRemoteSearch(trimmedQuery, 1, false)">重试</button>
          </div>
        </template>

        <div v-else-if="loading" class="picker-state">
          <OrbitalLoader size="xs" inline label="检索中…" />
        </div>

        <div v-else-if="searchError" class="picker-state is-error">
          <span>{{ searchError }}</span>
          <button type="button" class="picker-retry-btn" @click="runRemoteSearch(trimmedQuery, 1, false)">重试</button>
        </div>

        <div v-else class="picker-state">
          <span>未找到匹配用户</span>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped lang="scss">
.forum-mention-picker {
  position: fixed;
  z-index: 2600;
  display: flex;
  flex-direction: column;
  border-radius: 4px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel-elevated);
  box-shadow: 0 6px 18px rgb(0 0 0 / 0.12);
  color: var(--ds-text-primary);
  overflow: hidden;
}

:root[data-theme='dark'] .forum-mention-picker {
  box-shadow: 0 8px 24px rgb(0 0 0 / 0.45);
}

.picker-body {
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: 4px;
}

.picker-caption {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 3px 8px 5px;
  font-size: 11px;
  color: var(--ds-text-muted);
  user-select: none;
}

.picker-caption-text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.picker-limit-note {
  flex-shrink: 0;
  color: var(--ds-warning);
  font-weight: 600;
}

.picker-option {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 6px 8px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-primary);
  text-align: left;
  font: inherit;
  cursor: pointer;
  transition: background-color 90ms ease;

  &:hover {
    background: var(--ds-hover-bg);
  }

  &.is-active {
    background: var(--ds-active-bg);
  }
}

.picker-avatar {
  width: 20px;
  height: 20px;
  border-radius: 4px;
  object-fit: cover;
  flex-shrink: 0;
  background: var(--ds-bg-panel);
}

.picker-main {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  flex: 1;
}

.picker-name {
  font-size: 13px;
  font-weight: 500;
  line-height: 1.35;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.picker-mark {
  padding: 0;
  background: transparent;
  color: var(--ds-brand);
  font-weight: 700;
}

.picker-trailing {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  flex-shrink: 0;
  margin-left: auto;
}

.picker-role {
  flex-shrink: 0;
  font-size: 11px;
  line-height: 1;
  color: var(--ds-text-muted);

  &.is-op {
    color: var(--ds-text-secondary);
    font-weight: 500;
  }
}

.picker-picked {
  flex-shrink: 0;
  color: var(--ds-brand);
}

.picker-state {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 14px 10px;
  font-size: 12px;
  color: var(--ds-text-muted);
  text-align: center;

  &.is-error {
    color: var(--ds-error);
  }
}

.picker-inline-status {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 6px 8px;
  font-size: 11.5px;
  color: var(--ds-text-muted);

  &.is-error {
    color: var(--ds-error);
  }
}

.picker-retry-btn {
  padding: 1px 6px;
  border: 1px solid var(--ds-border-default);
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-primary);
  font: inherit;
  font-size: 11px;
  cursor: pointer;
  transition: background-color 120ms ease;

  &:hover {
    background: var(--ds-hover-bg);
  }
}
</style>
