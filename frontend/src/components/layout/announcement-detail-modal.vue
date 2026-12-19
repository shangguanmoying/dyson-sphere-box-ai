<script setup lang="ts">
import {nextTick, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import {useAnnouncements} from '../../composables/useAnnouncements'

// =============== 按ID直达公告详情弹窗 ===============
// 说明：用于社区首页轮播等直达公告入口，复用清洗后正文渲染、正文可见性检查、到期判断与手动「已查阅」回执。
// 边界：普通关闭和弹窗展示绝不触发标读；账号弹窗或教程遮挡时不解锁确认按钮。

const props = defineProps<{readonly open: boolean}>()
const body = ref<HTMLElement | null>(null)
const expired = ref(false)
const announcements = useAnnouncements()

const kindLabel = (kind: string): string => (
  kind === 'promotion' ? '推广' : kind === 'announcement' ? '公告' : '通知'
)

const formatTime = (value: string | null | undefined): string => {
  if (!value) return '时间未知'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '时间未知' : date.toLocaleString('zh-CN', {hour12: false})
}

const verify = async (): Promise<void> => {
  expired.value = announcements.isDirectExpired()
  await announcements.verifyDirectVisible(props.open ? body.value : null)
}

const afterEnter = (): void => {
  void verify()
}

const handleAcknowledge = async (): Promise<void> => {
  await verify()
  if (props.open && announcements.directDetailReady.value) {
    await announcements.acknowledgeDirect()
    await nextTick()
    await verify()
  }
}

watch(() => props.open, (hostVisible) => {
  if (hostVisible && announcements.directDetailOpen.value) afterEnter()
  else void announcements.verifyDirectVisible(null)
})

watch(() => announcements.directDetail.value?.revision, async () => {
  if (!announcements.directDetailOpen.value) return
  await nextTick()
  await verify()
})

let expiryTimer: ReturnType<typeof setInterval> | undefined
let verifyTimer: ReturnType<typeof setTimeout> | undefined
let attrObserver: MutationObserver | undefined
let childObserver: MutationObserver | undefined

const isModalActive = (): boolean => props.open && announcements.directDetailOpen.value

const clearVerifyTimer = (): void => {
  if (verifyTimer !== undefined) {
    clearTimeout(verifyTimer)
    verifyTimer = undefined
  }
}

const scheduleVerify = (): void => {
  clearVerifyTimer()
  verifyTimer = setTimeout(() => {
    verifyTimer = undefined
    if (isModalActive()) void verify()
  }, 50)
}

const isOcclusionNode = (node: Node): boolean => {
  if (!(node instanceof Element)) return false
  return node.matches('.driver-overlay, .driver-active-element')
    || Boolean(node.querySelector('.driver-overlay, .driver-active-element'))
}

// 仅响应教程遮罩或外部祖先容器的可见性变更，忽略本弹窗内部按钮/正文属性变化以避免高频 IPC 死循环。
const handleMutations = (mutations: MutationRecord[]): void => {
  if (!isModalActive()) return
  const modalCard = body.value?.closest('.n-modal') ?? null
  for (const mutation of mutations) {
    if (mutation.type === 'childList') {
      for (const node of Array.from(mutation.addedNodes)) {
        if (isOcclusionNode(node)) {
          scheduleVerify()
          return
        }
      }
      for (const node of Array.from(mutation.removedNodes)) {
        if (isOcclusionNode(node)) {
          scheduleVerify()
          return
        }
      }
      continue
    }
    const target = mutation.target
    if (!(target instanceof Element)) continue
    if (modalCard && modalCard.contains(target)) continue
    if (
      target === document.body
      || (body.value && target.contains(body.value))
      || target.matches('.driver-overlay, .driver-active-element')
    ) {
      scheduleVerify()
      return
    }
  }
}

const disconnectObservers = (): void => {
  clearVerifyTimer()
  attrObserver?.disconnect()
  childObserver?.disconnect()
}

const connectObservers = (): void => {
  if (!attrObserver || !childObserver) return
  attrObserver.observe(document.body, {subtree: true, attributes: true, attributeFilter: ['class', 'style']})
  childObserver.observe(document.body, {childList: true})
}

watch([() => props.open, announcements.directDetailOpen], ([hostOpen, detailOpen]) => {
  clearInterval(expiryTimer)
  expiryTimer = undefined
  if (hostOpen && detailOpen) {
    connectObservers()
    expiryTimer = setInterval(() => {
      void verify()
    }, 1000)
  } else {
    disconnectObservers()
  }
})

onMounted(() => {
  attrObserver = new MutationObserver(handleMutations)
  childObserver = new MutationObserver(handleMutations)
  if (isModalActive()) {
    connectObservers()
    expiryTimer = setInterval(() => {
      void verify()
    }, 1000)
  }
  document.addEventListener('visibilitychange', afterEnter)
})
onBeforeUnmount(() => {
  clearInterval(expiryTimer)
  disconnectObservers()
  document.removeEventListener('visibilitychange', afterEnter)
})
</script>

<template>
  <!-- ~ 直达公告详情弹窗 -->
  <!-- * 说明：展示由轮播等入口按 ID 拉取的当前有效公告正文、发布时间及查阅状态 -->
  <!-- * 交互：仅在正文可见、未读且未过期时启用「已查阅」；若遇版本更新则展示提示并等待再次手动确认 -->
  <!-- * 依赖：useAnnouncements 的 directDetail 状态与受控链接处理 -->
  <!-- * 边界：关闭不写入回执；已读公告只提供关闭入口 -->
  <n-modal
    :show="props.open && announcements.directDetailOpen.value"
    preset="card"
    style="width:min(720px, calc(100vw - 32px));"
    :title="announcements.directDetail.value?.title || '公告详情'"
    @after-enter="afterEnter"
    @update:show="(value) => !value && announcements.closeDirectDetail()"
  >
    <div v-if="announcements.directDetailLoading.value" class="announcement-direct-state" role="status">
      正在加载公告详情…
    </div>

    <div v-if="announcements.directDetail.value" class="announcement-direct-meta">
      <span>{{ kindLabel(announcements.directDetail.value.kind) }} · 发布于 {{ formatTime(announcements.directDetail.value.publishedAt) }}</span>
      <span v-if="announcements.directDetail.value.startsAt">生效于 {{ formatTime(announcements.directDetail.value.startsAt) }}</span>
      <span v-if="announcements.directDetail.value.endsAt">到期于 {{ formatTime(announcements.directDetail.value.endsAt) }}</span>
      <span v-if="announcements.directDetail.value.read">已查阅于 {{ formatTime(announcements.directDetail.value.readAt) }}</span>
      <span v-else>未查阅</span>
    </div>

    <p v-if="announcements.directDetailNotice.value" class="announcement-direct-notice" role="status">
      {{ announcements.directDetailNotice.value }}
    </p>

    <div
      v-if="announcements.directDetail.value"
      ref="body"
      class="announcement-body"
      v-html="announcements.directDetailHtml.value"
      @click="announcements.openLink"
      @auxclick.prevent="announcements.openLink"
      @keydown.enter="announcements.openLink"
    />

    <p v-if="announcements.directDetail.value && expired" class="announcement-direct-expired">
      此公告已到期，当前不可提交首次查阅确认。
    </p>
    <p v-if="announcements.directDetailError.value" class="announcement-error" role="alert">
      {{ announcements.directDetailError.value }}
    </p>

    <template #footer>
      <n-space justify="end">
        <n-button secondary @click="announcements.closeDirectDetail">关闭</n-button>
        <n-button
          v-if="announcements.directDetail.value && !announcements.directDetail.value.read && !expired"
          type="primary"
          :loading="announcements.directDetailPending.value"
          :disabled="!props.open || !announcements.directDetailReady.value"
          @click="handleAcknowledge"
        >
          已查阅
        </n-button>
      </n-space>
    </template>
  </n-modal>
</template>

<style scoped lang="scss">
@use '../../styles/announcement-body';

.announcement-direct-state {
  padding: 16px 0;
  color: var(--ds-text-muted);
  font-size: 13px;
}

.announcement-direct-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 14px;
  margin-bottom: 12px;
  color: var(--ds-text-muted);
  font-size: 12px;
}

.announcement-direct-notice {
  margin: 0 0 12px;
  padding: 8px 10px;
  border: 1px solid var(--ds-warning-border);
  border-radius: 4px;
  background: var(--ds-warning-bg);
  color: var(--ds-warning);
  font-size: 12px;
  line-height: 1.5;
}

.announcement-direct-expired {
  margin: 12px 0 0;
  color: var(--ds-text-muted);
  font-size: 12px;
}
</style>
