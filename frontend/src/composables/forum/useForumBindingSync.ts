import {onActivated, onBeforeUnmount, watch} from 'vue'
import {releaseForumLocalPreviews} from '../../services/forum'
import type {
  ForumBlueprintDraft,
  ForumDraftBindings,
  ForumModDraft,
  ForumSelectedLocalFile,
} from '../../types/forum'
import {extractReferencedResourceSlots, isImageResourceSlot} from '../../utils/forum-markdown'

// =============== 正文与本地附件实时同步逻辑 ===============
// 说明：确保正文文本是附件存在性的唯一事实来源——一旦某项本地附件（图片/视频/蓝图/模组/存档）
//       不再出现在正文 [[resource:...]] 标记中，即刻从响应式 bindings 中移除，消除“未插入正文”滞留附件与阻塞报错。
// 使用：由发帖工作台（forum-post-editor-view.vue）、回复编辑器（forum-editor.vue）以及草稿存取/提交入口（useForumState.ts）共用。
// 边界：不删除远端 bindings.remote / bindings.takenDown 元数据；编辑器会话内提供轻量撤销暂存，
//       以便用户误删后按 Ctrl+Z 立即恢复绑定，切草稿、重置或卸载时自动释放所有未复用预览令牌。

interface StashedLocalBindings {
  images: Record<string, ForumSelectedLocalFile>
  video: ForumSelectedLocalFile | null
  blueprint: ForumBlueprintDraft | null
  mod: ForumModDraft | null
  save: ForumSelectedLocalFile | null
}

export interface UseForumBindingSyncOptions {
  readonly getBody: () => string
  readonly getBindings: () => ForumDraftBindings
  readonly enabled: () => boolean
  readonly allowPostOnlyResources: boolean
  readonly getResetKey?: () => string
}

// 收集当前绑定中仍处于活跃状态的本地预览令牌，防止释放仍在展示或已恢复使用的预览。
function collectActivePreviewTokens(bindings: ForumDraftBindings): Set<string> {
  const active = new Set<string>()
  for (const file of Object.values(bindings.images)) {
    if (file?.previewToken) active.add(file.previewToken)
  }
  if (bindings.video?.previewToken) {
    active.add(bindings.video.previewToken)
  }
  return active
}

/** 清理 bindings 中未在正文引用的本地附件，并返回待释放的预览令牌列表。 */
export function pruneUnreferencedLocalBindings(
  body: string,
  bindings: ForumDraftBindings,
  allowPostOnlyResources: boolean,
): string[] {
  const referenced = new Set(extractReferencedResourceSlots(body || ''))
  const releasedTokens: string[] = []

  for (const slot of Object.keys(bindings.images)) {
    if (!referenced.has(slot)) {
      const token = bindings.images[slot]?.previewToken
      if (token) releasedTokens.push(token)
      delete bindings.images[slot]
    }
  }

  if (allowPostOnlyResources) {
    if (bindings.video && !referenced.has('video')) {
      if (bindings.video.previewToken) releasedTokens.push(bindings.video.previewToken)
      bindings.video = null
    }
    if (bindings.blueprint && !referenced.has('blueprint')) {
      bindings.blueprint = null
    }
    if (bindings.mod && !referenced.has('mod')) {
      bindings.mod = null
    }
    if (bindings.save && !referenced.has('save')) {
      bindings.save = null
    }
  }

  return releasedTokens
}

/** 清理未在正文引用的本地附件并异步释放其受控预览令牌。 */
export function pruneAndReleaseUnreferencedBindings(
  body: string,
  bindings: ForumDraftBindings,
  allowPostOnlyResources: boolean,
): void {
  const tokens = pruneUnreferencedLocalBindings(body, bindings, allowPostOnlyResources)
  if (tokens.length > 0) {
    void releaseForumLocalPreviews(tokens)
  }
}

