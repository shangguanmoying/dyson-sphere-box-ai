import {computed, effectScope, onScopeDispose, shallowRef, watch} from 'vue'
import {accountSessionKey} from '../../pages/services/account'
import {onCommunityCacheUpdate} from '../../services/community-cache-updates'
import {forumRepository} from '../../services/forum-repository'
import type {ForumLimits} from '../../types/forum'

// =============== 社区论坛动态限制配置控制器 ===============
// 说明：按当前已验证账号会话向客户端 Go 层拉取服务端 config.yaml 生效的发帖、回复与文件体积限制，
//       在整应用生命周期内维护一份共享响应式配置供编辑器、拖拽上传、弹窗与提交校验实时读取。
// 边界：连接旧版服务端或尚未拉取完成时平稳回退内置默认值；切号或切服后自动同步目标服务器配置。

export const DEFAULT_FORUM_LIMITS: ForumLimits = {
  post: {
    titleMaxChars: 120,
    bodyMaxChars: 10000,
    maxImages: 32,
    maxEmojis: 32,
    maxMentions: 10,
    maxStyles: 120,
  },
  reply: {
    bodyMaxChars: 2000,
    maxImages: 4,
    maxEmojis: 16,
    maxMentions: 5,
  },
  files: {
    maxImageBytes: 10 * 1024 * 1024,
    maxVideoBytes: 128 * 1024 * 1024,
    maxBlueprintBytes: 512 * 1024,
    maxModBytes: 256 * 1024 * 1024,
    maxSaveBytes: 512 * 1024 * 1024,
    maxCoverBytes: 1024 * 1024,
    maxAuthorBannerBytes: 2 * 1024 * 1024,
    quotaBytes: 2 * 1024 * 1024 * 1024,
  },
}

const HARD_MAX = {
  postTitleChars: 255,
  postBodyChars: 100000,
  postImages: 64,
  postEmojis: 128,
  postMentions: 50,
  postStyles: 500,
  replyBodyChars: 20000,
  replyImages: 16,
  replyEmojis: 64,
  replyMentions: 20,
  imageBytes: 50 * 1024 * 1024,
  videoBytes: 1024 * 1024 * 1024,
  blueprintBytes: 4096 * 1024,
  modBytes: 1024 * 1024 * 1024,
  saveBytes: 2048 * 1024 * 1024,
  coverBytes: 10 * 1024 * 1024,
  authorBannerBytes: 10 * 1024 * 1024,
  quotaBytes: 1048576 * 1024 * 1024,
} as const

function clampPositive(value: unknown, fallback: number, minVal: number, maxVal: number): number {
  if (typeof value !== 'number' || !Number.isFinite(value) || value <= 0) return fallback
  return Math.max(minVal, Math.min(maxVal, Math.floor(value)))
}

