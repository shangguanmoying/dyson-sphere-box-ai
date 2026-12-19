<script setup lang="ts">
import {Check, Copy, Download, FileText, Link2, RotateCw} from '@lucide/vue'
import {useMessage} from 'naive-ui'
import {computed, onBeforeUnmount, onDeactivated, onMounted, ref, shallowRef, watch} from 'vue'

import {useThemeMode} from '../../composables/useThemeMode'
import {accountSessionKey, defaultAvatarUrl, resolveAvatarUrl} from '../../pages/services/account'
import {serverAddressReady, serverEffectiveAddress} from '../../pages/services/server'
import {
  buildForumAvatarProxyUrl,
  buildForumMediaUrl,
  copyForumShareText,
  ForumError,
  saveForumShareCardImage,
} from '../../services/forum'
import {useForumPostShare} from '../../services/forum-repository'
import type {ForumPostDetail} from '../../types/forum'
import {
  clearShareCardAssetCache,
  extractShareCardExcerpt,
  patchShareCardAvatar,
  patchShareCardFooterShare,
  preloadShareCardAssets,
  renderForumShareCard,
  shareCardCanvasToBase64,
  shareCardCanvasToBlob,
  warmShareCardStaticAssets,
  type RenderedShareCard,
  type ShareCardTheme,
} from '../../utils/forum-share-card'
import {formatErrorMessage} from '../../utils/format'

// =============== 帖子分享卡片弹窗 ===============
// 说明：打开即并行拉取规范短链与绘制 2× 高清实时 Canvas 海报，短链就绪后原地局部补绘短码与二维码，避免串行等待与整图重绘。
// 交互：卡片风格自动跟随应用整体日夜主题，预览直接挂载 Canvas（跳过预览期 PNG 编码），仅在复制/保存时按需导出并复用 PNG。
// 边界：关闭弹窗、切换账号或失活时清理当前回执与定时器；切换账号同步清空动态图片缓存；非桌面环境保存自动回退为浏览器下载。

const props = defineProps<{
  readonly show: boolean
  readonly post: ForumPostDetail | null
}>()

const emit = defineEmits<{
  (event: 'update:show', value: boolean): void
}>()

const message = useMessage()
const {isDarkMode} = useThemeMode()
const {data: share, error, isPending: loadingShare, mutate, reset} = useForumPostShare()

const cardTheme = computed<ShareCardTheme>(() => (isDarkMode.value ? 'cosmos' : 'paper'))
const renderingCard = ref(false)
const renderError = ref('')
const renderedCard = shallowRef<RenderedShareCard | null>(null)
const posterCanvasHostRef = ref<HTMLDivElement | null>(null)

const copyingImage = ref(false)
const savingImage = ref(false)
const copyingTextKind = ref<'url' | 'text' | null>(null)
const copiedMark = ref<'image' | 'url' | 'text' | null>(null)

let renderSeq = 0
let copiedTimer: number | undefined

const modalVisible = computed({
  get: () => props.show,
  set: (value: boolean) => emit('update:show', value),
})

