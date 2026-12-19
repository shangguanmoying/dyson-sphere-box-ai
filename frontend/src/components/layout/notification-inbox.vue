<script setup lang="ts">
import {
  ArrowUpRight,
  AtSign,
  Award,
  CheckCircle2,
  ChevronDown,
  CircleAlert,
  ClipboardCheck,
  Clock3,
  Flag,
  Mail,
  MailX,
  MessageSquare,
  ShieldAlert,
  ShieldCheck,
  SlidersHorizontal,
  Sparkles,
} from '@lucide/vue'
import {useMessage} from 'naive-ui'
import {computed, onBeforeUnmount, onMounted, reactive, ref, watch} from 'vue'
import {isNavigationFailure, NavigationFailureType, useRouter} from 'vue-router'
import type {forum as forumModels} from '../../../wailsjs/go/models'
import {useNotifications} from '../../composables/useNotifications'
import {usePageAnimations} from '../../composables/usePageAnimations'
import {accountSessionKey, defaultAvatarUrl, resolveAvatarUrl} from '../../pages/services/account'
import {loadServerAddress, serverAddressReady, serverEffectiveAddress} from '../../pages/services/server'
import {reopenFeedbackDeepLink} from '../../services/feedback'
import {fetchForumPublicationReview, forumReviewTarget} from '../../services/forum'
import type {InboxEntry} from '../../services/notifications'
import {formatDate, formatErrorMessage} from '../../utils/format'
import {isForumPublicationReview} from '../../utils/notification-inbox-compat'
import {
  buildInboxOrbitView,
  formatInboxCompactTime,
  formatInboxFullTime,
  isCoCreatorEntry,
  resolveInboxCategoryLabel,
  resolveInboxSnippet,
  resolveInboxTone,
  type InboxEntryTone,
  type InboxOrbitView,
} from '../../utils/notification-inbox'
import OrbitalLoader from '../common/orbital-loader.vue'
import NotificationFeed from './notification-feed.vue'

interface InlineReviewState {
  loading: boolean
  data: forumModels.PublicationReview | null
  error: string
  token: number
}

const emit = defineEmits<{
  (event: 'navigate'): void
}>()
const router = useRouter()
const message = useMessage()
const {pageAnimationsEnabled} = usePageAnimations()
const {inbox, listRevision, hasMore, moreError, listLoading, listError, actionError, refresh, loadMore, markRead} = useNotifications()

// =============== 站内信手风琴展开状态 ===============
// 说明：同一时间仅展开一条站内信；点击未读条目时立即展开并自动提交已读回执，不额外提供标读按钮。
const expandedID = ref('')
const reviewStates = reactive<Record<string, InlineReviewState>>({})
const failedActorAvatars = reactive<Record<string, boolean>>({})
let reviewSeq = 0
let scrollTimer: ReturnType<typeof setTimeout> | undefined

const isUnread = (entry: InboxEntry): boolean => !entry.readAt && !entry.recalledAt
const isExpanded = (entry: InboxEntry): boolean => !entry.recalledAt && expandedID.value === entry.ID
const panelID = (entry: InboxEntry): string => `inbox-entry-panel-${entry.ID}`

// 展开前即按已拉取的审核结果、结构化动作或业务语义确定条目色系，展开后再与接口权威状态保持一致。
const entryTone = (entry: InboxEntry): InboxEntryTone => resolveInboxTone(entry, getReviewState(entry)?.data?.status)

const entryIcon = (entry: InboxEntry) => {
  if (entry.recalledAt) return MailX
  const tone = entryTone(entry)
  if (isCoCreatorEntry(entry)) {
    if (entry.detail?.action === 'update') return SlidersHorizontal
    if (tone === 'rejected') return ShieldAlert
    return Award
  }
  if (entry.templateCode === 'box_forum_post_featured') return Sparkles
  if (entry.templateCode === 'box_forum_title_changed' || entry.bizType === 'forum.title') {
    return tone === 'rejected' ? ShieldAlert : Award
  }
  if (
    entry.templateCode === 'box_account_mute_changed'
    || entry.templateCode === 'box_account_status_changed'
    || entry.templateCode === 'box_forum_content_moderated'
    || entry.bizType === 'community.mute'
    || entry.bizType === 'community.account'
    || entry.bizType === 'forum.moderation'
  ) {
    return tone === 'approved' ? ShieldCheck : ShieldAlert
  }
  if (entry.templateCode === 'box_forum_report_handled' || entry.bizType === 'forum.report') return Flag
  if (isForumPublicationReview(entry)) {
    if (tone === 'rejected') return CircleAlert
    if (tone === 'approved') return CheckCircle2
    if (tone === 'pending') return Clock3
    return ClipboardCheck
  }
  if (entry.bizType === 'forum.post.mention' || entry.bizType === 'forum.reply.mention') return AtSign
  if (entry.bizType === 'forum.reply' || entry.bizType === 'forum.post' || entry.bizType === 'feedback') return MessageSquare
  if (tone === 'rejected') return CircleAlert
  if (tone === 'approved') return CheckCircle2
  if (tone === 'pending') return Clock3
  return Mail
}

const bizLabel = (entry: InboxEntry): string => resolveInboxCategoryLabel(entry)
const entrySnippet = (entry: InboxEntry): string => resolveInboxSnippet(entry)
const formatTime = (value: string): string => formatInboxFullTime(value)
const formatCompactTime = (value: string): string => formatInboxCompactTime(value)