/** 归一化服务端返回的论坛限制配置，缺省或非法字段回退默认值并应用安全上限。 */
export function normalizeForumLimits(raw?: Partial<ForumLimits> | null): ForumLimits {
  const post = raw?.post
  const reply = raw?.reply
  const files = raw?.files
  return {
    post: {
      titleMaxChars: clampPositive(post?.titleMaxChars, DEFAULT_FORUM_LIMITS.post.titleMaxChars, 1, HARD_MAX.postTitleChars),
      bodyMaxChars: clampPositive(post?.bodyMaxChars, DEFAULT_FORUM_LIMITS.post.bodyMaxChars, 1, HARD_MAX.postBodyChars),
      maxImages: clampPositive(post?.maxImages, DEFAULT_FORUM_LIMITS.post.maxImages, 1, HARD_MAX.postImages),
      maxEmojis: clampPositive(post?.maxEmojis, DEFAULT_FORUM_LIMITS.post.maxEmojis, 1, HARD_MAX.postEmojis),
      maxMentions: clampPositive(post?.maxMentions, DEFAULT_FORUM_LIMITS.post.maxMentions, 1, HARD_MAX.postMentions),
      maxStyles: clampPositive(post?.maxStyles, DEFAULT_FORUM_LIMITS.post.maxStyles, 1, HARD_MAX.postStyles),
    },
    reply: {
      bodyMaxChars: clampPositive(reply?.bodyMaxChars, DEFAULT_FORUM_LIMITS.reply.bodyMaxChars, 1, HARD_MAX.replyBodyChars),
      maxImages: clampPositive(reply?.maxImages, DEFAULT_FORUM_LIMITS.reply.maxImages, 1, HARD_MAX.replyImages),
      maxEmojis: clampPositive(reply?.maxEmojis, DEFAULT_FORUM_LIMITS.reply.maxEmojis, 1, HARD_MAX.replyEmojis),
      maxMentions: clampPositive(reply?.maxMentions, DEFAULT_FORUM_LIMITS.reply.maxMentions, 1, HARD_MAX.replyMentions),
    },
    files: {
      maxImageBytes: clampPositive(files?.maxImageBytes, DEFAULT_FORUM_LIMITS.files.maxImageBytes, 1024 * 1024, HARD_MAX.imageBytes),
      maxVideoBytes: clampPositive(files?.maxVideoBytes, DEFAULT_FORUM_LIMITS.files.maxVideoBytes, 1024 * 1024, HARD_MAX.videoBytes),
      maxBlueprintBytes: clampPositive(files?.maxBlueprintBytes, DEFAULT_FORUM_LIMITS.files.maxBlueprintBytes, 1024, HARD_MAX.blueprintBytes),
      maxModBytes: clampPositive(files?.maxModBytes, DEFAULT_FORUM_LIMITS.files.maxModBytes, 1024 * 1024, HARD_MAX.modBytes),
      maxSaveBytes: clampPositive(files?.maxSaveBytes, DEFAULT_FORUM_LIMITS.files.maxSaveBytes, 1024 * 1024, HARD_MAX.saveBytes),
      maxCoverBytes: clampPositive(files?.maxCoverBytes, DEFAULT_FORUM_LIMITS.files.maxCoverBytes, 1024 * 1024, HARD_MAX.coverBytes),
      maxAuthorBannerBytes: clampPositive(files?.maxAuthorBannerBytes, DEFAULT_FORUM_LIMITS.files.maxAuthorBannerBytes, 1024 * 1024, HARD_MAX.authorBannerBytes),
      quotaBytes: clampPositive(files?.quotaBytes, DEFAULT_FORUM_LIMITS.files.quotaBytes, 1024 * 1024, HARD_MAX.quotaBytes),
    },
  }
}

/** 将字节上限格式化为紧凑易读的 KiB / MiB / GiB 文案。 */
export function formatForumByteLimit(bytes: number): string {
  const kib = 1024
  const mib = 1024 * 1024
  const gib = 1024 * 1024 * 1024
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B'
  if (bytes >= gib && bytes % gib === 0) return `${bytes / gib} GiB`
  if (bytes >= mib && bytes % mib === 0) return `${bytes / mib} MiB`
  if (bytes >= mib) return `${(bytes / mib).toFixed(1)} MiB`
  if (bytes >= kib && bytes % kib === 0) return `${bytes / kib} KiB`
  if (bytes >= kib) return `${(bytes / kib).toFixed(1)} KiB`
  return `${Math.floor(bytes)} B`
}

const activeLimits = shallowRef<ForumLimits>(DEFAULT_FORUM_LIMITS)

/** 当前生效的论坛限制只读引用（未拉取或旧服务端时自动回退默认值）。 */
export const forumLimits = computed(() => activeLimits.value)

const limitsScope = effectScope(true)
let installed = false

export async function syncForumLimits(force = false): Promise<ForumLimits> {
  if (!accountSessionKey.value) return activeLimits.value
  try {
    const next = await forumRepository.limits.load(true, force)
    activeLimits.value = normalizeForumLimits(next)
  } catch {
    // 异常时保留当前生效限制，避免编辑器闪烁。
  }
  return activeLimits.value
}

/** 首次进入论坛或社区工作区时订阅共享限制配置，随账号/切服与缓存广播自动更新。 */
export function useForumLimits() {
  if (!installed) {
    installed = true
    limitsScope.run(() => {
      onScopeDispose(onCommunityCacheUpdate(({api}) => {
        if (api === 'forum.limits') void forumRepository.limits.sync(true, {snapshotOnly: true}).catch(() => undefined)
      }))
      const query = forumRepository.limits.use(() => true)
      watch(accountSessionKey, (key) => {
        if (!key) activeLimits.value = DEFAULT_FORUM_LIMITS
      }, {flush: 'sync'})
      watch(query.data, (data) => {
        if (data) activeLimits.value = normalizeForumLimits(data)
      }, {immediate: true})
    })
  }
  return {forumLimits, syncForumLimits}
}

if (import.meta.hot) import.meta.hot.dispose(() => {
  limitsScope.stop()
  activeLimits.value = DEFAULT_FORUM_LIMITS
  installed = false
})