// =============== 帖子展示信息提取 ===============
const formattedCreatedDate = computed(() => {
  const raw = props.post?.createdAt
  if (!raw) return ''
  const date = new Date(raw)
  if (Number.isNaN(date.getTime()) || date.getFullYear() <= 1) return ''
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}/${month}/${day}`
})

const resourceLabels = computed<string[]>(() => {
  const post = props.post
  if (!post) return []
  const kinds = new Set<string>()
  for (const kind of post.resourceTypes ?? []) kinds.add(kind)
  for (const res of post.resources ?? []) {
    if (res.type && res.type !== 'image') kinds.add(res.type)
  }
  const ordered: Array<[string, string]> = [
    ['blueprint', '含蓝图'],
    ['save', '含存档'],
    ['mod', '含模组'],
    ['video', '含视频'],
  ]
  return ordered.filter(([key]) => kinds.has(key)).map(([, label]) => label)
})

function hasDesktopMediaProxy(): boolean {
  return Boolean((window as Window & {go?: {forum?: {ForumService?: Record<string, unknown>}}}).go?.forum?.ForumService)
}

const resolvedAuthorAvatar = computed(() => {
  const raw = props.post?.authorAvatar
  if (!raw) return defaultAvatarUrl
  const resolved = resolveAvatarUrl(raw, serverEffectiveAddress.value, serverAddressReady.value)
  if (!resolved) return defaultAvatarUrl
  if (hasDesktopMediaProxy()) {
    return buildForumAvatarProxyUrl(resolved) || defaultAvatarUrl
  }
  return resolved
})

const resolvedCoverUrl = computed(() => {
  const coverId = props.post?.coverResourceId ?? 0
  return coverId > 0 ? buildForumMediaUrl(coverId) : ''
})

const postTitleText = computed(() => (props.post?.title || share.value?.title || '').trim() || '社区帖子')

const postExcerptText = computed(() => {
  const post = props.post
  if (!post) return ''
  return extractShareCardExcerpt(post.body || '', post.excerpt || '', postTitleText.value)
})

const hasExpectedCover = computed(() => Boolean(resolvedCoverUrl.value))
const hasExpectedExcerpt = computed(() => Boolean(postExcerptText.value))
const expectedTitleLong = computed(() => Array.from(postTitleText.value).length > 12)

const cardReady = computed(() => Boolean(renderedCard.value?.hasShareInfo && !renderingCard.value && !loadingShare.value))

// 当底版海报已就绪但短链仍在拉取时，按海报真实像素坐标在二维码与短码区域叠加轻量占位。
const qrOverlayStyle = computed(() => {
  const card = renderedCard.value
  if (!card) return undefined
  return {
    left: `${(card.qrRect.x / card.width) * 100}%`,
    top: `${(card.qrRect.y / card.height) * 100}%`,
    width: `${(card.qrRect.width / card.width) * 100}%`,
    height: `${(card.qrRect.height / card.height) * 100}%`,
  }
})

const codeOverlayStyle = computed(() => {
  const card = renderedCard.value
  if (!card) return undefined
  return {
    left: `${(card.codeRect.x / card.width) * 100}%`,
    top: `${(card.codeRect.y / card.height) * 100}%`,
    width: `${(card.codeRect.width / card.width) * 100}%`,
    height: `${(card.codeRect.height / card.height) * 100}%`,
  }
})

// =============== 短链拉取与并行海报渲染编排 ===============
function clearFeedbackTimers(): void {
  window.clearTimeout(copiedTimer)
  copiedTimer = undefined
  copiedMark.value = null
}

function flashCopied(kind: 'image' | 'url' | 'text'): void {
  clearFeedbackTimers()
  copiedMark.value = kind
  copiedTimer = window.setTimeout(() => {
    copiedMark.value = null
  }, 2000)
}

function resetModalState(): void {
  renderSeq += 1
  renderingCard.value = false
  renderError.value = ''
  renderedCard.value = null
  copyingImage.value = false
  savingImage.value = false
  copyingTextKind.value = null
  clearFeedbackTimers()
  reset()
}

function loadShare(): void {
  const postId = props.post?.id ?? 0
  if (!postId || loadingShare.value) return
  renderError.value = ''
  mutate(postId)
}

async function rebuildShareCard(): Promise<void> {
  const post = props.post
  if (!props.show || !post) return

  const seq = ++renderSeq
  renderingCard.value = true
  renderError.value = ''
  let localCard: RenderedShareCard | null = null
  let pendingLateAvatar: HTMLImageElement | null = null

  try {
    const currentShare = share.value
    const result = await renderForumShareCard(
      {
        postId: post.id,
        title: postTitleText.value,
        categoryName: post.category?.name || currentShare?.categoryName || '社区讨论',
        categoryCode: post.category?.code,
        isFeatured: Boolean(post.isFeatured),
        authorName: post.authorName || '社区成员',
        authorTitle: post.authorTitle?.name || '',
        authorAvatarUrl: resolvedAuthorAvatar.value,
        createdAtText: formattedCreatedDate.value,
        excerpt: postExcerptText.value,
        replyCount: post.replyCount ?? 0,
        resourceLabels: resourceLabels.value,
        coverUrl: resolvedCoverUrl.value || undefined,
        shareUrl: currentShare?.shareUrl,
        shareCode: currentShare?.shareCode,
      },
      cardTheme.value,
      {
        onAvatarReady: (avatarImg) => {
          if (seq !== renderSeq || !props.show) return
          if (localCard) {
            patchShareCardAvatar(localCard, avatarImg)
          } else {
            pendingLateAvatar = avatarImg
          }
        },
      },
    )
    if (seq !== renderSeq || !props.show) return

    localCard = result
    if (pendingLateAvatar) {
      patchShareCardAvatar(localCard, pendingLateAvatar)
      pendingLateAvatar = null
    }

    // 若短链在封面加载期间已到达，交付前直接原地补绘短码与二维码，避免额外重绘。
    const latestShare = share.value
    if (!localCard.hasShareInfo && latestShare?.shareUrl && latestShare?.shareCode) {
      localCard = patchShareCardFooterShare(localCard, latestShare.shareUrl, latestShare.shareCode)
    }
    renderedCard.value = localCard
  } catch (err) {
    if (seq !== renderSeq) return
    renderedCard.value = null
    renderError.value = formatErrorMessage(err)
  } finally {
    if (seq === renderSeq) {
      renderingCard.value = false
    }
  }
}

function handleRetryShare(): void {
  loadShare()
  if (!renderedCard.value) {
    void rebuildShareCard()
  }
}

watch(
  [posterCanvasHostRef, renderedCard],
  ([host, card]) => {
    if (!host) return
    if (!card) {
      host.replaceChildren()
      return
    }
    card.canvas.className = 'poster-preview-canvas'
    if (host.firstChild !== card.canvas) {
      host.replaceChildren(card.canvas)
    }
  },
  {flush: 'post'},
)

watch(
  () => props.show,
  (shown) => {
    if (shown) {
      preloadShareCardAssets(resolvedCoverUrl.value || undefined, resolvedAuthorAvatar.value)
      loadShare()
      void rebuildShareCard()
    } else {
      resetModalState()
    }
  },
)

watch(
  () => [share.value?.shareUrl, share.value?.shareCode] as const,
  ([url, code]) => {
    if (!props.show || !url || !code) return
    const current = renderedCard.value
    if (current && current.theme === cardTheme.value) {
      renderedCard.value = patchShareCardFooterShare(current, url, code)
    } else if (!renderingCard.value) {
      void rebuildShareCard()
    }
  },
)

watch(
  () => [cardTheme.value, props.post?.id, resolvedAuthorAvatar.value] as const,
  ([, postId], [, prevPostId]) => {
    if (!props.show || !postId) return
    if (postId !== prevPostId) {
      reset()
      renderedCard.value = null
      preloadShareCardAssets(resolvedCoverUrl.value || undefined, resolvedAuthorAvatar.value)
      loadShare()
    } else {
      preloadShareCardAssets(undefined, resolvedAuthorAvatar.value)
    }
    void rebuildShareCard()
  },
)

watch(accountSessionKey, () => {
  clearShareCardAssetCache()
  if (props.show) modalVisible.value = false
})

onMounted(() => {
  warmShareCardStaticAssets()
})

onDeactivated(() => {
  if (props.show) modalVisible.value = false
})

onBeforeUnmount(() => {
  clearFeedbackTimers()
})

// =============== 导出与复制动作 ===============
function buildDefaultFileName(): string {
  const id = props.post?.id ?? 0
  const rawTitle = (props.post?.title || share.value?.title || '').trim().slice(0, 28)
  const cleanTitle = rawTitle.replace(/[<>:"/\\|?*\s]+/g, '-').replace(/^-+|-+$/g, '')
  return cleanTitle ? `DSBOX-${id}-${cleanTitle}.png` : `DSBOX-帖子分享-${id || 'card'}.png`
}

function triggerBrowserDownload(blob: Blob, fileName: string): void {
  const objectUrl = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = objectUrl
  anchor.download = fileName
  anchor.click()
  window.setTimeout(() => URL.revokeObjectURL(objectUrl), 1500)
}

/** 一键将高清分享卡片写入系统图片剪贴板。 */
async function handleCopyImage(): Promise<void> {
  const current = renderedCard.value
  if (!current || !current.hasShareInfo || copyingImage.value || savingImage.value) return
  copyingImage.value = true
  try {
    if (typeof ClipboardItem === 'undefined' || !navigator.clipboard?.write) {
      throw new Error('当前环境不支持直接复制图片，请点击「保存图片」导出文件')
    }
    const blob = await shareCardCanvasToBlob(current.canvas)
    await navigator.clipboard.write([new ClipboardItem({'image/png': blob})])
    flashCopied('image')
    message.success('分享卡片已复制到剪贴板')
  } catch (err) {
    message.error(formatErrorMessage(err))
  } finally {
    copyingImage.value = false
  }
}

/** 打开原生保存对话框导出 PNG 分享卡片，非桌面预览环境自动回退浏览器下载。 */
async function handleSaveImage(): Promise<void> {
  const current = renderedCard.value
  if (!current || !current.hasShareInfo || savingImage.value || copyingImage.value) return
  savingImage.value = true
  const fileName = buildDefaultFileName()
  try {
    const base64 = await shareCardCanvasToBase64(current.canvas)
    try {
      const savedPath = await saveForumShareCardImage(fileName, base64)
      if (!savedPath) return
      message.success('分享卡片图片已保存')
    } catch (err) {
      const canFallbackBrowser =
        err instanceof ForumError
        && (err.reason === 'bridgeUnsupported' || err.message.includes('桌面运行上下文'))
      if (!canFallbackBrowser) throw err
      const blob = await shareCardCanvasToBlob(current.canvas)
      triggerBrowserDownload(blob, fileName)
      message.success('已开始下载分享卡片图片')
    }
  } catch (err) {
    message.error(formatErrorMessage(err))
  } finally {
    savingImage.value = false
  }
}

/** 一键复制规范短链或含标题分享文案。 */
async function handleCopyLink(kind: 'url' | 'text'): Promise<void> {
  const currentShare = share.value
  if (!currentShare || copyingTextKind.value) return
  copyingTextKind.value = kind
  try {
    await copyForumShareText(kind === 'url' ? currentShare.shareUrl : currentShare.copyText)
    flashCopied(kind)
    message.success(kind === 'url' ? '已复制分享短链' : '已复制标题和短链')
  } catch (err) {
    message.error(formatErrorMessage(err))
  } finally {
    copyingTextKind.value = null
  }
}
</script>

<template>
  <!-- ~ 帖子分享卡片弹窗 -->
  <!-- * 说明：展示编辑风分享卡片实时预览（自动跟随整体日夜主题）、一键复制/保存图片以及底部短链一键复制 -->
  <!-- * 交互：打开即并行请求短链并先绘正文底版，短链就绪原地补绘二维码；骨架与终态严格保持 1:1 几何对齐，无跳动 -->
  <!-- * 依赖：useForumPostShare、renderForumShareCard、patchShareCardFooterShare、saveForumShareCardImage -->
  <!-- * 边界：公开可见帖子方可触发；短链未就绪前禁用导出按钮；网络或渲染失败提供显式重试 -->
  <n-modal
    v-model:show="modalVisible"
    preset="card"
    title="分享帖子"
    :bordered="false"
    class="forum-share-modal"
    style="width: min(92vw, 444px);"
    :header-style="{padding: '16px 18px 0'}"
    :content-style="{padding: '14px 18px 18px'}"
  >
    <div class="share-modal-body">
      <!-- 错误重试态 -->
      <div v-if="error" class="share-state-box is-error" role="alert">
        <p class="share-state-text">{{ formatErrorMessage(error) }}</p>
        <n-button size="small" secondary @click="handleRetryShare">
          <template #icon><RotateCw :size="13" /></template>
          重新获取分享链接
        </n-button>
      </div>

      <template v-else>
        <!-- ~ 海报卡片预览舞台 -->
        <!-- * 说明：固定 14px 四周等距衬底，内宽精确对应 380px 海报宽度，确保骨架与实景 Canvas 完全对齐 -->
        <!-- * 边界：带封面长海报超出视口时仅舞台内部纵向滚动，不撑破弹窗操作栏 -->
        <div class="share-poster-stage">
          <div v-if="renderError" class="share-state-box is-error is-in-stage" role="alert">
            <p class="share-state-text">{{ renderError }}</p>
            <n-button size="small" secondary @click="rebuildShareCard">
              <template #icon><RotateCw :size="13" /></template>
              重新生成卡片
            </n-button>
          </div>

          <!-- 与真实海报 1:1 对齐的结构骨架（仅在封面首次解码前的极短间隙展示） -->
          <div
            v-else-if="!renderedCard"
            class="poster-skeleton"
            :class="{'is-cosmos': cardTheme === 'cosmos', 'has-cover': hasExpectedCover}"
            role="status"
            aria-label="正在生成分享卡片"
          >
            <div v-if="hasExpectedCover" class="poster-skel-cover">
              <span class="ds-skel ds-skel-soft poster-skel-cover-fill" />
            </div>

            <div class="poster-skel-body">
              <div class="poster-skel-folio">
                <span class="ds-skel ds-skel-strong" style="width: 58px; height: 12px;" />
                <span class="ds-skel ds-skel-soft" style="width: 72px; height: 11px;" />
              </div>

              <div class="poster-skel-rule" aria-hidden="true">
                <span class="poster-skel-rule-accent" />
              </div>

              <div class="poster-skel-title">
                <span class="ds-skel ds-skel-strong" style="width: 86%; height: 22px;" />
                <span v-if="expectedTitleLong" class="ds-skel ds-skel-strong" style="width: 62%; height: 22px;" />
              </div>

              <div v-if="hasExpectedExcerpt" class="poster-skel-excerpt">
                <span class="ds-skel ds-skel-soft" style="width: 100%; height: 13px;" />
                <span class="ds-skel ds-skel-soft" style="width: 94%; height: 13px;" />
                <span class="ds-skel ds-skel-soft" style="width: 68%; height: 13px;" />
              </div>

              <div class="poster-skel-author">
                <div class="poster-skel-author-left">
                  <span class="ds-skel ds-skel-circle" style="width: 24px; height: 24px;" />
                  <span class="ds-skel" style="width: 78px; height: 12px;" />
                </div>
                <span class="ds-skel ds-skel-soft" style="width: 64px; height: 11px;" />
              </div>
            </div>

            <div class="poster-skel-footer">
              <span class="poster-skel-footer-seam" aria-hidden="true" />
              <div class="poster-skel-footer-left">
                <div class="poster-skel-brand">
                  <span class="ds-skel ds-skel-on-dark poster-skel-appicon" />
                  <div class="poster-skel-brand-lines">
                    <span class="ds-skel ds-skel-on-dark" style="width: 76px; height: 13px;" />
                    <span class="ds-skel ds-skel-on-dark-soft" style="width: 122px; height: 10px;" />
                  </div>
                </div>
                <span class="ds-skel ds-skel-on-dark-soft" style="width: 118px; height: 11px;" />
              </div>
              <span class="ds-skel ds-skel-on-dark poster-skel-qr" />
            </div>
          </div>

          <!-- 实时 2× 高清 Canvas 预览；短链在途期间仅在二维码与短码位置显示局部微光占位 -->
          <div v-else class="poster-frame" :class="{'is-updating': renderingCard}">
            <div
              ref="posterCanvasHostRef"
              class="poster-canvas-host"
              role="img"
              :aria-label="`${post?.title || '帖子'} 分享卡片预览`"
            />
            <template v-if="!renderedCard.hasShareInfo">
              <span
                class="poster-qr-pending ds-skel ds-skel-on-dark"
                :style="qrOverlayStyle"
                aria-hidden="true"
              />
              <span
                class="poster-code-pending ds-skel ds-skel-on-dark-soft"
                :style="codeOverlayStyle"
                aria-hidden="true"
              />
            </template>
          </div>
        </div>

        <!-- ~ 图片主操作栏：一键复制图片 / 保存图片 -->
        <!-- * 交互：需待短链与二维码均补绘完成后启用，避免导出缺失二维码的不完整图片 -->
        <div class="poster-action-row">
          <n-button
            type="primary"
            class="poster-action-btn"
            :loading="copyingImage"
            :disabled="!cardReady || savingImage"
            @click="handleCopyImage"
          >
            <template #icon>
              <Check v-if="copiedMark === 'image'" :size="15" />
              <Copy v-else :size="15" />
            </template>
            {{ copiedMark === 'image' ? '已复制图片' : '复制图片' }}
          </n-button>

          <n-button
            secondary
            class="poster-action-btn"
            :loading="savingImage"
            :disabled="!cardReady || copyingImage"
            @click="handleSaveImage"
          >
            <template #icon><Download :size="15" /></template>
            保存图片
          </n-button>
        </div>

        <!-- ~ 底部短链一键复制栏（常驻占位，短链加载期间展示行内骨架避免弹窗纵高跳动） -->
        <div class="shortlink-section">
          <div class="shortlink-bar">
            <Link2 :size="14" class="shortlink-icon" aria-hidden="true" />
            <span v-if="share" class="shortlink-url type-mono" :title="share.shareUrl">{{ share.shareUrl }}</span>
            <span v-else class="shortlink-url-pending" aria-label="正在获取分享短链">
              <span class="ds-skel shortlink-url-skel" />
            </span>
            <button
              type="button"
              class="shortlink-copy-btn"
              :class="{'is-copied': copiedMark === 'url'}"
              :disabled="!share || Boolean(copyingTextKind)"
              @click="handleCopyLink('url')"
            >
              <Check v-if="copiedMark === 'url'" :size="13" aria-hidden="true" />
              <Copy v-else :size="13" aria-hidden="true" />
              <span>{{ copiedMark === 'url' ? '已复制' : '复制短链' }}</span>
            </button>
          </div>

          <div class="shortlink-foot">
            <span class="shortlink-note">访客可阅读正文与配图，蓝图与附件需在盒子内打开</span>
            <button
              type="button"
              class="copy-full-btn"
              :disabled="!share || Boolean(copyingTextKind)"
              @click="handleCopyLink('text')"
            >
              <Check v-if="copiedMark === 'text'" :size="12" aria-hidden="true" />
              <FileText v-else :size="12" aria-hidden="true" />
              <span>{{ copiedMark === 'text' ? '已复制文案' : '复制标题和短链' }}</span>
            </button>
          </div>
        </div>
      </template>
    </div>
  </n-modal>
</template>

<style scoped lang="scss">
.forum-share-modal {
  :deep(.n-card-header__close) {
    margin-right: -3px;
  }
}

.share-modal-body {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.share-state-box {
  width: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  min-height: 220px;
  padding: 20px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
  text-align: center;

  &.is-in-stage {
    border: none;
    background: transparent;
  }

  &.is-error .share-state-text {
    color: var(--ds-error);
  }
}

.share-state-text {
  margin: 0;
  font-size: 13px;
  line-height: 1.6;
  color: var(--ds-text-secondary);
}

.share-poster-stage {
  display: flex;
  justify-content: center;
  align-items: flex-start;
  max-height: min(60vh, 520px);
  padding: 14px;
  border-radius: 6px;
  background: var(--ds-bg-panel);
  overflow-y: auto;

  &::-webkit-scrollbar {
    width: 5px;
  }
}

.poster-skeleton {
  width: 100%;
  max-width: 380px;
  border-radius: 8px;
  overflow: hidden;
  background: #fafaf8;
  box-shadow: 0 10px 28px rgb(0 0 0 / 0.14), 0 1px 3px rgb(0 0 0 / 0.08);
  --skel-hairline: #e4e5e9;
  --skel-accent: #14161a;
  --skel-footer-bg: #11141b;
  --skel-footer-seam: #e3a455;

  &.is-cosmos {
    background: #0d1422;
    --skel-hairline: #1c2b45;
    --skel-accent: #4cc2ff;
    --skel-footer-bg: #070b13;
    --skel-footer-seam: #4cc2ff;
  }
}

.poster-skel-cover {
  width: 100%;
  aspect-ratio: 380 / 204;
  border-bottom: 1px solid var(--skel-hairline);
}

.poster-skel-cover-fill {
  width: 100%;
  height: 100%;
  border-radius: 0;
}

.poster-skel-body {
  display: flex;
  flex-direction: column;
  padding: 28px 28px 28px;
}

.poster-skeleton.has-cover .poster-skel-body {
  padding-top: 22px;
}

.poster-skel-folio {
  display: flex;
  align-items: center;
  gap: 12px;
  height: 18px;
}

.poster-skel-rule {
  position: relative;
  height: 1px;
  margin-top: 16px;
  background: var(--skel-hairline);
}

.poster-skeleton.has-cover .poster-skel-rule {
  margin-top: 14px;
}

.poster-skel-rule-accent {
  position: absolute;
  left: 0;
  top: -0.5px;
  width: 28px;
  height: 2px;
  background: var(--skel-accent);
}

.poster-skel-title {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin-top: 24px;
}

.poster-skeleton.has-cover .poster-skel-title {
  margin-top: 18px;
}

.poster-skel-excerpt {
  display: flex;
  flex-direction: column;
  gap: 11px;
  margin-top: 18px;
}

.poster-skel-author {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  height: 26px;
  margin-top: 26px;
}

.poster-skel-author-left {
  display: flex;
  align-items: center;
  gap: 8px;
}

.poster-skel-footer {
  position: relative;
  display: flex;
  align-items: stretch;
  justify-content: space-between;
  gap: 18px;
  height: 116px;
  padding: 19px 28px;
  background: var(--skel-footer-bg);
}

.poster-skel-footer-seam {
  position: absolute;
  left: 28px;
  top: 0;
  width: 32px;
  height: 2px;
  background: var(--skel-footer-seam);
}

.poster-skel-footer-left {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  padding: 4px 0 3px;
}

.poster-skel-brand {
  display: flex;
  align-items: center;
  gap: 10px;
}

.poster-skel-appicon {
  width: 30px;
  height: 30px;
  border-radius: 7px;
}

.poster-skel-brand-lines {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.poster-skel-qr {
  width: 78px;
  height: 78px;
  border-radius: 5px;
  align-self: center;
}

.poster-frame {
  position: relative;
  width: 100%;
  max-width: 380px;
  border-radius: 8px;
  overflow: hidden;
  box-shadow: 0 10px 28px rgb(0 0 0 / 0.14), 0 1px 3px rgb(0 0 0 / 0.08);
  transition: opacity 140ms ease;

  &.is-updating {
    opacity: 0.78;
  }
}

.poster-canvas-host {
  width: 100%;
  line-height: 0;

  :deep(.poster-preview-canvas) {
    display: block;
    width: 100%;
    height: auto;
    user-select: none;
  }
}

.poster-qr-pending {
  position: absolute;
  border-radius: 5px;
  pointer-events: none;
}

.poster-code-pending {
  position: absolute;
  border-radius: 3px;
  pointer-events: none;
}

.poster-action-row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
}

.poster-action-btn {
  width: 100%;
  font-weight: 600;
}

.shortlink-section {
  display: flex;
  flex-direction: column;
  gap: 7px;
  padding-top: 11px;
  border-top: 1px solid var(--ds-border-subtle);
}

.shortlink-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 34px;
  padding: 0 4px 0 10px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel);
}

.shortlink-icon {
  color: var(--ds-text-muted);
  flex-shrink: 0;
}

.shortlink-url {
  flex: 1;
  min-width: 0;
  font-size: 11.5px;
  line-height: 1;
  color: var(--ds-text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  user-select: all;
}

.shortlink-url-pending {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
}

.shortlink-url-skel {
  width: 72%;
  max-width: 210px;
  height: 12px;
}

.shortlink-copy-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 26px;
  padding: 0 10px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 3px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-primary);
  font: inherit;
  font-size: 11.5px;
  font-weight: 600;
  white-space: nowrap;
  cursor: pointer;
  flex-shrink: 0;
  transition: border-color 140ms ease, background-color 140ms ease, color 140ms ease;

  &:hover:not(:disabled) {
    border-color: var(--ds-border-strong);
    background: var(--ds-hover-bg);
  }

  &.is-copied {
    border-color: var(--ds-success);
    color: var(--ds-success);
  }

  &:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }
}

.shortlink-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.shortlink-note {
  min-width: 0;
  font-size: 11px;
  color: var(--ds-text-muted);
  line-height: 1.45;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.copy-full-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin-right: -4px;
  padding: 2px 4px;
  border: none;
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 11.5px;
  white-space: nowrap;
  cursor: pointer;
  flex-shrink: 0;
  transition: background-color 140ms ease, color 140ms ease;

  &:hover:not(:disabled) {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }
}
</style>