// 缓存列表的展开投影；审核详情返回说明后合并重复的历史正文说明。
const projectOrbitView = (entry: InboxEntry): InboxOrbitView => buildInboxOrbitView(
  entry,
  canLoadReview(entry) ? getReviewState(entry)?.data ?? undefined : undefined,
)
const orbitViewMap = computed(() => {
  const map = new Map<string, InboxOrbitView>()
  for (const entry of inbox.value?.list ?? []) {
    map.set(entry.ID, projectOrbitView(entry))
  }
  return map
})

const getOrbitView = (entry: InboxEntry): InboxOrbitView => (
  orbitViewMap.value.get(entry.ID) ?? projectOrbitView(entry)
)

// =============== 执行人头像解析与失败隔离 ===============
// 说明：复用全站安全头像解析器，按条目与解析后地址隔离加载失败态，缺失或失败时回退盒子默认头像。
const clearFailedActorAvatars = (): void => {
  for (const key of Object.keys(failedActorAvatars)) delete failedActorAvatars[key]
}

const resolveActorAvatar = (entry: InboxEntry, raw?: string): string => {
  const resolved = resolveAvatarUrl(raw, serverEffectiveAddress.value, serverAddressReady.value)
  if (!resolved) return defaultAvatarUrl
  return failedActorAvatars[`${entry.ID}:${resolved}`] ? defaultAvatarUrl : resolved
}

const handleActorAvatarError = (entry: InboxEntry, raw?: string): void => {
  const resolved = resolveAvatarUrl(raw, serverEffectiveAddress.value, serverAddressReady.value)
  if (resolved) failedActorAvatars[`${entry.ID}:${resolved}`] = true
}

const clearReviewStates = (): void => {
  reviewSeq += 1
  for (const key of Object.keys(reviewStates)) delete reviewStates[key]
}

const prefersReducedMotion = (): boolean => (
  !pageAnimationsEnabled.value ||
  (typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches)
)

const scheduleScrollIntoView = (entryID: string, trigger: EventTarget | null): void => {
  clearTimeout(scrollTimer)
  if (!(trigger instanceof HTMLElement)) return
  const item = trigger.closest<HTMLElement>('.inbox-item')
  if (!item) return
  const reduced = prefersReducedMotion()
  scrollTimer = setTimeout(() => {
    if (expandedID.value !== entryID) return
    item.scrollIntoView({block: 'nearest', behavior: reduced ? 'auto' : 'smooth'})
  }, reduced ? 0 : 230)
}

// =============== 业务能力与审核内联查询 ===============
// 说明：合法的业务 ID 可跳转反馈星系、直达论坛帖子/指定回复或原地加载论坛审核详情；通过的审核记录支持直接前往论坛定位。
const canOpenFeedback = (entry: InboxEntry): boolean => !entry.recalledAt && entry.bizType === 'feedback' && /^[1-9]\d*$/.test(entry.bizID)
const canLoadReview = (entry: InboxEntry): boolean => !entry.recalledAt && isForumPublicationReview(entry) && /^[1-9]\d*$/.test(entry.bizID)

// 说明：解析论坛直达通知的帖子与回复坐标：兼容历史 forum.post、帖子提及 forum.post.mention 以及回复/提及 forum.reply / forum.reply.mention。
const parseForumDirectTarget = (entry: InboxEntry): {postId: number; replyId: number} | null => {
  if (entry.recalledAt) return null
  if (entry.bizType === 'forum.post' || entry.bizType === 'forum.post.mention') {
    if (!/^[1-9]\d*$/.test(entry.bizID)) return null
    const postId = Number(entry.bizID)
    return Number.isSafeInteger(postId) && postId > 0 ? {postId, replyId: 0} : null
  }
  if (entry.bizType === 'forum.reply' || entry.bizType === 'forum.reply.mention') {
    const match = /^([1-9]\d*):([1-9]\d*)$/.exec(entry.bizID)
    if (!match) return null
    const postId = Number(match[1])
    const replyId = Number(match[2])
    if (!Number.isSafeInteger(postId) || !Number.isSafeInteger(replyId) || postId <= 0 || replyId <= 0) return null
    return {postId, replyId}
  }
  return null
}

const canOpenForumDirect = (entry: InboxEntry): boolean => Boolean(parseForumDirectTarget(entry))

const getReviewState = (entry: InboxEntry): InlineReviewState | undefined => reviewStates[entry.bizID]

const hasValidApprovedTarget = (review: forumModels.PublicationReview): boolean => {
  if (review.status !== 'approved') return false
  const replyId = review.targetType === 'reply' ? review.targetId : 0
  return Number.isSafeInteger(review.postId) && review.postId > 0 &&
    (review.targetType === 'post' || (Number.isSafeInteger(replyId) && replyId > 0))
}

const canNavigateApprovedReview = (entry: InboxEntry): boolean => {
  if (!canLoadReview(entry)) return false
  const data = getReviewState(entry)?.data
  return !!data && hasValidApprovedTarget(data)
}

const reviewStatusLabel = (status: string): string => {
  if (status === 'approved') return '审核已通过'
  if (status === 'rejected') return '审核未通过'
  return '审核中'
}

const reviewStatusIcon = (status: string) => {
  if (status === 'approved') return CheckCircle2
  if (status === 'rejected') return CircleAlert
  return Clock3
}

const reviewToneClass = (entry: InboxEntry): string => {
  const status = getReviewState(entry)?.data?.status
  if (status === 'approved') return 'is-approved'
  if (status === 'rejected') return 'is-rejected'
  if (status) return 'is-pending'
  return ''
}