export function useForumBindingSync(options: UseForumBindingSyncOptions) {
  const stash: StashedLocalBindings = {
    images: {},
    video: null,
    blueprint: null,
    mod: null,
    save: null,
  }

  function releaseTokensIfUnused(tokens: string[]): void {
    if (!tokens.length) return
    const active = collectActivePreviewTokens(options.getBindings())
    const stale = tokens.filter((token) => Boolean(token) && !active.has(token))
    if (stale.length) {
      void releaseForumLocalPreviews(stale)
    }
  }

  function discardStashedSlot(slot: string): void {
    const tokens: string[] = []
    if (isImageResourceSlot(slot)) {
      const prev = stash.images[slot]
      if (prev?.previewToken) tokens.push(prev.previewToken)
      delete stash.images[slot]
    } else if (slot === 'video') {
      if (stash.video?.previewToken) tokens.push(stash.video.previewToken)
      stash.video = null
    } else if (slot === 'blueprint') {
      stash.blueprint = null
    } else if (slot === 'mod') {
      stash.mod = null
    } else if (slot === 'save') {
      stash.save = null
    }
    releaseTokensIfUnused(tokens)
  }

  function clearStash(): void {
    const tokens: string[] = []
    for (const file of Object.values(stash.images)) {
      if (file?.previewToken) tokens.push(file.previewToken)
    }
    if (stash.video?.previewToken) tokens.push(stash.video.previewToken)
    stash.images = {}
    stash.video = null
    stash.blueprint = null
    stash.mod = null
    stash.save = null
    releaseTokensIfUnused(tokens)
  }

  function hasStashedImageSlot(slot: string): boolean {
    return Boolean(stash.images[slot])
  }

  // 将指定槽位从响应式 bindings 移除，并移入当前编辑会话撤销暂存（便于 Ctrl+Z 恢复）。
  function stashAndRemoveBinding(slot: string): void {
    const bindings = options.getBindings()
    if (isImageResourceSlot(slot)) {
      const file = bindings.images[slot]
      if (file) {
        const oldToken = stash.images[slot]?.previewToken
        stash.images[slot] = file
        delete bindings.images[slot]
        if (oldToken && oldToken !== file.previewToken) {
          releaseTokensIfUnused([oldToken])
        }
      }
      return
    }
    if (!options.allowPostOnlyResources) return
    if (slot === 'video' && bindings.video) {
      const oldToken = stash.video?.previewToken
      stash.video = bindings.video
      bindings.video = null
      if (oldToken && oldToken !== stash.video.previewToken) {
        releaseTokensIfUnused([oldToken])
      }
    } else if (slot === 'blueprint' && bindings.blueprint) {
      stash.blueprint = bindings.blueprint
      bindings.blueprint = null
    } else if (slot === 'mod' && bindings.mod) {
      stash.mod = bindings.mod
      bindings.mod = null
    } else if (slot === 'save' && bindings.save) {
      stash.save = bindings.save
      bindings.save = null
    }
  }

  // 按当前正文引用集合同步本地附件：撤销恢复重新出现的槽位，并立即删除正文中已不存在的槽位。
  function syncBindingsWithBody(): void {
    if (!options.enabled()) return
    const bindings = options.getBindings()
    const referenced = new Set(extractReferencedResourceSlots(options.getBody() || ''))

    // 1. 优先恢复因 Ctrl+Z 或源码粘贴重新出现在正文中的已暂存槽位。
    for (const slot of referenced) {
      if (isImageResourceSlot(slot)) {
        if (!bindings.images[slot] && stash.images[slot]) {
          bindings.images[slot] = stash.images[slot]
          delete stash.images[slot]
        }
        continue
      }
      if (!options.allowPostOnlyResources) continue
      if (slot === 'video' && !bindings.video && stash.video) {
        bindings.video = stash.video
        stash.video = null
      } else if (slot === 'blueprint' && !bindings.blueprint && stash.blueprint) {
        bindings.blueprint = stash.blueprint
        stash.blueprint = null
      } else if (slot === 'mod' && !bindings.mod && stash.mod) {
        bindings.mod = stash.mod
        stash.mod = null
      } else if (slot === 'save' && !bindings.save && stash.save) {
        bindings.save = stash.save
        stash.save = null
      }
    }

    // 2. 立即移除所有已不在正文中的本地附件，确保附件列表、计数与提交载荷与正文严格一致。
    for (const slot of Object.keys(bindings.images)) {
      if (!referenced.has(slot)) {
        stashAndRemoveBinding(slot)
      }
    }
    if (options.allowPostOnlyResources) {
      if (bindings.video && !referenced.has('video')) {
        stashAndRemoveBinding('video')
      }
      if (bindings.blueprint && !referenced.has('blueprint')) {
        stashAndRemoveBinding('blueprint')
      }
      if (bindings.mod && !referenced.has('mod')) {
        stashAndRemoveBinding('mod')
      }
      if (bindings.save && !referenced.has('save')) {
        stashAndRemoveBinding('save')
      }
    }
  }

  watch(
    () => [options.getBody(), options.enabled()] as const,
    ([, enabled]) => {
      if (enabled) syncBindingsWithBody()
    },
    {immediate: true},
  )

  if (options.getResetKey) {
    watch(options.getResetKey, () => {
      clearStash()
    })
  }

  onActivated(() => {
    if (options.enabled()) syncBindingsWithBody()
  })

  onBeforeUnmount(() => {
    clearStash()
  })

  return {
    syncBindingsWithBody,
    stashAndRemoveBinding,
    discardStashedSlot,
    hasStashedImageSlot,
    clearStash,
  }
}
