import {computed, ref, shallowRef, watch} from 'vue'

import {accountSessionKey, accountUser} from '../../pages/services/account'
import {CoCreatorError, coCreatorErrorMessage} from '../../services/cocreator'
import {coCreatorActions, coCreatorRepository} from '../../services/cocreator-repository'
import {forumRepository} from '../../services/forum-repository'
import {
  COCREATOR_PROFILE_LIMITS, isSafeCoCreatorHttpsUrl,
  type CoCreatorProfile, type CoCreatorProject, type CoCreatorSocialLink,
} from '../../types/cocreator'

function emptyProfile(): CoCreatorProfile {
  return {tagline: '', bio: '', specialtyTags: [], projects: [], socialLinks: [], pinnedPostIds: [], accentTheme: 'default'}
}

function copyProfile(profile: CoCreatorProfile): CoCreatorProfile {
  return {
    ...profile, specialtyTags: [...profile.specialtyTags], pinnedPostIds: [...profile.pinnedPostIds],
    projects: profile.projects.map((project) => ({...project})),
    socialLinks: profile.socialLinks.map((link) => ({...link})),
  }
}

function moveItem<T>(items: T[], from: number, to: number): boolean {
  if (![from, to].every((index) => Number.isInteger(index) && index >= 0 && index < items.length) || from === to) return false
  const [item] = items.splice(from, 1)
  items.splice(to, 0, item)
  return true
}

function removeItem<T>(items: T[], index: number): void {
  if (Number.isInteger(index) && index >= 0 && index < items.length) items.splice(index, 1)
}

// =============== 定制主页草稿、置顶帖选择与保存 ===============
// 说明：由页面传入编辑器启用条件。切换会话清理草稿，刷新同一会话时保留正在编辑的内容。
export function useCoCreatorProfileEditor(enabled: () => boolean = () => true) {
  const profileQuery = coCreatorRepository.profile.use(() => true, enabled)
  const profile = computed(() => accountSessionKey.value ? profileQuery.data.value ?? null : null)
  const draft = ref(emptyProfile())
  const baseline = shallowRef<CoCreatorProfile | null>(null)
  const dirty = computed(() => baseline.value !== null && JSON.stringify(draft.value) !== JSON.stringify(baseline.value))
  const saving = ref(false)
  const saveError = shallowRef<Error | null>(null)

  const pinnedKeyword = ref('')
  const pinnedPage = ref(1)
  const pinnedPostsQuery = forumRepository.myPosts.use(
    () => ['published', pinnedKeyword.value.trim(), pinnedPage.value, 20] as const,
    () => enabled() && Boolean(profile.value),
  )

  function applyProfile(value: CoCreatorProfile | null): void {
    baseline.value = value
    draft.value = value ? copyProfile(value) : emptyProfile()
  }

  watch(profile, (value) => {
    if (value && !dirty.value) applyProfile(value)
  }, {immediate: true})
  watch(pinnedKeyword, () => { pinnedPage.value = 1 }, {flush: 'sync'})
  watch(accountSessionKey, () => {
    applyProfile(null)
    saving.value = false
    saveError.value = null
    pinnedKeyword.value = ''
    pinnedPage.value = 1
  }, {flush: 'sync'})

  function reset(): void {
    applyProfile(profile.value)
    saveError.value = null
  }

  function addProject(project: CoCreatorProject = {kind: 'opensource', name: '', url: ''}): boolean {
    if (draft.value.projects.length >= COCREATOR_PROFILE_LIMITS.projects) return false
    draft.value.projects.push({...project})
    return true
  }

  function addSocialLink(link: CoCreatorSocialLink = {platform: 'website', label: '', url: ''}): boolean {
    if (draft.value.socialLinks.length >= COCREATOR_PROFILE_LIMITS.socialLinks) return false
    draft.value.socialLinks.push({...link})
    return true
  }

  function removeProject(index: number): void { removeItem(draft.value.projects, index) }
  function removeSocialLink(index: number): void { removeItem(draft.value.socialLinks, index) }
  function moveProject(from: number, to: number): boolean { return moveItem(draft.value.projects, from, to) }
  function moveSocialLink(from: number, to: number): boolean { return moveItem(draft.value.socialLinks, from, to) }

  /** 保存前本地快速校验置顶帖 ID 规则与已缓存帖子可见性；最终所有权与公开状态由保存接口服务端裁定，避免保存前串行多发正文请求。 */
  async function validatePinnedPosts(ids: readonly number[] = draft.value.pinnedPostIds): Promise<void> {
    if (ids.length > COCREATOR_PROFILE_LIMITS.pinnedPosts || new Set(ids).size !== ids.length ||
        ids.some((id) => !Number.isSafeInteger(id) || id <= 0)) {
      throw new CoCreatorError('invalidPinnedPost', coCreatorErrorMessage('invalidPinnedPost'))
    }
    if (!ids.length) return
    const owner = accountUser.value?.ID
    const loadedById = new Map((pinnedPostsQuery.data.value?.list ?? []).map((post) => [post.id, post]))
    for (const id of ids) {
      const cached = loadedById.get(id)
      if (cached && (cached.status !== 'published' || (owner && cached.authorId !== owner))) {
        throw new CoCreatorError('invalidPinnedPost', coCreatorErrorMessage('invalidPinnedPost'))
      }
    }
  }

  async function save(): Promise<CoCreatorProfile | null> {
    const scope = accountSessionKey.value
    if (!scope || saving.value || !profile.value) return null
    const input = copyProfile(draft.value)
    saveError.value = null
    saving.value = true
    try {
      if ([...input.projects, ...input.socialLinks].some(({url}) => !isSafeCoCreatorHttpsUrl(url))) {
        throw new CoCreatorError('invalid', '项目和社交链接必须是有效的 HTTPS 地址。')
      }
      await validatePinnedPosts(input.pinnedPostIds)
      if (scope !== accountSessionKey.value) return null
      const result = await coCreatorActions.updateProfile(input)
      if (scope !== accountSessionKey.value) return null
      if (JSON.stringify(draft.value) === JSON.stringify(input)) applyProfile(result)
      else baseline.value = result
      return result
    } catch (error) {
      if (scope === accountSessionKey.value) {
        saveError.value = error instanceof Error ? error : new CoCreatorError('requestFailed', coCreatorErrorMessage('requestFailed'))
      }
      return null
    } finally {
      if (scope === accountSessionKey.value) saving.value = false
    }
  }

  return {
    profile, draft, dirty, loading: profileQuery.isFetching, error: profileQuery.error, saving, saveError,
    refresh: profileQuery.refetch, reset, save,
    addProject, removeProject, moveProject, addSocialLink, removeSocialLink, moveSocialLink,
    pinnedKeyword, pinnedPage, pinnedPosts: pinnedPostsQuery.data,
    pinnedPostsLoading: pinnedPostsQuery.isFetching, pinnedPostsError: pinnedPostsQuery.error, validatePinnedPosts,
  }
}