const itemToneClass = (entry: InboxEntry): string => {
  const tone = entryTone(entry)
  if (tone === 'neutral') return ''
  return `is-toned is-tone-${tone}`
}

// 展开论坛审核站内信时懒加载审核结果，避免再关闭抽屉弹出二级弹窗；切号或过期响应自动丢弃。
async function loadReview(entry: InboxEntry, force = false): Promise<void> {
  if (!canLoadReview(entry)) return
  const sessionKey = accountSessionKey.value
  if (!sessionKey) return
  const existing = reviewStates[entry.bizID]
  if (!force && existing && (existing.loading || existing.data)) return
  const token = ++reviewSeq
  reviewStates[entry.bizID] = {
    loading: true,
    data: force ? null : (existing?.data ?? null),
    error: '',
    token,
  }
  try {
    const review = await fetchForumPublicationReview(entry.bizID)
    if (accountSessionKey.value !== sessionKey || reviewStates[entry.bizID]?.token !== token) return
    if (review.status === 'approved' && !hasValidApprovedTarget(review)) {
      reviewStates[entry.bizID] = {loading: false, data: null, error: '审核已通过，但无法定位发布内容。', token}
      return
    }
    reviewStates[entry.bizID] = {loading: false, data: review, error: '', token}
  } catch (cause) {
    if (accountSessionKey.value !== sessionKey || reviewStates[entry.bizID]?.token !== token) return
    reviewStates[entry.bizID] = {loading: false, data: null, error: formatErrorMessage(cause), token}
  }
}

// 点击条目时原地展开或收起；首次展开未读消息即刻自动标读，论坛审核类同步懒加载审核结果。
function toggleEntry(entry: InboxEntry, event: MouseEvent): void {
  if (entry.recalledAt) return
  if (expandedID.value === entry.ID) {
    clearTimeout(scrollTimer)
    expandedID.value = ''
    return
  }
  expandedID.value = entry.ID
  if (isUnread(entry)) void markRead(entry)
  if (canLoadReview(entry)) void loadReview(entry)
  scheduleScrollIntoView(entry.ID, event.currentTarget)
}

// 打开反馈星系深链，无论同页还是跨页导航均同步推进重开信号，确保再次打开同一颗星必然命中。
async function openFeedback(entry: InboxEntry): Promise<void> {
  if (!canOpenFeedback(entry) || !accountSessionKey.value) return
  const key = accountSessionKey.value
  try {
    const failure = await router.push({name: '/community/feedback', query: {star: entry.bizID}})
    if (accountSessionKey.value !== key) return
    if (failure && !isNavigationFailure(failure, NavigationFailureType.duplicated)) throw failure
    reopenFeedbackDeepLink()
    emit('navigate')
  } catch {
    if (accountSessionKey.value === key) message.error('无法打开反馈详情，请重试。')
  }
}

// 审核通过的帖子或回复直接导航到社区论坛并定位目标内容。
async function openApprovedForumTarget(entry: InboxEntry): Promise<void> {
  const review = getReviewState(entry)?.data
  const key = accountSessionKey.value
  if (!review || !key || !hasValidApprovedTarget(review)) return
  const replyId = review.targetType === 'reply' ? review.targetId : 0
  try {
    const failure = await router.push({name: '/community/forum'})
    if (accountSessionKey.value !== key) return
    if (failure && !isNavigationFailure(failure, NavigationFailureType.duplicated)) throw failure
    forumReviewTarget.value = {sessionKey: key, postId: review.postId, replyId}
    emit('navigate')
  } catch {
    if (accountSessionKey.value === key) message.error('无法打开论坛，请重试。')
  }
}

// 论坛提及与回复类站内信直达对应帖子，并按需定位高亮指定回复（支持主楼与二级子回复）。
async function openForumDirectTarget(entry: InboxEntry): Promise<void> {
  const target = parseForumDirectTarget(entry)
  const key = accountSessionKey.value
  if (!target || !key) return
  try {
    const failure = await router.push({name: '/community/forum'})
    if (accountSessionKey.value !== key) return
    if (failure && !isNavigationFailure(failure, NavigationFailureType.duplicated)) throw failure
    forumReviewTarget.value = {sessionKey: key, postId: target.postId, replyId: target.replyId}
    emit('navigate')
  } catch {
    if (accountSessionKey.value === key) message.error('无法打开论坛，请重试。')
  }
}

// =============== 会话与列表同步 ===============
// 说明：切换账号或服务器地址时清空展开态、审核缓存与头像失败态；刷新列表后同步失效审核缓存，已撤回或消失的条目自动收起。
watch(accountSessionKey, () => {
  clearTimeout(scrollTimer)
  expandedID.value = ''
  clearReviewStates()
  clearFailedActorAvatars()
})

watch(serverEffectiveAddress, () => {
  clearFailedActorAvatars()
})

watch(inbox, (current) => {
  if (!expandedID.value) return
  const active = current?.list.find((entry) => entry.ID === expandedID.value)
  if (!active || active.recalledAt) expandedID.value = ''
})

watch(listRevision, (revision, previous) => {
  if (!revision || revision === previous) return
  clearReviewStates()
  clearFailedActorAvatars()
  if (!expandedID.value) return
  const active = inbox.value?.list.find((entry) => entry.ID === expandedID.value)
  if (active && canLoadReview(active)) void loadReview(active, true)
})

onMounted(() => {
  void loadServerAddress()
})

onBeforeUnmount(() => {
  clearTimeout(scrollTimer)
})
</script>

