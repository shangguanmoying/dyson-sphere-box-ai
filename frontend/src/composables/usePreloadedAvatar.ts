import {onBeforeUnmount, readonly, ref, watch, type Ref} from 'vue'
import {defaultAvatarUrl} from '../pages/services/account'

// =============== 离屏预解码头像状态 ===============
// 说明：在远端头像真正下载并完成位图解码前保持当前已展示头像（初始为默认头像），避免登录、自动登录或弱网切图时出现空白灰圈闪烁。
// 使用：供快捷栏头像（MainLayout）与账号弹窗头像（account-modal）复用，返回始终可直接绘制的 displayedUrl 与失败标记。
// 边界：切换账号身份时先退回默认头像再加载新头像，防止残留上一账号画面；组件卸载或源地址变化时立即作废在途预加载。

export interface PreloadedAvatarOptions {
  readonly fallbackUrl?: string
  readonly identity?: () => string | number | undefined
}

export function usePreloadedAvatar(
  source: Readonly<Ref<string>>,
  options: PreloadedAvatarOptions = {},
) {
  const fallback = options.fallbackUrl || defaultAvatarUrl
  const displayedUrl = ref(fallback)
  const failed = ref(false)

  let loadToken = 0
  let activeLoader: HTMLImageElement | null = null

  const cancelPending = (): void => {
    loadToken += 1
    if (activeLoader) {
      activeLoader.onload = null
      activeLoader.onerror = null
      activeLoader = null
    }
  }

  const preload = (rawSource: string, switchedIdentity = false): void => {
    cancelPending()
    failed.value = false

    const trimmed = rawSource.trim()
    if (!trimmed) {
      displayedUrl.value = fallback
      return
    }

    if (displayedUrl.value === trimmed) {
      return
    }

    // 切换不同账号时先复位默认头像，避免在网络加载期间短暂停留上一账号头像。
    if (switchedIdentity) {
      displayedUrl.value = fallback
    }

    const token = loadToken
    const loader = new Image()
    loader.referrerPolicy = 'no-referrer'
    activeLoader = loader
    let settled = false

    const commitLoaded = (): void => {
      if (settled || token !== loadToken) return
      settled = true
      loader.onload = null
      loader.onerror = null
      activeLoader = null
      if (loader.naturalWidth > 0) {
        failed.value = false
        displayedUrl.value = trimmed
      } else {
        failed.value = true
        displayedUrl.value = fallback
      }
    }

    const finishDecode = (): void => {
      if (settled || token !== loadToken) return
      if (typeof loader.decode === 'function') {
        void loader.decode().then(commitLoaded, commitLoaded)
      } else {
        commitLoaded()
      }
    }

    loader.onload = finishDecode
    loader.onerror = () => {
      if (settled || token !== loadToken) return
      settled = true
      loader.onload = null
      loader.onerror = null
      activeLoader = null
      failed.value = true
      displayedUrl.value = fallback
    }

    loader.src = trimmed
    // 命中浏览器缓存时立即触发解码提交，避免额外等待异步回调。
    if (loader.complete && loader.naturalWidth > 0) {
      finishDecode()
    }
  }

  watch(
    [source, () => options.identity?.()],
    ([nextSource, nextIdentity], [, prevIdentity]) => {
      const switched = prevIdentity !== undefined && nextIdentity !== undefined && prevIdentity !== nextIdentity
      preload(nextSource, switched)
    },
    {immediate: true},
  )

  const handleRenderError = (): void => {
    if (displayedUrl.value === fallback) return
    failed.value = true
    displayedUrl.value = fallback
  }

  const markFailed = (): void => {
    cancelPending()
    failed.value = true
    displayedUrl.value = fallback
  }

  const retry = (): void => {
    preload(source.value, false)
  }

  onBeforeUnmount(() => {
    cancelPending()
  })

  return {
    displayedUrl: readonly(displayedUrl),
    failed: readonly(failed),
    handleRenderError,
    markFailed,
    retry,
  }
}