<template>
  <div class="inbox-panel">
    <!-- ~ 站内信手风琴列表 -->
    <!-- * 说明：采用左侧轨道连接线方案，点击条目在原地向下平滑展开完整正文与审核详情 -->
    <!-- * 交互：单条互斥展开；点击未读条目自动标记已读，无需手动点击标读按钮 -->
    <!-- * 依赖：账号收件箱、自动标读、论坛审核详情接口与反馈星系深链 -->
    <!-- * 边界：已撤回条目禁用展开；收起区使用 inert 阻止键盘误入；无业务跳转时不渲染空操作区 -->
    <NotificationFeed
      :loading="listLoading"
      :error="listError"
      :empty="!inbox?.list.length"
      empty-label="暂无站内信"
      :has-more="hasMore"
      :more-error="moreError"
      @more="loadMore"
      @retry="refresh()"
    >
      <li
        v-for="entry in inbox?.list"
        :key="entry.ID"
        class="inbox-item"
        :class="[
          {'is-unread': isUnread(entry), 'is-expanded': isExpanded(entry), 'is-recalled': !!entry.recalledAt},
          itemToneClass(entry),
        ]"
      >
        <button
          type="button"
          class="notification-row inbox-row-trigger"
          :disabled="!!entry.recalledAt"
          :aria-expanded="entry.recalledAt ? undefined : isExpanded(entry)"
          :aria-controls="entry.recalledAt ? undefined : panelID(entry)"
          @click="toggleEntry(entry, $event)"
        >
          <span class="notification-row-icon inbox-row-icon" aria-hidden="true">
            <component :is="entryIcon(entry)" :size="18" :stroke-width="1.7" />
            <span v-if="!entry.recalledAt" class="notification-row-dot inbox-row-dot" :class="{'is-hidden': !isUnread(entry)}" />
          </span>
          <span class="notification-row-content">
            <span class="notification-row-heading">
              <span class="notification-row-title">{{ entry.recalledAt ? '消息已撤回' : entry.title }}</span>
              <time
                v-if="entry.recalledAt || !isExpanded(entry)"
                class="notification-row-time"
                :datetime="entry.createdAt"
                :title="formatTime(entry.createdAt)"
              >{{ formatDate(entry.createdAt) }}</time>
              <ChevronDown v-if="!entry.recalledAt" class="inbox-row-chevron" :size="14" :stroke-width="2" aria-hidden="true" />
            </span>
            <span v-if="!entry.recalledAt" class="inbox-row-subline">
              <span class="notification-row-meta inbox-row-snippet" :aria-hidden="isExpanded(entry)">{{ entrySnippet(entry) }}</span>
              <span class="inbox-row-expanded-meta" :aria-hidden="!isExpanded(entry)">
                <span class="inbox-biz-label">{{ bizLabel(entry) }}</span>
                <span v-if="formatCompactTime(entry.createdAt)" class="inbox-meta-sep" aria-hidden="true">·</span>
                <time
                  v-if="formatCompactTime(entry.createdAt)"
                  class="type-display"
                  :datetime="entry.createdAt"
                  :title="formatTime(entry.createdAt)"
                >{{ formatCompactTime(entry.createdAt) }}</time>
              </span>
            </span>
            <span v-if="isUnread(entry)" class="sr-only">未读</span>
          </span>
        </button>

        <!-- ~ 节点星轨展开内容 -->
        <!-- * 说明：以左侧 1px 渐变星轨串联主文结论（实心点）、关联对象/原因（菱形节点）、操作人落款（终端环节点）与审核详情 -->
        <!-- * 交互：CSS Grid 高度展开配合节点缩放就位，支持快速点击打断重定目标 -->
        <!-- * 依赖：expandedID、orbitViewMap、reviewStates 与业务跳转校验 -->
        <!-- * 边界：收起时 inert 隔离焦点；无结构化明细的历史消息仅渲染主文节点；减弱动态时关闭位移与缩放 -->
        <div
          v-if="!entry.recalledAt"
          :id="panelID(entry)"
          class="inbox-collapse"
          :inert="!isExpanded(entry)"
          :aria-hidden="!isExpanded(entry)"
        >
          <div class="inbox-collapse-inner">
            <div class="inbox-detail">
              <div
                v-if="getOrbitView(entry).leadText || getOrbitView(entry).target || getOrbitView(entry).reason || getOrbitView(entry).hasSignoffNode || canLoadReview(entry)"
                class="inbox-orbit-timeline"
              >
                <div v-if="getOrbitView(entry).leadText" class="inbox-orbit-node is-lead">
                  <p class="inbox-entry-body">{{ getOrbitView(entry).leadText }}</p>
                </div>

                <div v-if="getOrbitView(entry).target" class="inbox-orbit-node is-target">
                  <div class="inbox-orbit-field">
                    <span class="inbox-orbit-label">{{ getOrbitView(entry).target!.label }}</span>
                    <p class="inbox-orbit-target-text">{{ getOrbitView(entry).target!.value }}</p>
                  </div>
                </div>

                <div v-if="getOrbitView(entry).reason" class="inbox-orbit-node is-reason">
                  <div class="inbox-orbit-field">
                    <span class="inbox-orbit-label">{{ getOrbitView(entry).reason!.label }}</span>
                    <p class="inbox-orbit-reason-text">{{ getOrbitView(entry).reason!.value }}</p>
                  </div>
                </div>

                <div v-if="getOrbitView(entry).hasSignoffNode" class="inbox-orbit-node is-signoff">
                  <div class="inbox-orbit-signoff">
                    <span v-if="getOrbitView(entry).actor" class="inbox-orbit-actor">
                      <img
                        class="inbox-orbit-avatar"
                        :src="resolveActorAvatar(entry, getOrbitView(entry).actor!.avatarSource)"
                        alt=""
                        loading="lazy"
                        referrerpolicy="no-referrer"
                        @error="handleActorAvatarError(entry, getOrbitView(entry).actor!.avatarSource)"
                      />
                      <span class="inbox-orbit-actor-name">{{ getOrbitView(entry).actor!.name }}</span>
                      <span class="inbox-orbit-actor-role">{{ getOrbitView(entry).actor!.roleCaption }}</span>
                    </span>
                    <span
                      v-if="getOrbitView(entry).badge"
                      class="inbox-orbit-chip"
                      :class="{
                        'is-danger': getOrbitView(entry).badge!.emphasis === 'danger',
                        'type-display': getOrbitView(entry).badge!.emphasis === 'tabular',
                      }"
                      :title="getOrbitView(entry).badge!.title"
                    >{{ getOrbitView(entry).badge!.label }}</span>
                  </div>
                </div>

                <div v-if="canLoadReview(entry)" class="inbox-orbit-node is-review">
                  <div class="inbox-review-panel" :class="reviewToneClass(entry)">
                    <div v-if="getReviewState(entry)?.loading" class="inbox-review-loading">
                      <OrbitalLoader size="xs" inline label="正在读取审核详情…" />
                    </div>
                    <div v-else-if="getReviewState(entry)?.error" class="inbox-review-error" role="alert">
                      <CircleAlert :size="14" class="inbox-review-icon" aria-hidden="true" />
                      <span class="inbox-review-error-text">{{ getReviewState(entry)?.error }}</span>
                      <button type="button" class="inbox-inline-retry" @click="loadReview(entry, true)">重试</button>
                    </div>
                    <template v-else-if="getReviewState(entry)?.data">
                      <div class="inbox-review-head">
                        <component :is="reviewStatusIcon(getReviewState(entry)!.data!.status)" :size="14" class="inbox-review-icon" aria-hidden="true" />
                        <span class="inbox-review-status">{{ reviewStatusLabel(getReviewState(entry)!.data!.status) }}</span>
                      </div>
                      <p v-if="getReviewState(entry)!.data!.reason?.trim()" class="inbox-review-reason">{{ getReviewState(entry)!.data!.reason }}</p>
                      <p v-else-if="getReviewState(entry)!.data!.status === 'rejected' && !getOrbitView(entry).reason" class="inbox-review-reason is-muted">未附带具体审核说明。</p>
                    </template>
                  </div>
                </div>
              </div>

              <div v-if="canOpenFeedback(entry) || canNavigateApprovedReview(entry) || canOpenForumDirect(entry)" class="inbox-entry-actions">
                <n-button
                  v-if="canNavigateApprovedReview(entry)"
                  secondary
                  size="small"
                  icon-placement="right"
                  class="inbox-action-btn"
                  @click="openApprovedForumTarget(entry)"
                >
                  前往论坛查看
                  <template #icon><ArrowUpRight :size="14" aria-hidden="true" /></template>
                </n-button>
                <n-button
                  v-else-if="canOpenForumDirect(entry)"
                  secondary
                  size="small"
                  icon-placement="right"
                  class="inbox-action-btn"
                  @click="openForumDirectTarget(entry)"
                >
                  前往论坛查看
                  <template #icon><ArrowUpRight :size="14" aria-hidden="true" /></template>
                </n-button>
                <n-button
                  v-else-if="canOpenFeedback(entry)"
                  secondary
                  size="small"
                  icon-placement="right"
                  class="inbox-action-btn"
                  @click="openFeedback(entry)"
                >
                  前往反馈星系
                  <template #icon><ArrowUpRight :size="14" aria-hidden="true" /></template>
                </n-button>
              </div>
            </div>
          </div>
        </div>
      </li>
    </NotificationFeed>
    <p v-if="actionError" class="inbox-action-error" role="alert">{{ actionError }}</p>
  </div>
</template>

<style scoped lang="scss">
.inbox-panel {
  --inbox-ease-out: cubic-bezier(0.23, 1, 0.32, 1);
  display: flex;
  min-height: 0;
  flex: 1 1 0;
  flex-direction: column;
}

.inbox-item {
  --inbox-accent: var(--ds-brand);
  --inbox-accent-border: var(--ds-border-default);
  --inbox-accent-bg: var(--ds-active-bg);
  --inbox-row-wash: var(--ds-hover-bg);
  position: relative;
}

.inbox-item.is-tone-rejected {
  --inbox-accent: var(--ds-error);
  --inbox-accent-border: var(--ds-error-border);
  --inbox-accent-bg: var(--ds-error-bg);
  --inbox-row-wash: color-mix(in srgb, var(--ds-error-bg) 52%, transparent);
}

.inbox-item.is-tone-approved {
  --inbox-accent: var(--ds-success);
  --inbox-accent-border: var(--ds-success-border);
  --inbox-accent-bg: var(--ds-success-bg);
  --inbox-row-wash: color-mix(in srgb, var(--ds-success-bg) 50%, transparent);
}

.inbox-item.is-tone-pending {
  --inbox-accent: var(--ds-warning);
  --inbox-accent-border: var(--ds-warning-border);
  --inbox-accent-bg: var(--ds-warning-bg);
  --inbox-row-wash: color-mix(in srgb, var(--ds-warning-bg) 50%, transparent);
}

.inbox-item.is-tone-feedback {
  --inbox-accent: var(--ds-brand);
  --inbox-accent-border: var(--ds-border-strong);
  --inbox-accent-bg: var(--ds-active-bg);
  --inbox-row-wash: var(--ds-hover-bg);
}

.inbox-panel .inbox-item .inbox-row-trigger {
  align-items: flex-start;
  padding-top: 11px;
  padding-bottom: 11px;
}

// 展开态保持行头通透无色块隔断，让图标外环与下方节点星轨自然衔接。
.inbox-panel .inbox-item.is-expanded .inbox-row-trigger {
  background: transparent;
}

@media (hover: hover) and (pointer: fine) {
  .inbox-panel .inbox-item.is-expanded .inbox-row-trigger:hover:not(:disabled) {
    background: var(--ds-hover-bg);
  }

  .inbox-panel .inbox-item.is-toned .inbox-row-trigger:hover:not(:disabled) {
    background: var(--inbox-row-wash);
  }

  .inbox-panel .inbox-item.is-toned .inbox-row-trigger:hover:not(:disabled) .inbox-row-chevron {
    color: var(--inbox-accent);
  }
}

.inbox-panel .inbox-item .inbox-row-icon {
  margin-top: 1px;
}

// 展开时在圆形图标外缘浮现 1px 极细同心星环，作为节点星轨的起点锚定。
.inbox-panel .inbox-item .inbox-row-icon::after {
  content: '';
  position: absolute;
  inset: -4px;
  border: 1px solid color-mix(in srgb, var(--inbox-accent-border) 50%, transparent);
  border-radius: 50%;
  opacity: 0;
  transform: scale(0.88);
  pointer-events: none;
  transition:
    opacity 200ms var(--inbox-ease-out),
    transform 220ms var(--inbox-ease-out),
    border-color 200ms ease;
}

.inbox-panel .inbox-item.is-expanded .inbox-row-icon::after {
  opacity: 1;
  transform: scale(1);
}

// 展开前即呈现对应业务/审核色系；已读收起态略微收敛边框对比，未读或展开态保持清晰高亮。
.inbox-panel .inbox-item.is-toned .inbox-row-icon {
  border-color: color-mix(in srgb, var(--inbox-accent-border) 72%, transparent);
  background: color-mix(in srgb, var(--inbox-accent-bg) 78%, transparent);
  color: var(--inbox-accent);
}

.inbox-panel .inbox-item.is-toned.is-unread .inbox-row-icon,
.inbox-panel .inbox-item.is-expanded .inbox-row-icon {
  border-color: var(--inbox-accent-border);
  background: var(--inbox-accent-bg);
  color: var(--inbox-accent);
}

.inbox-panel .inbox-item .inbox-row-dot {
  transform: scale(1);
  opacity: 1;
  transition:
    transform 180ms var(--inbox-ease-out),
    opacity 160ms ease,
    background-color 180ms ease;
}

.inbox-panel .inbox-item.is-toned .inbox-row-dot {
  background: var(--inbox-accent);
}

.inbox-panel .inbox-item .inbox-row-dot.is-hidden {
  transform: scale(0.5);
  opacity: 0;
  pointer-events: none;
}

.inbox-panel .inbox-item.is-toned .inbox-biz-label {
  color: var(--inbox-accent);
  font-weight: 600;
}

.inbox-panel .notification-row-heading .notification-row-time {
  margin-inline-start: auto;
}

.inbox-row-chevron {
  flex: none;
  align-self: center;
  margin-inline-start: auto;
  color: var(--ds-text-muted);
  transition:
    transform 200ms var(--inbox-ease-out),
    color 160ms ease;
}

.inbox-panel .notification-row-heading .notification-row-time + .inbox-row-chevron {
  margin-inline-start: 0;
}

.inbox-item.is-expanded .inbox-row-chevron {
  color: var(--inbox-accent);
  transform: rotate(180deg);
}

.inbox-panel .inbox-item.is-expanded .notification-row-title {
  white-space: normal;
  overflow-wrap: anywhere;
}

// 摘要与展开元信息共享同一网格单元，避免行头在切换瞬间发生高度抖动。
.inbox-row-subline {
  display: grid;
  min-width: 0;
}

.inbox-row-snippet,
.inbox-row-expanded-meta {
  grid-area: 1 / 1;
  min-width: 0;
  transition: opacity 150ms ease;
}

.inbox-row-snippet {
  opacity: 1;
}

.inbox-row-expanded-meta {
  display: flex;
  align-items: center;
  gap: 5px;
  overflow: hidden;
  color: var(--ds-text-muted);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  line-height: 1.5;
  white-space: nowrap;
  opacity: 0;
  pointer-events: none;
}

.inbox-row-expanded-meta time {
  overflow: hidden;
  text-overflow: ellipsis;
}

.inbox-meta-sep {
  opacity: 0.45;
}

.inbox-item.is-expanded .inbox-row-snippet {
  opacity: 0;
  pointer-events: none;
}

.inbox-item.is-expanded .inbox-row-expanded-meta {
  opacity: 1;
  pointer-events: auto;
}

// CSS Grid 高度展开：自动适应异步审核详情高度变化，且快速切换条目时可中断过渡。
.inbox-collapse {
  display: grid;
  grid-template-rows: 0fr;
  transition: grid-template-rows 220ms var(--inbox-ease-out);
}

.inbox-item.is-expanded .inbox-collapse {
  grid-template-rows: 1fr;
}

.inbox-collapse-inner {
  position: relative;
  min-height: 0;
  overflow: hidden;
}

.inbox-detail {
  padding: 6px 14px 16px calc(var(--notification-row-padding) + var(--notification-icon-size) + var(--notification-row-gap));
  transform: translateY(-4px);
  opacity: 0;
  transition:
    opacity 120ms var(--inbox-ease-out),
    transform 180ms var(--inbox-ease-out);
}

.inbox-item.is-expanded .inbox-detail {
  transform: translateY(0);
  opacity: 1;
  transition:
    opacity 190ms var(--inbox-ease-out) 30ms,
    transform 210ms var(--inbox-ease-out);
}

// =============== 节点星轨 ===============
// 说明：沿 38px 圆形图标圆心向下延展 1px 星轨，按节点类型挂靠实心点、菱形节点与终端环节点；
//       仅非末节点绘制向下连线，确保轨道精确收束于最后一个节点圆心而不产生悬空拖尾。
.inbox-orbit-timeline {
  --orbit-x: calc(-1 * (var(--notification-icon-size) / 2 + var(--notification-row-gap)));
  --orbit-gap: 11px;
  position: relative;
  display: flex;
  flex-direction: column;
  gap: var(--orbit-gap);
}

// 顶段桥接线：从图标外环下方衔接至首节点顶部。
.inbox-orbit-timeline::before {
  content: '';
  position: absolute;
  top: -6px;
  left: var(--orbit-x);
  width: 1px;
  height: 6px;
  transform: translateX(-50%);
  background: color-mix(in srgb, var(--inbox-accent-border) 84%, transparent);
  pointer-events: none;
}

.inbox-orbit-node {
  --orbit-node-y: 11px;
  position: relative;
}

.inbox-orbit-node.is-target,
.inbox-orbit-node.is-reason {
  --orbit-node-y: 7px;
}

.inbox-orbit-node.is-signoff {
  --orbit-node-y: 10px;
}

.inbox-orbit-node.is-review {
  --orbit-node-y: 16px;
}

// 节点星轨连线：非末节点贯通整段高度与间距，末节点精确收束于自身几何圆心。
.inbox-orbit-node::after {
  content: '';
  position: absolute;
  top: 0;
  left: var(--orbit-x);
  z-index: 0;
  width: 1px;
  transform: translateX(-50%);
  background: color-mix(in srgb, var(--inbox-accent-border) 64%, transparent);
  pointer-events: none;
}

.inbox-orbit-node:not(:last-child)::after {
  bottom: calc(-1 * var(--orbit-gap));
}

.inbox-orbit-node:last-child::after {
  height: var(--orbit-node-y);
  background: linear-gradient(
    180deg,
    color-mix(in srgb, var(--inbox-accent-border) 64%, transparent) 0%,
    color-mix(in srgb, var(--inbox-accent-border) 42%, transparent) 100%
  );
}

// 节点几何标记：通过背景同色外描边在轨道上留出细微呼吸间隙。
.inbox-orbit-node::before {
  content: '';
  position: absolute;
  top: var(--orbit-node-y);
  left: var(--orbit-x);
  z-index: 1;
  box-sizing: border-box;
  transform: translate(-50%, -50%) scale(0.65);
  opacity: 0;
  pointer-events: none;
  transition:
    transform 200ms var(--inbox-ease-out) 45ms,
    opacity 160ms ease 45ms,
    border-color 200ms ease,
    background-color 200ms ease;
}

.inbox-item.is-expanded .inbox-orbit-node::before {
  transform: translate(-50%, -50%) scale(1);
  opacity: 1;
}

.inbox-orbit-node.is-lead::before {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--inbox-accent);
  box-shadow: 0 0 0 3px var(--ds-bg-panel-elevated);
}

// 仅有单段正文的历史/简单站内信以空心终端环收尾，延续星轨完整性。
.inbox-orbit-node.is-lead:last-child::before {
  width: 6px;
  height: 6px;
  border: 1.5px solid var(--inbox-accent-border);
  background: var(--ds-bg-panel-elevated);
}

.inbox-orbit-node.is-target::before {
  width: 5px;
  height: 5px;
  border: 1.5px solid var(--inbox-accent-border);
  border-radius: 1px;
  background: var(--ds-bg-panel-elevated);
  box-shadow: 0 0 0 2.5px var(--ds-bg-panel-elevated);
}

.inbox-orbit-node.is-reason::before {
  width: 6px;
  height: 6px;
  border: 1.5px solid var(--inbox-accent-border);
  background: var(--ds-bg-panel-elevated);
  box-shadow: 0 0 0 2px var(--ds-bg-panel-elevated);
  transform: translate(-50%, -50%) rotate(45deg) scale(0.65);
}

.inbox-item.is-expanded .inbox-orbit-node.is-reason::before {
  transform: translate(-50%, -50%) rotate(45deg) scale(1);
}

.inbox-orbit-node.is-signoff::before {
  width: 7px;
  height: 7px;
  border: 1.5px solid var(--inbox-accent);
  border-radius: 50%;
  background: var(--inbox-accent-bg);
  box-shadow: 0 0 0 3px var(--ds-bg-panel-elevated);
}

.inbox-orbit-node.is-review::before {
  width: 6px;
  height: 6px;
  border: 1.5px solid var(--inbox-accent-border);
  border-radius: 50%;
  background: var(--ds-bg-panel-elevated);
  box-shadow: 0 0 0 2.5px var(--ds-bg-panel-elevated);
}

.inbox-entry-body {
  margin: 0;
  color: var(--ds-text-primary);
  font-size: 13px;
  line-height: 1.68;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}

.inbox-orbit-field {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.inbox-orbit-label {
  color: var(--ds-text-muted);
  font-size: 11px;
  line-height: 1.35;
  user-select: none;
}

.inbox-orbit-target-text,
.inbox-orbit-reason-text {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.65;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}

.inbox-orbit-target-text {
  color: var(--ds-text-primary);
  font-weight: 700;
}

.inbox-orbit-reason-text {
  color: var(--ds-text-secondary);
}

.inbox-orbit-signoff {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 8px;
  font-size: 12px;
  line-height: 1.5;
}

.inbox-orbit-actor {
  display: inline-flex;
  min-width: 0;
  align-items: center;
  gap: 6px;
}

// 执行人头像：与论坛作者头像共用 4px 轻圆角，附极细语义描边并在加载失败时回退盒子默认头像。
.inbox-orbit-avatar {
  display: block;
  width: 20px;
  height: 20px;
  flex: none;
  border: 1px solid color-mix(in srgb, var(--inbox-accent-border) 55%, var(--ds-border-subtle));
  border-radius: 4px;
  background: var(--ds-bg-panel);
  object-fit: cover;
  user-select: none;
}

.inbox-orbit-actor-name {
  min-width: 0;
  color: var(--ds-text-primary);
  font-weight: 700;
  overflow-wrap: anywhere;
}

.inbox-orbit-actor-role {
  flex: none;
  color: var(--ds-text-muted);
  font-size: 11px;
}

.inbox-orbit-chip {
  display: inline-flex;
  align-items: center;
  padding: 1px 6px;
  border: 1px solid color-mix(in srgb, var(--inbox-accent-border) 52%, transparent);
  border-radius: 3px;
  background: color-mix(in srgb, var(--inbox-accent-bg) 72%, transparent);
  color: var(--inbox-accent);
  font-size: 11px;
  font-weight: 600;
  line-height: 1.45;
  white-space: nowrap;
}

.inbox-orbit-chip.is-danger {
  border-color: var(--ds-error-border);
  background: var(--ds-error-bg);
  color: var(--ds-error);
  font-weight: 700;
}

.inbox-entry-actions:first-child {
  margin-top: 0;
}

.inbox-review-panel {
  margin-top: 0;
  padding: 9px 11px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 4px;
  background: var(--ds-bg-panel);
  font-size: 12px;
  line-height: 1.65;
  transition: border-color 180ms ease, background-color 180ms ease;
}

.inbox-review-panel.is-rejected {
  border-color: var(--ds-error-border);
  background: var(--ds-error-bg);
}

.inbox-review-panel.is-approved {
  border-color: var(--ds-success-border);
  background: var(--ds-success-bg);
}

.inbox-review-panel.is-pending {
  border-color: var(--ds-warning-border);
  background: var(--ds-warning-bg);
}

.inbox-review-loading,
.inbox-review-head,
.inbox-review-error {
  display: flex;
  align-items: center;
  gap: 6px;
}

.inbox-review-loading {
  color: var(--ds-text-muted);
}

.inbox-review-icon {
  flex: none;
}

.inbox-review-head {
  font-weight: 700;
  color: var(--ds-text-primary);
}

.inbox-review-panel.is-rejected .inbox-review-head {
  color: var(--ds-error);
}

.inbox-review-panel.is-approved .inbox-review-head {
  color: var(--ds-success);
}

.inbox-review-panel.is-pending .inbox-review-head {
  color: var(--ds-warning);
}

.inbox-review-reason {
  margin: 4px 0 0;
  color: var(--ds-text-primary);
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}

.inbox-review-reason.is-muted {
  color: var(--ds-text-secondary);
}

.inbox-review-error {
  color: var(--ds-error);
  align-items: flex-start;
}

.inbox-review-error-text {
  min-width: 0;
  flex: 1 1 auto;
  overflow-wrap: anywhere;
}

.inbox-inline-retry {
  flex: none;
  padding: 0 6px;
  border: 1px solid var(--ds-error-border);
  border-radius: 4px;
  background: transparent;
  color: var(--ds-error);
  font: inherit;
  font-size: 11px;
  line-height: 20px;
  cursor: pointer;
  transition: background-color 140ms ease, transform 140ms var(--inbox-ease-out);
}

@media (hover: hover) and (pointer: fine) {
  .inbox-inline-retry:hover {
    background: var(--ds-error-bg);
  }
}

.inbox-inline-retry:active {
  transform: scale(0.97);
}

.inbox-entry-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-top: 12px;
}

.inbox-action-btn {
  transition: transform 150ms var(--inbox-ease-out);
}

.inbox-action-btn:active:not(:disabled) {
  transform: scale(0.97);
}

.inbox-action-error {
  margin: 0;
  padding: 8px 20px;
  border-top: 1px solid var(--ds-border-subtle);
  color: var(--ds-error);
  font-size: 12px;
  overflow-wrap: anywhere;
}

.ds-page-animations-off .inbox-collapse,
.ds-page-animations-off .inbox-detail,
.ds-page-animations-off .inbox-row-icon::after,
.ds-page-animations-off .inbox-orbit-node::before,
.ds-page-animations-off .inbox-row-chevron,
.ds-page-animations-off .inbox-row-dot {
  transition-duration: 0.01ms !important;
  transition-delay: 0ms !important;
}

@media (prefers-reduced-motion: reduce) {
  .inbox-collapse,
  .inbox-row-icon::after,
  .inbox-orbit-node::before,
  .inbox-row-chevron,
  .inbox-row-dot {
    transition-duration: 0.01ms;
    transition-delay: 0ms;
  }

  .inbox-detail {
    transform: none;
    transition: opacity 120ms ease;
  }
}
</style>
