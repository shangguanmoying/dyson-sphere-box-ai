<script setup lang="ts">
import {
  ArrowLeft,
  Award,
  Ban,
  Calendar,
  Camera,
  Check,
  ChevronRight,
  FileText,
  Loader2,
  Mail,
  MessageSquare,
  MessageSquareOff,
  MoreHorizontal,
  Package,
  Pencil,
  PenSquare,
  Phone,
  Pin,
  RotateCcw,
  Search,
  ShieldCheck,
  SlidersHorizontal,
  UserRound,
  X,
} from '@lucide/vue'
import {useMessage, type DropdownOption} from 'naive-ui'
import {computed, h, nextTick, onDeactivated, ref, watch, type Component, type VNode} from 'vue'
import AvatarCropperModal from '../common/avatar-cropper-modal.vue'
import ForumMuteBanner from './forum-mute-banner.vue'
import CoCreatorProfileInlineStudio from './co-creator-profile-inline-studio.vue'
import CoCreatorProfileShowcase from './co-creator-profile-showcase.vue'
import CoCreatorSocialIcon from './co-creator-social-icon.vue'
import ForumGovernanceModal, {type GovernanceModalIntent} from './forum-governance-modal.vue'
import {
  buildCoCreatorAccentStyle,
  extractCoCreatorUrlHost,
  getDirectionLabel,
  getSocialPlatformLabel,
  openSafeCoCreatorUrl,
} from './forum-author-profile-meta'
import ForumBannerCropperModal from './forum-banner-cropper-modal.vue'
import ForumFeaturedBadge from './forum-featured-badge.vue'
import ForumMediaImage from './forum-media-image.vue'
import ForumQuietPostList from './forum-quiet-post-list.vue'
import ForumSelfStudioFeed from './forum-self-studio-feed.vue'
import ForumStudioChart from './forum-studio-chart.vue'
import UserTitleBadge from '../common/user-title-badge.vue'
import {useThemeMode} from '../../composables/useThemeMode'
import {useCropImagePicker} from '../../composables/useCropImagePicker'
import {
  accountAvatarUploading,
  accountSessionKey,
  accountUser,
  accountVerifiedEmail,
  defaultAvatarUrl,
  requestOpenAccountModal,
  resolveAvatarUrl,
  updateSelfInfo,
  uploadAccountAvatar,
} from '../../pages/services/account'
import {serverAddressReady, serverEffectiveAddress} from '../../pages/services/server'
import {buildForumMediaUrl, cropImageTypes} from '../../services/forum'
import {forumRepository} from '../../services/forum-repository'
import {useCoCreatorProfileEditor} from '../../composables/forum/useCoCreatorProfileEditor'
import {useForumAuthorCover} from '../../composables/forum/useForumAuthorCover'
import {isSafeCoCreatorHttpsUrl, type AuthorCoCreator} from '../../types/cocreator'
import type {
  ForumAuthorProfile,
  ForumLocalDraftSummary,
  ForumMyOverview,
  ForumMyPostFilterStatus,
  ForumMyPostSummary,
  ForumPostResourceKind,
  ForumPostSummary,
} from '../../types/forum'
import type {ForumAuthorSort, ForumMySection} from '../../composables/forum/useForumState'

// =============== 社区论坛作者主页（知乎风格双栏） ===============
// 说明：顶部展示作者名片横幅与方形圆角头像，下方 7:3 布局呈现帖子流与右侧创作成就/本人创作管理仪表卡。
// 交互：访问他人主页展示公开帖子流（搜索与排序）；访问本人主页集成封面扩展菜单、头像点击上传、昵称与邮箱/手机行内编辑，左栏承接全状态帖子管理与本地草稿箱。
// 边界：头像加载失败自动回退盒子默认头像；封面缺失或加载失败时不占位；邮箱与手机仅本人主页展示与编辑。

const props = withDefaults(defineProps<{
  readonly profile: ForumAuthorProfile | null
  readonly profileLoading: boolean
  readonly profileError: string
  readonly posts: ForumPostSummary[]
  readonly postsTotal: number
  readonly postsPage: number
  readonly postsPageSize: number
  readonly postsLoading: boolean
  readonly animatePosts: boolean
  readonly postsError: string
  readonly search: string
  readonly sort: ForumAuthorSort
  readonly isSelf: boolean
  readonly overview: ForumMyOverview | null
  readonly overviewLoading?: boolean
  readonly mySection: ForumMySection
  readonly myStatus: ForumMyPostFilterStatus
  readonly mySearch: string
  readonly myPosts: ForumMyPostSummary[]
  readonly myPostsTotal: number
  readonly myPostsPage: number
  readonly myPostsPageSize: number
  readonly myPostsLoading: boolean
  readonly animateMyPosts: boolean
  readonly myPostsError: string
  readonly deletingPostId: number
  readonly localDrafts: ForumLocalDraftSummary[]
  readonly localDraftsLoading: boolean
  readonly backLabel: string
  readonly showBack?: boolean
  readonly bannerUploading?: boolean
}>(), {
  showBack: true,
  overviewLoading: false,
})

const emit = defineEmits<{
  (event: 'back'): void
  (event: 'retry-profile'): void
  (event: 'retry-posts'): void
  (event: 'update:search', value: string): void
  (event: 'update:sort', value: ForumAuthorSort): void
  (event: 'change-page', page: number): void
  (event: 'open-post', postId: number): void
  (event: 'update:my-section', section: ForumMySection): void
  (event: 'update:my-status', status: ForumMyPostFilterStatus): void
  (event: 'update:my-search', keyword: string): void
  (event: 'change-my-page', page: number): void
  (event: 'refresh-self'): void
  (event: 'open-my-post', item: ForumMyPostSummary): void
  (event: 'edit-post', postId: number): void
  (event: 'delete-post', postId: number): void
  (event: 'open-draft', draftId: number): void
  (event: 'delete-draft', draftId: number): void
  (event: 'select-studio-filter', status: ForumMyPostFilterStatus, section: ForumMySection): void
  (event: 'open-compose'): void
  (event: 'upload-banner', payload: {fileName: string; contentBase64: string; done: (ok: boolean) => void}): void
  (event: 'delete-banner'): void
  (event: 'open-titles'): void
}>()

type InlineProfileField = 'nickName' | 'phone'

const message = useMessage()
const {isDarkMode} = useThemeMode()
const limitsQuery = forumRepository.limits.use(() => true)
const avatarFailed = ref(false)
const profileCustomizerOpen = ref(false)
const customizerExitConfirmOpen = ref(false)
const governanceModalOpen = ref(false)
const governanceIntent = ref<GovernanceModalIntent | null>(null)
const avatarCropperOpen = ref(false)
const pendingAvatarFile = ref<File | null>(null)
const bannerDragOver = ref(false)
const bannerCropperOpen = ref(false)
const bannerResetConfirmOpen = ref(false)
const pendingBannerFile = ref<File | null>(null)
// 按帖子 ID 记录失败时的封面地址，静默刷新仅清理已移除或封面 URL 已变更的条目，避免重复请求已知裂图。
const failedCovers = ref<Record<number, string>>({})
const showAllAuthorTitles = ref(false)
watch(avatarCropperOpen, (open) => {
  if (!open) pendingAvatarFile.value = null
})
watch(bannerCropperOpen, (open) => {
  if (!open) pendingBannerFile.value = null
})

const guestFeedSkeletonRows = [
  {hasCover: true, titleWidth: '72%', excerptWidths: ['96%', '88%', '64%'], catWidth: '52px', hasResources: true},
  {hasCover: false, titleWidth: '58%', excerptWidths: ['92%', '74%'], catWidth: '60px', hasResources: false},
  {hasCover: true, titleWidth: '66%', excerptWidths: ['94%', '82%', '56%'], catWidth: '48px', hasResources: true},
  {hasCover: false, titleWidth: '76%', excerptWidths: ['88%', '62%'], catWidth: '56px', hasResources: false},
] as const

const selfProfileManageSkeletonRows = [
  {titleWidth: '64%', hasStatus: false},
  {titleWidth: '54%', hasStatus: true},
  {titleWidth: '72%', hasStatus: false},
  {titleWidth: '60%', hasStatus: false},
] as const

const selfProfileStatusSkeletons = [52, 64, 58, 58, 56] as const

// =============== 本人资料行内编辑状态 ===============
// 说明：支持点击头像即时上传，以及双击昵称、手机在主页头部直接修改并同步全局账号状态；邮箱仅支持首次验证绑定，已验证后只读。
const editingField = ref<InlineProfileField | null>(null)
const inlineDraft = ref('')
const profileSaving = ref(false)
const inlineInputRef = ref<HTMLInputElement | null>(null)
const selfVerifiedEmail = accountVerifiedEmail
const selfLegacyEmail = computed(() => (
  selfVerifiedEmail.value ? '' : (accountUser.value?.email?.trim() ?? '')
))

function openEmailBinding(): void {
  if (!props.isSelf || selfVerifiedEmail.value) return
  requestOpenAccountModal('bindEmail')
}

const displayedNickName = computed(() => {
  if (props.isSelf) {
    return accountUser.value?.nickName?.trim() || props.profile?.nickName || '戴森球玩家'
  }
  return props.profile?.nickName || '戴森球玩家'
})

const rawAvatarSource = computed(() => {
  if (props.isSelf) {
    return accountUser.value?.headerImg ?? props.profile?.avatar ?? ''
  }
  return props.profile?.avatar ?? ''
})

watch(rawAvatarSource, () => {
  avatarFailed.value = false
})

watch(() => [accountSessionKey.value, props.profile?.authorId, props.isSelf] as const, () => {
  avatarCropperOpen.value = false
  pendingAvatarFile.value = null
  bannerCropperOpen.value = false
  bannerResetConfirmOpen.value = false
  pendingBannerFile.value = null
  bannerDragOver.value = false
  editingField.value = null
  inlineDraft.value = ''
  showAllAuthorTitles.value = false
  profileCustomizerOpen.value = false
  customizerExitConfirmOpen.value = false
  governanceModalOpen.value = false
  governanceIntent.value = null
})

// =============== 共创定制开发者主页与账号治理状态 ===============
// 说明：活跃共创者呈现定制标语、强调色、视频社交矩阵、精选项目与置顶代表帖；普通用户主页维持原貌。
//       本人点击「定制主页」后在原位切入实时预览编辑模式，顶部真实 Hero 名片与简介项目区随草稿同步更新。
// 边界：治理按钮严格由服务端下发的 governanceTarget.canMute / canBan 驱动，无权限访问者完全不可见。
const activeCoCreator = computed(() => (props.profile?.coCreator?.active ? props.profile.coCreator : null))
const canCustomizeProfile = computed(() => Boolean(
  props.isSelf
  && (activeCoCreator.value || limitsQuery.data.value?.coCreatorPrivileges?.includes('custom_profile')),
))
const isCustomizingProfile = computed(() => Boolean(canCustomizeProfile.value && profileCustomizerOpen.value))
const profileEditor = useCoCreatorProfileEditor(() => isCustomizingProfile.value)

watch(canCustomizeProfile, (allowed) => {
  if (!allowed) {
    profileCustomizerOpen.value = false
    customizerExitConfirmOpen.value = false
  }
})

// 定制模式下将草稿实时投影到上方真实 Hero 名片与简介项目区，过滤尚未填写名称的空白草稿条目避免占位闪烁。
const displayedCoCreator = computed<AuthorCoCreator | null>(() => {
  if (isCustomizingProfile.value && profileEditor.profile.value) {
    const draft = profileEditor.draft.value
    return {
      active: true,
      directions: activeCoCreator.value?.directions ?? [],
      grantedAt: activeCoCreator.value?.grantedAt ?? '',
      profile: {
        ...draft,
        projects: draft.projects.filter((item) => item.name.trim() || item.summary?.trim() || item.repoSlug?.trim()),
        socialLinks: draft.socialLinks.filter((item) => item.label.trim()),
      },
      pinnedPosts: activeCoCreator.value?.pinnedPosts ?? [],
    }
  }
  return activeCoCreator.value
})
const coCreatorProfile = computed(() => displayedCoCreator.value?.profile ?? null)
const coCreatorAccentStyle = computed(() => (
  displayedCoCreator.value ? buildCoCreatorAccentStyle(coCreatorProfile.value?.accentTheme, isDarkMode.value) : undefined
))
const coCreatorSocialLinks = computed(() => coCreatorProfile.value?.socialLinks ?? [])
const coCreatorPinnedPosts = computed(() => (displayedCoCreator.value?.pinnedPosts ?? []).slice(0, 2))
const hasCoCreatorProfileStrip = computed(() => Boolean(
  displayedCoCreator.value
  && (
    coCreatorProfile.value?.tagline?.trim()
    || (displayedCoCreator.value.directions?.length ?? 0) > 0
    || (coCreatorProfile.value?.specialtyTags?.length ?? 0) > 0
    || coCreatorSocialLinks.value.length > 0
  ),
))

function requestExitProfileCustomizer(): void {
  if (profileEditor.saving.value) return
  if (profileEditor.dirty.value) {
    customizerExitConfirmOpen.value = true
    return
  }
  profileCustomizerOpen.value = false
}

function toggleProfileCustomizer(): void {
  if (isCustomizingProfile.value) {
    requestExitProfileCustomizer()
  } else {
    profileCustomizerOpen.value = true
  }
}

function discardAndExitCustomizer(): void {
  profileEditor.reset()
  customizerExitConfirmOpen.value = false
  profileCustomizerOpen.value = false
}

function handleProfileCustomizerSaved(): void {
  // coCreatorActions.updateProfile 已同步写入本人作者档案缓存并触发单次后台对账刷新，此处不再重复触发竞争性的 retry-profile。
  customizerExitConfirmOpen.value = false
  profileCustomizerOpen.value = false
}

function handleStudioChartFilter(status: ForumMyPostFilterStatus, section: ForumMySection): void {
  if (isCustomizingProfile.value) {
    if (profileEditor.dirty.value) {
      message.info('当前有未保存的主页定制更改，请先保存或返回')
      return
    }
    profileCustomizerOpen.value = false
  }
  emit('select-studio-filter', status, section)
}

const selfMuteStatus = computed(() => (
  props.isSelf && accountSessionKey.value ? limitsQuery.data.value?.muteStatus ?? null : null
))

const governanceTarget = computed(() => (!props.isSelf ? props.profile?.governanceTarget ?? null : null))
const isTargetBanned = computed(() => governanceTarget.value?.enable === 2)
const hasGovernanceControls = computed(() => Boolean(
  governanceTarget.value && (governanceTarget.value.canMute || governanceTarget.value.canBan),
))

function handleOpenSocialLink(url: string): void {
  if (!isSafeCoCreatorHttpsUrl(url) || !openSafeCoCreatorUrl(url)) {
    message.warning('该外链地址无效或不受支持，已阻止打开')
  }
}

function openGovernanceAction(kind: 'mute' | 'unmute' | 'ban' | 'unban'): void {
  if (!props.profile || props.isSelf) return
  governanceIntent.value = {
    kind,
    userId: props.profile.authorId,
    nickName: displayedNickName.value,
  }
  governanceModalOpen.value = true
}

function coverUrlOf(item: Pick<ForumPostSummary, 'coverResourceId'>): string {
  return item.coverResourceId ? buildForumMediaUrl(item.coverResourceId) : ''
}

function isCoverFailed(item: Pick<ForumPostSummary, 'id' | 'coverResourceId'>): boolean {
  const url = coverUrlOf(item)
  return Boolean(url && failedCovers.value[item.id] === url)
}

watch(() => props.posts, (list) => {
  const current = failedCovers.value
  const keys = Object.keys(current)
  if (!keys.length) return
  const activeUrls = new Map<number, string>()
  for (const post of list) {
    const url = coverUrlOf(post)
    if (url) activeUrls.set(post.id, url)
  }
  const next: Record<number, string> = {}
  let changed = false
  for (const key of keys) {
    const id = Number(key)
    const failedUrl = current[id]
    if (activeUrls.get(id) === failedUrl) {
      next[id] = failedUrl
    } else {
      changed = true
    }
  }
  if (changed) failedCovers.value = next
})

const resolvedAvatar = computed(() => {
  if (avatarFailed.value || !rawAvatarSource.value) return defaultAvatarUrl
  return resolveAvatarUrl(rawAvatarSource.value, serverEffectiveAddress.value, serverAddressReady.value) || defaultAvatarUrl
})

const hasCustomBanner = computed(() => Boolean(props.profile?.banner?.trim()))

const authorLevelPercent = computed(() => {
  const lv = props.profile?.level
  if (!lv) return 0
  if (lv.isMax) return 100
  const span = Math.max(1, lv.nextLevelExp - lv.currentLevelExp)
  const gained = Math.max(0, lv.exp - lv.currentLevelExp)
  return Math.min(100, Math.round((gained / span) * 100))
})

const authorUnlockedTitles = computed(() => props.profile?.titles ?? [])

const visibleAuthorTitles = computed(() => (
  showAllAuthorTitles.value ? authorUnlockedTitles.value : authorUnlockedTitles.value.slice(0, 8)
))

const hasTitleAsideCard = computed(() => (
  props.isSelf || Boolean(props.profile?.level) || authorUnlockedTitles.value.length > 0
))

// =============== 主页封面与头衔底图合并策略 ===============
// 说明：区分用户自定义横幅与头衔默认封面；当未设置自定义封面（或加载失败回退）时，将顶部横幅与底部资料区合为整卡统一底图，避免同一头衔封面上下重复渲染。
const {customUrl: resolvedCustomBannerUrl, titleUrl: resolvedTitleCoverUrl, onError: onAuthorCoverError} = useForumAuthorCover(
  () => props.profile?.authorId,
  () => props.profile?.banner,
  () => props.profile?.equippedTitle?.coverImage,
)

const isUnifiedTitleCover = computed(() => (
  !resolvedCustomBannerUrl.value && Boolean(resolvedTitleCoverUrl.value)
))

const hasBannerVisual = computed(() => (
  Boolean(resolvedCustomBannerUrl.value) || isUnifiedTitleCover.value
))

// =============== 封面右上角扩展菜单 ===============
// 说明：将上传/更换封面与恢复默认封面收纳到单个扩展图标按钮中；恢复默认前需二次确认弹窗。
function renderMenuIcon(icon: Component): () => VNode {
  return () => h(icon, {size: 14})
}

const bannerMenuOptions = computed<DropdownOption[]>(() => {
  const options: DropdownOption[] = [
    {
      label: hasCustomBanner.value ? '更换封面' : '上传封面',
      key: 'upload',
      icon: renderMenuIcon(Camera),
    },
  ]
  if (hasCustomBanner.value) {
    options.push({type: 'divider', key: 'divider-reset'})
    options.push({
      label: '恢复默认封面',
      key: 'reset',
      icon: renderMenuIcon(RotateCcw),
      props: {style: 'color: var(--ds-error);'},
    })
  }
  return options
})

function handleBannerMenuSelect(key: string | number): void {
  if (key === 'upload') {
    openBannerPicker()
  } else if (key === 'reset') {
    bannerResetConfirmOpen.value = true
  }
}

function confirmDeleteBanner(): void {
  bannerResetConfirmOpen.value = false
  emit('delete-banner')
}

// =============== 本人头像裁剪上传与资料行内编辑 ===============
// 说明：选图或拖入头像后先进入 1:1 裁剪弹窗确认再上传；资料字段复用账号服务校验规则，避免与账号弹窗不一致。
const {pick: openAvatarPicker, picking: avatarPicking} = useCropImagePicker(
  'avatar',
  () => props.isSelf && !accountAvatarUploading.value
    ? `${accountSessionKey.value}:${props.profile?.authorId}:${avatarCropperOpen.value}`
    : undefined,
  (file) => {
    pendingAvatarFile.value = file
    avatarCropperOpen.value = true
  },
)

async function handleAvatarCropConfirm(file: File): Promise<void> {
  if (!props.isSelf || accountAvatarUploading.value) return
  try {
    await uploadAccountAvatar(file)
    avatarFailed.value = false
    avatarCropperOpen.value = false
    pendingAvatarFile.value = null
    message.success('头像已上传并保存')
  } catch (error) {
    message.error(error instanceof Error ? error.message : String(error))
  }
}

function startInlineEdit(field: InlineProfileField): void {
  if (!props.isSelf || profileSaving.value || !accountUser.value) return
  editingField.value = field
  if (field === 'nickName') {
    inlineDraft.value = accountUser.value.nickName || displayedNickName.value
  } else {
    inlineDraft.value = accountUser.value[field] ?? ''
  }
  void nextTick(() => {
    inlineInputRef.value?.focus()
    inlineInputRef.value?.select()
  })
}

function cancelInlineEdit(): void {
  if (profileSaving.value) return
  editingField.value = null
  inlineDraft.value = ''
}

async function commitInlineEdit(): Promise<void> {
  const field = editingField.value
  const current = accountUser.value
  if (!field || profileSaving.value || !current) return

  const nextValue = inlineDraft.value.trim()
  const prevValue = (field === 'nickName'
    ? (current.nickName || props.profile?.nickName || '')
    : (current[field] ?? '')
  ).trim()

  if (nextValue === prevValue) {
    editingField.value = null
    inlineDraft.value = ''
    return
  }

  if (field === 'nickName') {
    const nickLength = Array.from(nextValue).length
    if (!nickLength || nickLength > 32) {
      message.warning('昵称需填写 1 至 32 个字符。')
      return
    }
  } else if (field === 'phone') {
    if (nextValue && (nextValue.length > 32 || !/^[0-9+ ()-]+$/.test(nextValue) || !/[0-9]/.test(nextValue))) {
      message.warning('请输入有效的手机号。')
      return
    }
  }

  profileSaving.value = true
  try {
    const updated = await updateSelfInfo({[field]: nextValue})
    editingField.value = null
    inlineDraft.value = ''
    if (!updated) {
      message.warning('资料已保存，最新账号信息读取失败，可稍后重试。')
    } else if (field === 'nickName') {
      message.success('昵称已更新')
    } else {
      message.success(nextValue ? '手机号已更新' : '手机号已清除')
    }
  } catch (error) {
    message.error(error instanceof Error ? error.message : String(error))
  } finally {
    profileSaving.value = false
  }
}

function handleInlineBlur(field: InlineProfileField): void {
  if (editingField.value !== field || profileSaving.value) return
  const current = accountUser.value
  const prevValue = (field === 'nickName'
    ? (current?.nickName || props.profile?.nickName || '')
    : (current?.[field] ?? '')
  ).trim()
  const nextValue = inlineDraft.value.trim()
  if (nextValue === prevValue || (field === 'nickName' && !nextValue)) {
    cancelInlineEdit()
    return
  }
  void commitInlineEdit()
}

// =============== 个人主页封面选择与拖放裁剪 ===============
// 说明：本人主页支持点击按钮选图或直接拖拽图片到横幅区，进入 5:1 裁剪弹窗确认后上传。
const {pick: openBannerPicker, picking: bannerPicking} = useCropImagePicker(
  'authorBanner',
  () => props.isSelf && !props.bannerUploading
    ? `${accountSessionKey.value}:${props.profile?.authorId}:${bannerCropperOpen.value}`
    : undefined,
  openBannerCropper,
)

function openBannerCropper(file: File): void {
  if (!props.isSelf || props.bannerUploading) return
  if (!cropImageTypes.includes(file.type)) {
    message.warning('请选择 JPEG、PNG、WebP、GIF 或 BMP 格式的封面图片')
    return
  }
  pendingBannerFile.value = file
  bannerCropperOpen.value = true
}

function handleBannerDragOver(event: DragEvent): void {
  if (!props.isSelf || props.bannerUploading || bannerPicking.value) return
  const transfer = event.dataTransfer
  if (!transfer?.types.includes('Files')) return
  bannerDragOver.value = true
  transfer.dropEffect = 'copy'
}

function handleBannerDragLeave(event: DragEvent): void {
  if (
    event.currentTarget instanceof Element
    && event.relatedTarget instanceof Node
    && event.currentTarget.contains(event.relatedTarget)
  ) {
    return
  }
  bannerDragOver.value = false
}

onDeactivated(() => {
  bannerDragOver.value = false
  bannerResetConfirmOpen.value = false
  profileCustomizerOpen.value = false
  governanceModalOpen.value = false
  if (!profileSaving.value) {
    editingField.value = null
    inlineDraft.value = ''
  }
  if (!accountAvatarUploading.value) {
    avatarCropperOpen.value = false
    pendingAvatarFile.value = null
  }
  if (!props.bannerUploading) {
    bannerCropperOpen.value = false
    pendingBannerFile.value = null
  }
})

function handleBannerDrop(event: DragEvent): void {
  bannerDragOver.value = false
  if (!props.isSelf || props.bannerUploading || bannerPicking.value) return
  const files = event.dataTransfer?.files
  if (!files?.length) return
  if (files.length !== 1) {
    message.warning('请一次拖入一张封面图片')
    return
  }
  openBannerCropper(files[0])
}

function handleBannerCropConfirm(payload: {fileName: string; contentBase64: string}): void {
  emit('upload-banner', {
    ...payload,
    done: (ok) => {
      if (ok) {
        bannerCropperOpen.value = false
        pendingBannerFile.value = null
      }
    },
  })
}

function formatJoinDate(raw?: string): string {
  if (!raw) return ''
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return ''
  return `${date.getFullYear()} 年 ${date.getMonth() + 1} 月加入`
}

function formatPostDate(raw?: string): string {
  if (!raw) return '—'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return raw
  const now = new Date()
  const pad = (n: number) => String(n).padStart(2, '0')
  if (date.toDateString() === now.toDateString()) {
    return `今天 ${pad(date.getHours())}:${pad(date.getMinutes())}`
  }
  if (date.getFullYear() === now.getFullYear()) {
    return `${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
  }
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
}

const resourceKindText: Record<ForumPostResourceKind, string> = {
  blueprint: '蓝图',
  save: '存档',
  mod: '模组',
  video: '视频',
}

function formatResourceSummary(types?: ForumPostResourceKind[]): string {
  if (!types?.length) return ''
  const labels = types.map((item) => resourceKindText[item]).filter(Boolean)
  return labels.length ? `附带${labels.join('、')}` : ''
}

function handleCoverError(item: Pick<ForumPostSummary, 'id' | 'coverResourceId'>): void {
  const url = coverUrlOf(item)
  if (!url || failedCovers.value[item.id] === url) return
  failedCovers.value = {...failedCovers.value, [item.id]: url}
}

function onSearchInput(event: Event): void {
  const target = event.target as HTMLInputElement
  emit('update:search', target.value)
}
</script>

<template>
  <!-- ~ 作者主页滚动舞台 -->
  <!-- * 说明：顶部整宽作者资料卡 + 下方 7:3 非对称主列表与侧边栏，无帖子分类切换 -->
  <!-- * 交互：行内搜索防抖筛选标题与正文，排序按钮切换「最新」与「最多回复」，点击帖子进入阅读详情 -->
  <!-- * 边界：作者不存在时呈现柔和错误态与返回入口；本人主页额外呈现创作管理快捷卡 -->
  <div class="author-scroll">
    <div class="author-shell">
      <div v-if="showBack" class="author-crumb">
        <button type="button" class="crumb-back" @click="emit('back')">
          <ArrowLeft :size="15" />
          <span>{{ backLabel }}</span>
        </button>
      </div>

      <!-- 资料加载失败 -->
      <div v-if="profileError && !profile" class="author-card author-state-card">
        <p class="state-title">无法访问该作者主页</p>
        <p class="state-desc">{{ profileError }}</p>
        <div class="state-actions">
          <n-button size="small" secondary @click="emit('retry-profile')">重试</n-button>
          <n-button v-if="showBack" size="small" @click="emit('back')">{{ backLabel }}</n-button>
        </div>
      </div>

      <!-- 资料与双栏完整实景骨架屏 -->
      <template v-else-if="profileLoading && !profile">
        <header class="author-card profile-card" role="status" :aria-label="isSelf ? '正在读取个人主页' : '正在读取作者主页'">
          <div class="profile-banner" aria-hidden="true">
            <span class="skel-fill ds-skel ds-skel-soft" />
            <div v-if="isSelf" class="profile-banner-tools">
              <span class="skel-banner-menu ds-skel ds-skel-round" />
            </div>
          </div>

          <div class="profile-body" aria-hidden="true">
            <div class="profile-avatar-box">
              <span class="skel-fill ds-skel" />
            </div>

            <div class="profile-main">
              <div class="profile-name-row">
                <div class="profile-identity">
                  <span class="ds-skel ds-skel-strong" style="width: 160px; height: 24px;" />
                  <span v-if="isSelf" class="ds-skel ds-skel-soft" style="width: 64px; height: 22px;" />
                </div>

                <div v-if="isSelf" class="profile-contact-strip">
                  <span class="skel-contact-chip ds-skel ds-skel-soft ds-skel-round" style="width: 136px;" />
                  <span class="skel-contact-chip ds-skel ds-skel-soft ds-skel-round" style="width: 112px;" />
                </div>
              </div>

              <div class="profile-bottom-row">
                <div class="profile-meta">
                  <span v-if="isSelf" class="ds-skel ds-skel-soft" style="width: 82px; height: 14px;" />
                  <span class="ds-skel ds-skel-soft" style="width: 108px; height: 14px;" />
                  <span class="ds-skel ds-skel-soft" style="width: 88px; height: 14px;" />
                </div>

                <div v-if="isSelf" class="profile-actions">
                  <span class="ds-skel ds-skel-round" style="width: 96px; height: 34px;" />
                </div>
              </div>
            </div>
          </div>
        </header>

        <div class="author-columns" aria-hidden="true">
          <section v-if="isSelf" class="author-card feed-card">
            <header class="skel-studio-head">
              <div class="skel-studio-tabs">
                <span class="skel-studio-tab is-active">
                  <span class="ds-skel ds-skel-strong" style="width: 64px; height: 14px;" />
                  <span class="ds-skel ds-skel-soft" style="width: 22px; height: 18px;" />
                </span>
                <span class="skel-studio-tab">
                  <span class="ds-skel ds-skel-soft" style="width: 48px; height: 14px;" />
                  <span class="ds-skel ds-skel-soft" style="width: 20px; height: 18px;" />
                </span>
              </div>
              <div class="skel-studio-controls">
                <span class="ds-skel ds-skel-soft ds-skel-round" style="width: 186px; height: 30px;" />
                <span class="ds-skel ds-skel-soft ds-skel-round" style="width: 30px; height: 30px;" />
              </div>
            </header>

            <div class="skel-status-bar">
              <span
                v-for="(width, idx) in selfProfileStatusSkeletons"
                :key="idx"
                class="ds-skel ds-skel-soft ds-skel-round"
                :style="{width: `${width}px`, height: '26px'}"
              />
            </div>

            <ul class="skel-manage-list">
              <li v-for="(row, idx) in selfProfileManageSkeletonRows" :key="idx" class="skel-manage-row">
                <div class="skel-manage-thumb">
                  <span class="skel-fill ds-skel ds-skel-soft" />
                </div>
                <div class="skel-manage-body">
                  <div class="skel-manage-title-line">
                    <span class="ds-skel ds-skel-strong" :style="{width: row.titleWidth, height: '16px'}" />
                    <span v-if="row.hasStatus" class="ds-skel ds-skel-soft" style="width: 48px; height: 20px;" />
                  </div>
                  <div class="skel-manage-meta">
                    <span class="ds-skel ds-skel-soft" style="width: 52px; height: 12px;" />
                    <span class="meta-dot">·</span>
                    <span class="ds-skel ds-skel-soft" style="width: 96px; height: 12px;" />
                    <span class="meta-dot">·</span>
                    <span class="ds-skel ds-skel-soft" style="width: 56px; height: 12px;" />
                  </div>
                </div>
                <span class="ds-skel ds-skel-soft ds-skel-round" style="width: 30px; height: 30px;" />
              </li>
            </ul>
          </section>

          <section v-else class="author-card feed-card">
            <div class="feed-header">
              <div class="feed-title-group">
                <h2>发布的帖子</h2>
                <span class="ds-skel ds-skel-soft" style="width: 24px; height: 14px;" />
              </div>
              <div class="feed-controls">
                <span class="ds-skel ds-skel-soft ds-skel-round" style="width: 220px; height: 30px;" />
                <span class="ds-skel ds-skel-soft ds-skel-round" style="width: 108px; height: 30px;" />
              </div>
            </div>

            <ul class="feed-list">
              <li v-for="(row, idx) in guestFeedSkeletonRows" :key="idx" class="feed-item is-skeleton">
                <span class="skel-feed-title ds-skel ds-skel-strong" :style="{width: row.titleWidth}" />
                <div class="item-content" :class="{'has-cover': row.hasCover}">
                  <div v-if="row.hasCover" class="item-cover">
                    <span class="skel-fill ds-skel ds-skel-soft" />
                  </div>
                  <div class="skel-excerpt-lines">
                    <span
                      v-for="(lineWidth, lineIdx) in row.excerptWidths"
                      :key="lineIdx"
                      class="ds-skel ds-skel-soft"
                      :style="{width: lineWidth, height: '14px'}"
                    />
                  </div>
                </div>
                <div class="item-meta">
                  <span class="ds-skel ds-skel-soft" :style="{width: row.catWidth, height: '12px'}" />
                  <span class="meta-dot">·</span>
                  <span class="ds-skel ds-skel-soft" style="width: 64px; height: 12px;" />
                  <span class="meta-dot">·</span>
                  <span class="ds-skel ds-skel-soft" style="width: 58px; height: 12px;" />
                  <template v-if="row.hasResources">
                    <span class="meta-dot">·</span>
                    <span class="ds-skel ds-skel-soft" style="width: 68px; height: 12px;" />
                  </template>
                </div>
              </li>
            </ul>
          </section>

          <aside class="author-aside">
            <section class="author-card side-card">
              <h3 class="side-heading">创作成就</h3>
              <ul class="achievement-list">
                <li>
                  <FileText :size="15" class="ach-icon" />
                  <span class="ach-label">公开发布</span>
                  <span class="ds-skel ds-skel-strong" style="width: 38px; height: 15px;" />
                </li>
                <li>
                  <MessageSquare :size="15" class="ach-icon" />
                  <span class="ach-label">参与讨论</span>
                  <span class="ds-skel ds-skel-strong" style="width: 38px; height: 15px;" />
                </li>
                <li>
                  <Package :size="15" class="ach-icon" />
                  <span class="ach-label">分享资源</span>
                  <span class="ds-skel ds-skel-strong" style="width: 38px; height: 15px;" />
                </li>
              </ul>
            </section>

            <section v-if="isSelf" class="author-card side-card">
              <ForumStudioChart :overview="null" :local-drafts-count="0" :loading="true" />
            </section>
          </aside>
        </div>
      </template>

      <!-- 主内容 -->
      <template v-else-if="profile">
        <!-- ~ 顶部整宽作者名片卡 -->
        <!-- * 说明：有自定义封面时顶部横幅与底部头衔氛围层各自渲染；使用默认头衔封面时合并为整卡统一底图，避免上下重复渲染同一封面 -->
        <!-- * 交互：本人主页支持拖拽或点击右上角菜单上传/恢复封面，点击头像上传裁剪，双击昵称与联系方式行内编辑 -->
        <!-- * 依赖：resolvedCustomBannerUrl、resolvedTitleCoverUrl、isUnifiedTitleCover 与 hasBannerVisual -->
        <!-- * 边界：自定义封面加载失败时自动回退至头衔默认合并封面；头衔封面也不可用时回退无图渐进底色 -->
        <header
          class="author-card profile-card"
          :class="{'is-unified-cover': isUnifiedTitleCover, 'has-cocreator-accent': Boolean(displayedCoCreator)}"
          :style="coCreatorAccentStyle"
        >
          <span v-if="displayedCoCreator" class="profile-cocreator-accent-border" aria-hidden="true" />
          <!-- 默认头衔封面整卡底图：横跨顶部横幅与底部资料区作为同一画面渲染 -->
          <div v-if="isUnifiedTitleCover" class="profile-unified-cover">
            <img
              :key="resolvedTitleCoverUrl"
              class="profile-unified-cover-img"
              :src="resolvedTitleCoverUrl"
              :alt="`${profile.nickName || '戴森球玩家'}的主页封面`"
              draggable="false"
              @error="onAuthorCoverError"
            />
            <div class="profile-unified-cover-top-scrim" aria-hidden="true" />
          </div>

          <div
            class="profile-banner"
            :class="{
              'has-image': hasBannerVisual,
              'is-editable': isSelf,
              'is-drag-over': bannerDragOver,
            }"
            @dragover.prevent.stop="handleBannerDragOver"
            @dragleave="handleBannerDragLeave"
            @drop.prevent.stop="handleBannerDrop"
          >
            <img
              v-if="resolvedCustomBannerUrl"
              :key="resolvedCustomBannerUrl"
              class="profile-banner-img"
              :src="resolvedCustomBannerUrl"
              :alt="`${profile.nickName || '戴森球玩家'}的主页封面`"
              draggable="false"
              @error="onAuthorCoverError"
            />
            <div v-if="resolvedCustomBannerUrl" class="profile-banner-scrim" aria-hidden="true" />

            <div v-if="isSelf && bannerDragOver" class="profile-banner-drop-hint" aria-hidden="true">
              <span>松开以裁剪个人主页封面</span>
            </div>

            <div v-if="isSelf" class="profile-banner-tools">
              <n-dropdown
                trigger="click"
                placement="bottom-end"
                :options="bannerMenuOptions"
                :disabled="bannerUploading || bannerPicking"
                @select="handleBannerMenuSelect"
              >
                <button
                  type="button"
                  class="banner-menu-btn"
                  :class="{'over-image': hasBannerVisual}"
                  :disabled="bannerUploading"
                  :title="bannerUploading ? '正在保存封面…' : '封面操作'"
                  :aria-label="bannerUploading ? '正在保存封面' : '封面操作'"
                >
                  <Loader2 v-if="bannerUploading" :size="15" class="is-spin" aria-hidden="true" />
                  <MoreHorizontal v-else :size="16" aria-hidden="true" />
                </button>
              </n-dropdown>
            </div>
          </div>

          <!-- ~ 个人名片主体（头像上传、双击改名、右侧邮箱/手机与底部元信息） -->
          <!-- * 说明：本人主页在头像、昵称与右侧联系区直接集成账号资料修改；访客主页保持只读名片 -->
          <!-- * 交互：点击头像即时上传，双击昵称/邮箱/手机或点击编辑图标进入行内编辑，Enter 保存、Esc 取消 -->
          <!-- * 依赖：accountUser、accountAvatarUploading、uploadAccountAvatar 与 updateSelfInfo -->
          <!-- * 边界：非本人视角隐藏邮箱、手机与全部编辑控件；上传/保存中锁定重复提交 -->
          <div
            class="profile-body"
            :class="{
              'has-title-backdrop': Boolean(resolvedTitleCoverUrl) && !isUnifiedTitleCover,
              'has-unified-cover': isUnifiedTitleCover,
            }"
          >
            <!-- 默认封面合并过渡层：承接整卡底图并在资料区柔和收敛，保证文字高对比且无中缝断层 -->
            <div v-if="isUnifiedTitleCover" class="profile-unified-veil" aria-hidden="true" />

            <!-- 自定义封面模式下的头衔专属封面氛围背景层：与顶部自定义封面区分呈现，不裁剪上方悬垂头像 -->
            <div v-else-if="resolvedTitleCoverUrl" class="profile-title-backdrop" aria-hidden="true">
              <img
                :key="resolvedTitleCoverUrl"
                :src="resolvedTitleCoverUrl"
                alt=""
                loading="lazy"
                @error="onAuthorCoverError"
              />
            </div>

            <div
              class="profile-avatar-box"
              :class="{'is-editable': isSelf, 'is-uploading': isSelf && accountAvatarUploading}"
            >
              <button
                v-if="isSelf"
                type="button"
                class="profile-avatar-trigger"
                :disabled="accountAvatarUploading || avatarPicking"
                :aria-busy="accountAvatarUploading || avatarPicking"
                aria-label="点击更换头像"
                title="点击选择并裁剪头像（支持常见图片格式）"
                @click="openAvatarPicker"
              >
                <img
                  :src="resolvedAvatar"
                  :alt="displayedNickName"
                  @error="avatarFailed = true"
                />
                <span class="avatar-edit-overlay" aria-hidden="true">
                  <Loader2 v-if="accountAvatarUploading" :size="18" class="is-spin" />
                  <Camera v-else :size="18" />
                  <span>{{ accountAvatarUploading ? '上传中…' : '更换头像' }}</span>
                </span>
              </button>
              <img
                v-else
                :src="resolvedAvatar"
                :alt="displayedNickName"
                @error="avatarFailed = true"
              />
            </div>

            <div class="profile-main">
              <div class="profile-name-row">
                <div class="profile-identity">
                  <div v-if="isSelf && editingField === 'nickName'" class="inline-edit-box is-name">
                    <input
                      ref="inlineInputRef"
                      v-model="inlineDraft"
                      type="text"
                      maxlength="32"
                      class="inline-edit-input is-name"
                      placeholder="输入昵称（1-32 字）"
                      aria-label="修改昵称"
                      :disabled="profileSaving"
                      @keydown.enter.prevent="commitInlineEdit"
                      @keydown.esc.prevent="cancelInlineEdit"
                      @blur="handleInlineBlur('nickName')"
                    />
                    <button
                      type="button"
                      class="inline-edit-btn is-confirm"
                      title="保存 (Enter)"
                      aria-label="保存昵称"
                      :disabled="profileSaving"
                      @mousedown.prevent
                      @click="commitInlineEdit"
                    >
                      <Loader2 v-if="profileSaving" :size="13" class="is-spin" />
                      <Check v-else :size="14" />
                    </button>
                    <button
                      type="button"
                      class="inline-edit-btn"
                      title="取消 (Esc)"
                      aria-label="取消修改昵称"
                      :disabled="profileSaving"
                      @mousedown.prevent
                      @click="cancelInlineEdit"
                    >
                      <X :size="14" />
                    </button>
                  </div>

                  <div v-else class="profile-name-wrap" :class="{'is-editable': isSelf}">
                    <h1
                      class="profile-name"
                      :title="isSelf ? '双击修改昵称' : undefined"
                      @dblclick="isSelf && startInlineEdit('nickName')"
                    >
                      {{ displayedNickName }}
                    </h1>
                    <button
                      v-if="isSelf"
                      type="button"
                      class="inline-trigger-btn"
                      title="修改昵称（也可双击名称）"
                      aria-label="修改昵称"
                      :disabled="profileSaving"
                      @click="startInlineEdit('nickName')"
                    >
                      <Pencil :size="13" />
                    </button>
                  </div>

                  <UserTitleBadge
                    v-if="profile.equippedTitle"
                    :title="profile.equippedTitle"
                    size="md"
                    :clickable="isSelf"
                    :tooltip="isSelf ? `${profile.equippedTitle.name}（点击管理与切换头衔）` : profile.equippedTitle.name"
                    @click="isSelf && emit('open-titles')"
                  />
                  <span v-if="isSelf" class="self-badge">我的主页</span>
                  <span v-else-if="isTargetBanned && hasGovernanceControls" class="banned-status-badge">已封禁</span>
                </div>

                <!-- 本人主页最右侧账号联系信息（已验证邮箱只读或跳转首次绑定 / 手机支持行内修改） -->
                <div v-if="isSelf && accountUser" class="profile-contact-strip" aria-label="账号联系信息">
                  <div
                    v-if="selfVerifiedEmail"
                    class="contact-chip is-readonly"
                    :title="`${selfVerifiedEmail}（已验证邮箱，不可修改）`"
                  >
                    <ShieldCheck :size="13" class="contact-icon is-verified" aria-hidden="true" />
                    <span class="contact-value">{{ selfVerifiedEmail }}</span>
                  </div>
                  <button
                    v-else
                    type="button"
                    class="contact-chip is-empty is-bind-trigger"
                    :title="selfLegacyEmail ? `历史资料邮箱 ${selfLegacyEmail} 尚未验证，点击完成首次绑定` : '点击完成首次邮箱验证绑定'"
                    @click="openEmailBinding"
                  >
                    <Mail :size="13" class="contact-icon" aria-hidden="true" />
                    <span class="contact-value">{{ selfLegacyEmail ? '验证并绑定邮箱' : '绑定邮箱' }}</span>
                  </button>

                  <div v-if="editingField === 'phone'" class="inline-edit-box is-contact">
                    <Phone :size="13" class="inline-field-icon" aria-hidden="true" />
                    <input
                      ref="inlineInputRef"
                      v-model="inlineDraft"
                      type="tel"
                      maxlength="32"
                      class="inline-edit-input is-contact"
                      placeholder="输入手机号，留空可清除"
                      aria-label="修改手机号"
                      :disabled="profileSaving"
                      @keydown.enter.prevent="commitInlineEdit"
                      @keydown.esc.prevent="cancelInlineEdit"
                      @blur="handleInlineBlur('phone')"
                    />
                    <button
                      type="button"
                      class="inline-edit-btn is-confirm"
                      title="保存 (Enter)"
                      aria-label="保存手机号"
                      :disabled="profileSaving"
                      @mousedown.prevent
                      @click="commitInlineEdit"
                    >
                      <Loader2 v-if="profileSaving" :size="12" class="is-spin" />
                      <Check v-else :size="13" />
                    </button>
                    <button
                      type="button"
                      class="inline-edit-btn"
                      title="取消 (Esc)"
                      aria-label="取消修改手机号"
                      :disabled="profileSaving"
                      @mousedown.prevent
                      @click="cancelInlineEdit"
                    >
                      <X :size="13" />
                    </button>
                  </div>
                  <div
                    v-else
                    class="contact-chip"
                    :class="{'is-empty': !accountUser.phone}"
                    :title="accountUser.phone ? `${accountUser.phone}（双击修改手机号）` : '点击设置手机号'"
                    @dblclick="startInlineEdit('phone')"
                    @click="!accountUser.phone && startInlineEdit('phone')"
                  >
                    <Phone :size="13" class="contact-icon" aria-hidden="true" />
                    <span class="contact-value is-tabular">{{ accountUser.phone || '设置手机' }}</span>
                    <button
                      type="button"
                      class="contact-edit-btn"
                      :title="accountUser.phone ? '修改手机号' : '设置手机号'"
                      :aria-label="accountUser.phone ? '修改手机号' : '设置手机号'"
                      :disabled="profileSaving"
                      @click.stop="startInlineEdit('phone')"
                    >
                      <Pencil :size="11" />
                    </button>
                  </div>
                </div>
              </div>

              <!-- ~ 活跃共创者定制名片区（标语、方向、擅长标签与视频社交矩阵） -->
              <!-- * 说明：仅当 profile.coCreator.active 为真且填写了对应字段时呈现，绝不影响普通用户主页布局 -->
              <!-- * 交互：点击视频/社交图标先做 HTTPS 校验后调用 BrowserOpenURL 打开 -->
              <div v-if="hasCoCreatorProfileStrip && displayedCoCreator" class="cocreator-profile-strip">
                <p v-if="coCreatorProfile?.tagline" class="cocreator-tagline">
                  {{ coCreatorProfile.tagline }}
                </p>

                <div
                  v-if="displayedCoCreator.directions.length > 0 || (coCreatorProfile?.specialtyTags.length ?? 0) > 0"
                  class="cocreator-tags-row"
                >
                  <span
                    v-for="dir in displayedCoCreator.directions"
                    :key="`dir-${dir}`"
                    class="cocreator-dir-chip"
                  >
                    {{ getDirectionLabel(dir) }}
                  </span>
                  <span
                    v-for="tag in coCreatorProfile?.specialtyTags ?? []"
                    :key="`tag-${tag}`"
                    class="cocreator-skill-chip"
                  >
                    # {{ tag }}
                  </span>
                </div>

                <div v-if="coCreatorSocialLinks.length > 0" class="cocreator-social-row" aria-label="视频与社交账号链接">
                  <n-tooltip v-for="(link, idx) in coCreatorSocialLinks" :key="`${link.url}-${idx}`" placement="top">
                    <template #trigger>
                      <button
                        type="button"
                        class="cocreator-social-btn"
                        :aria-label="`${getSocialPlatformLabel(link.platform)}：${link.label}`"
                        @click="handleOpenSocialLink(link.url)"
                      >
                        <CoCreatorSocialIcon :platform="link.platform" :size="13.5" />
                        <span>{{ link.label }}</span>
                      </button>
                    </template>
                    {{ getSocialPlatformLabel(link.platform) }} · {{ extractCoCreatorUrlHost(link.url) || link.label }}
                  </n-tooltip>
                </div>
              </div>

              <div class="profile-bottom-row">
                <div class="profile-meta">
                  <span v-if="isSelf && accountUser?.userName" class="meta-item" title="登录用户名">
                    <UserRound :size="13" aria-hidden="true" />
                    <span>@{{ accountUser.userName }}</span>
                  </span>
                  <span v-if="formatJoinDate(profile.joinedAt)" class="meta-item">
                    <Calendar :size="13" aria-hidden="true" />
                    <span>{{ formatJoinDate(profile.joinedAt) }}</span>
                  </span>
                  <span class="meta-item">
                    <span>共发布 {{ profile.stats.postCount }} 篇帖子</span>
                  </span>
                </div>

                <div v-if="isSelf" class="profile-actions">
                  <n-button
                    v-if="canCustomizeProfile"
                    secondary
                    class="profile-title-action-btn"
                    :class="{'is-customizing': isCustomizingProfile}"
                    @click="toggleProfileCustomizer"
                  >
                    <template #icon>
                      <ArrowLeft v-if="isCustomizingProfile" :size="15" />
                      <SlidersHorizontal v-else :size="15" />
                    </template>
                    {{ isCustomizingProfile ? '返回主页' : '定制主页' }}
                  </n-button>
                  <n-button secondary class="profile-title-action-btn" @click="emit('open-titles')">
                    <template #icon><Award :size="15" /></template>
                    切换头衔
                  </n-button>
                  <n-button type="primary" @click="emit('open-compose')">
                    <template #icon><PenSquare :size="15" /></template>
                    发布帖子
                  </n-button>
                </div>

                <!-- ~ 客户端原生权限驱动的作者主页治理按钮 -->
                <!-- * 边界：仅当服务端返回 governanceTarget 且 canMute / canBan 为真时渲染，无权限者完全不可见 -->
                <div v-else-if="hasGovernanceControls && governanceTarget" class="profile-actions is-governance">
                  <n-button
                    v-if="governanceTarget.canMute"
                    size="small"
                    secondary
                    :type="governanceTarget.muted ? 'primary' : 'warning'"
                    @click="openGovernanceAction(governanceTarget.muted ? 'unmute' : 'mute')"
                  >
                    <template #icon><MessageSquareOff :size="14" /></template>
                    {{ governanceTarget.muted ? '解除禁言' : '禁言' }}
                  </n-button>
                  <n-button
                    v-if="governanceTarget.canBan"
                    size="small"
                    secondary
                    :type="isTargetBanned ? 'primary' : 'error'"
                    @click="openGovernanceAction(isTargetBanned ? 'unban' : 'ban')"
                  >
                    <template #icon><Ban :size="14" /></template>
                    {{ isTargetBanned ? '解除封禁' : '封禁账号' }}
                  </n-button>
                </div>
              </div>
            </div>
          </div>
        </header>

        <!-- ~ 本人/目标用户禁言状态提示条与共创开发者简介/精选项目陈列区 -->
        <!-- * 说明：有禁言态时清晰提示时效、原因与操作人；活跃共创者展示简介与 GitHub Pinned Projects 精选项目 -->
        <!-- * 边界：普通用户或未填写简介与项目时自动折叠不留白 -->
        <ForumMuteBanner
          v-if="isSelf && selfMuteStatus?.muted"
          variant="self"
          :mute="selfMuteStatus"
        />
        <ForumMuteBanner
          v-else-if="governanceTarget?.muted"
          variant="target"
          :target="governanceTarget"
        />
        <CoCreatorProfileShowcase
          v-if="displayedCoCreator"
          :co-creator="displayedCoCreator"
        />

        <!-- ~ 常规 7:3 双栏内容区（定制模式下仅左栏原位切入定制面板，右栏保留既有信息） -->
        <div class="author-columns">
          <!-- 左栏：本人主页进入定制模式时原位切入定制面板；否则承接帖子管理与草稿箱；访客视角展示该作者公开帖子流 -->
          <CoCreatorProfileInlineStudio
            v-if="isSelf && isCustomizingProfile"
            class="author-card feed-card"
            :editor="profileEditor"
            :current-pinned-posts="coCreatorPinnedPosts"
            @saved="handleProfileCustomizerSaved"
            @request-exit="requestExitProfileCustomizer"
          />

          <ForumSelfStudioFeed
            v-else-if="isSelf"
            class="author-card feed-card"
            :section="mySection"
            :status="myStatus"
            :search="mySearch"
            :posts="myPosts"
            :posts-total="myPostsTotal"
            :posts-page="myPostsPage"
            :posts-page-size="myPostsPageSize"
            :posts-loading="myPostsLoading"
            :animate-posts="animateMyPosts"
            :posts-error="myPostsError"
            :overview="overview"
            :deleting-post-id="deletingPostId"
            :local-drafts="localDrafts"
            :local-drafts-loading="localDraftsLoading"
            @update:section="emit('update:my-section', $event)"
            @update:status="emit('update:my-status', $event)"
            @update:search="emit('update:my-search', $event)"
            @change-page="emit('change-my-page', $event)"
            @refresh="emit('refresh-self')"
            @open-compose="emit('open-compose')"
            @open-post="emit('open-my-post', $event)"
            @edit-post="emit('edit-post', $event)"
            @delete-post="emit('delete-post', $event)"
            @open-draft="emit('open-draft', $event)"
            @delete-draft="emit('delete-draft', $event)"
          />

          <section v-else class="author-card feed-card" aria-label="作者帖子列表">
            <div class="feed-header">
              <div class="feed-title-group">
                <h2>发布的帖子</h2>
                <span class="feed-count">{{ postsTotal }}</span>
              </div>

              <div class="feed-controls">
                <div class="search-pill">
                  <Search :size="14" class="search-icon" aria-hidden="true" />
                  <input
                    :value="search"
                    type="text"
                    maxlength="120"
                    placeholder="搜索帖子标题或正文…"
                    aria-label="搜索作者帖子"
                    @input="onSearchInput"
                  />
                  <button
                    v-if="search"
                    type="button"
                    class="search-clear"
                    aria-label="清空搜索"
                    @click="emit('update:search', '')"
                  >
                    <X :size="13" />
                  </button>
                </div>

                <div class="sort-switch" role="group" aria-label="排序方式">
                  <button
                    type="button"
                    class="sort-btn"
                    :class="{'is-active': sort === 'latest'}"
                    @click="emit('update:sort', 'latest')"
                  >
                    最新
                  </button>
                  <button
                    type="button"
                    class="sort-btn"
                    :class="{'is-active': sort === 'replies'}"
                    @click="emit('update:sort', 'replies')"
                  >
                    最多回复
                  </button>
                </div>
              </div>
            </div>

            <!-- ~ 共创作者置顶代表帖（访客视角帖子流顶部，最多 2 篇） -->
            <!-- * 说明：当活跃共创者设置了个人置顶帖时展示于公开帖子流最上方 -->
            <!-- * 交互：点击直接触发 open-post 打开帖子详情 -->
            <div v-if="coCreatorPinnedPosts.length > 0" class="pinned-posts-band" :style="coCreatorAccentStyle">
              <div class="pinned-band-head">
                <Pin :size="13" class="pinned-band-icon" aria-hidden="true" />
                <span>作者置顶</span>
              </div>
              <div class="pinned-posts-grid" :class="{'is-single': coCreatorPinnedPosts.length === 1}">
                <button
                  v-for="pinned in coCreatorPinnedPosts"
                  :key="`pinned-${pinned.id}`"
                  type="button"
                  class="pinned-post-card ds-bracket-hover"
                  @click="emit('open-post', pinned.id)"
                >
                  <div class="pinned-post-title-row">
                    <ForumFeaturedBadge
                      v-if="pinned.isFeatured"
                      size="xs"
                      :featured-at="pinned.featuredAt"
                    />
                    <span class="pinned-post-title">{{ pinned.title }}</span>
                  </div>
                  <p v-if="pinned.excerpt" class="pinned-post-excerpt">{{ pinned.excerpt }}</p>
                  <div class="pinned-post-meta">
                    <span>{{ pinned.category?.name || '未分类' }}</span>
                    <span class="meta-dot" aria-hidden="true">·</span>
                    <time>{{ formatPostDate(pinned.createdAt) }}</time>
                    <span class="meta-dot" aria-hidden="true">·</span>
                    <span class="meta-replies">
                      <MessageSquare :size="12" aria-hidden="true" />
                      <span>{{ pinned.replyCount }}</span>
                    </span>
                  </div>
                </button>
              </div>
            </div>

            <!-- 列表状态 -->
            <div v-if="postsError" class="feed-state">
              <p class="state-desc">{{ postsError }}</p>
              <n-button size="small" secondary @click="emit('retry-posts')">重新加载</n-button>
            </div>

            <ul v-else-if="postsLoading && posts.length === 0" class="feed-list" role="status" aria-label="正在加载帖子列表">
              <li v-for="(row, idx) in guestFeedSkeletonRows" :key="idx" class="feed-item is-skeleton" aria-hidden="true">
                <span class="skel-feed-title ds-skel ds-skel-strong" :style="{width: row.titleWidth}" />
                <div class="item-content" :class="{'has-cover': row.hasCover}">
                  <div v-if="row.hasCover" class="item-cover">
                    <span class="skel-fill ds-skel ds-skel-soft" />
                  </div>
                  <div class="skel-excerpt-lines">
                    <span
                      v-for="(lineWidth, lineIdx) in row.excerptWidths"
                      :key="lineIdx"
                      class="ds-skel ds-skel-soft"
                      :style="{width: lineWidth, height: '14px'}"
                    />
                  </div>
                </div>
                <div class="item-meta">
                  <span class="ds-skel ds-skel-soft" :style="{width: row.catWidth, height: '12px'}" />
                  <span class="meta-dot">·</span>
                  <span class="ds-skel ds-skel-soft" style="width: 64px; height: 12px;" />
                  <span class="meta-dot">·</span>
                  <span class="ds-skel ds-skel-soft" style="width: 58px; height: 12px;" />
                  <template v-if="row.hasResources">
                    <span class="meta-dot">·</span>
                    <span class="ds-skel ds-skel-soft" style="width: 68px; height: 12px;" />
                  </template>
                </div>
              </li>
            </ul>

            <ForumQuietPostList v-else class="feed-list" :animate="animatePosts">
              <li v-if="posts.length === 0" key="empty" class="feed-state">
                <template v-if="search.trim()">
                  <p class="state-title">没有找到与「{{ search.trim() }}」相关的帖子</p>
                  <p class="state-desc">换个关键词试试，或查看该作者的全部公开内容。</p>
                  <n-button size="small" secondary @click="emit('update:search', '')">清空搜索</n-button>
                </template>
                <template v-else>
                  <p class="state-title">该作者还没有发布公开帖子</p>
                </template>
              </li>
              <li
                v-for="item in posts"
                :key="item.id"
                class="feed-item"
                :class="{'is-featured': Boolean(item.isFeatured), 'ds-bracket-hover': Boolean(item.isFeatured)}"
                tabindex="0"
                @click="emit('open-post', item.id)"
                @keydown.enter.prevent="emit('open-post', item.id)"
              >
                <div class="item-title-line">
                  <ForumFeaturedBadge
                    v-if="item.isFeatured"
                    class="item-featured-badge"
                    size="xs"
                    :featured-at="item.featuredAt"
                  />
                  <h3 class="item-title">{{ item.title }}</h3>
                </div>

                <div class="item-content" :class="{'has-cover': Boolean(item.coverResourceId && !isCoverFailed(item))}">
                  <div v-if="item.coverResourceId && !isCoverFailed(item)" class="item-cover">
                    <ForumMediaImage
                      :src="coverUrlOf(item)"
                      mode="cover"
                      @error="handleCoverError(item)"
                    />
                  </div>
                  <p v-if="item.excerpt" class="item-excerpt">{{ item.excerpt }}</p>
                </div>

                <div class="item-meta">
                  <span>{{ item.category?.name || '未分类' }}</span>
                  <span class="meta-dot" aria-hidden="true">·</span>
                  <time>{{ formatPostDate(item.createdAt) }}</time>
                  <span class="meta-dot" aria-hidden="true">·</span>
                  <span class="meta-replies">
                    <MessageSquare :size="13" aria-hidden="true" />
                    <span>{{ item.replyCount }} 条回复</span>
                  </span>
                  <template v-if="formatResourceSummary(item.resourceTypes)">
                    <span class="meta-dot" aria-hidden="true">·</span>
                    <span class="meta-resources">{{ formatResourceSummary(item.resourceTypes) }}</span>
                  </template>
                </div>
              </li>
            </ForumQuietPostList>

            <footer v-if="postsTotal > postsPageSize" class="feed-pager">
              <n-pagination
                :page="postsPage"
                :page-size="postsPageSize"
                :item-count="postsTotal"
                @update:page="emit('change-page', $event)"
              />
            </footer>
          </section>

          <!-- 右栏：成长与头衔 + 创作成就 + 本人创作管理卡 -->
          <aside class="author-aside">
            <section v-if="hasTitleAsideCard" class="author-card side-card title-side-card" aria-label="成长与头衔">
              <div class="side-head-row">
                <h3 class="side-heading is-flush">成长与头衔</h3>
                <button
                  v-if="isSelf"
                  type="button"
                  class="side-action-link"
                  @click="emit('open-titles')"
                >
                  <span>管理头衔</span>
                  <ChevronRight :size="13" aria-hidden="true" />
                </button>
              </div>

              <div v-if="profile.level" class="aside-level-block">
                <div class="aside-level-top">
                  <div class="aside-level-name-group">
                    <span class="aside-level-rank type-display">Lv.{{ profile.level.level }}</span>
                    <span class="aside-level-title">{{ profile.level.titleName }}</span>
                  </div>
                  <span class="aside-level-exp type-display">
                    <template v-if="profile.level.isMax">{{ profile.level.exp }} EXP · 满级</template>
                    <template v-else>{{ profile.level.exp }} / {{ profile.level.nextLevelExp }}</template>
                  </span>
                </div>
                <div class="aside-level-bar" role="progressbar" :aria-valuenow="authorLevelPercent" aria-valuemin="0" aria-valuemax="100">
                  <span class="aside-level-fill" :style="{width: `${authorLevelPercent}%`}" />
                </div>
              </div>

              <div v-if="authorUnlockedTitles.length > 0" class="aside-titles-block">
                <div class="aside-titles-label">
                  <span>已获永久头衔</span>
                  <span class="aside-titles-count type-display">{{ authorUnlockedTitles.length }}</span>
                </div>
                <div class="aside-titles-wall">
                  <UserTitleBadge
                    v-for="item in visibleAuthorTitles"
                    :key="item.code"
                    :title="{
                      code: item.code,
                      name: item.name,
                      category: item.category,
                      style: item.style,
                      icon: item.icon,
                      description: item.description,
                      grantedAt: item.grantedAt,
                      coverImage: item.coverImage,
                      ornamentImage: item.ornamentImage,
                      ornamentPosition: item.ornamentPosition,
                    }"
                    size="sm"
                    :tooltip="item.description || item.name"
                  />
                </div>
                <button
                  v-if="authorUnlockedTitles.length > 8"
                  type="button"
                  class="aside-titles-more"
                  @click="showAllAuthorTitles = !showAllAuthorTitles"
                >
                  {{ showAllAuthorTitles ? '收起部分头衔' : `展开全部 ${authorUnlockedTitles.length} 个头衔` }}
                </button>
              </div>

              <p v-else-if="isSelf" class="aside-titles-empty">
                在社区发帖、回复或分享资源即可累积经验并解锁永久头衔。
              </p>
            </section>

            <section class="author-card side-card" aria-label="创作成就">
              <h3 class="side-heading">创作成就</h3>
              <ul class="achievement-list">
                <li>
                  <FileText :size="15" class="ach-icon" aria-hidden="true" />
                  <span class="ach-label">公开发布</span>
                  <strong class="ach-val type-display">{{ profile.stats.postCount }} 篇</strong>
                </li>
                <li>
                  <MessageSquare :size="15" class="ach-icon" aria-hidden="true" />
                  <span class="ach-label">参与讨论</span>
                  <strong class="ach-val type-display">{{ profile.stats.replyCount }} 条</strong>
                </li>
                <li>
                  <Package :size="15" class="ach-icon" aria-hidden="true" />
                  <span class="ach-label">分享资源</span>
                  <strong class="ach-val type-display">{{ profile.stats.resourceCount }} 份</strong>
                </li>
              </ul>
            </section>

            <section v-if="isSelf" class="author-card side-card" aria-label="创作管理">
              <ForumStudioChart
                :overview="overview"
                :local-drafts-count="localDrafts.length"
                :loading="overviewLoading"
                :active-section="mySection"
                :active-status="myStatus"
                @select-filter="handleStudioChartFilter"
              />
            </section>
          </aside>
        </div>
      </template>
    </div>

    <AvatarCropperModal
      v-if="isSelf"
      v-model:show="avatarCropperOpen"
      :file="pendingAvatarFile"
      :picking="avatarPicking"
      :uploading="accountAvatarUploading"
      @reselect="openAvatarPicker"
      @confirm="handleAvatarCropConfirm"
    />

    <ForumBannerCropperModal
      v-if="isSelf"
      v-model:show="bannerCropperOpen"
      :file="pendingBannerFile"
      :picking="bannerPicking"
      :uploading="Boolean(bannerUploading)"
      @reselect="openBannerPicker"
      @confirm="handleBannerCropConfirm"
    />

    <!-- 恢复默认封面确认弹窗 -->
    <n-modal
      v-if="isSelf"
      v-model:show="bannerResetConfirmOpen"
      preset="card"
      title="恢复默认封面"
      style="width: min(92vw, 400px);"
    >
      <p class="confirm-text">确定移除当前自定义封面并恢复默认背景吗？</p>
      <template #footer>
        <div class="confirm-footer">
          <n-button secondary @click="bannerResetConfirmOpen = false">取消</n-button>
          <n-button type="error" :loading="Boolean(bannerUploading)" @click="confirmDeleteBanner">恢复默认</n-button>
        </div>
      </template>
    </n-modal>

    <!-- 未保存变更退出定制确认弹窗 -->
    <n-modal
      v-if="canCustomizeProfile"
      v-model:show="customizerExitConfirmOpen"
      preset="card"
      title="放弃未保存的定制变更"
      style="width: min(92vw, 400px);"
    >
      <p class="confirm-text">当前定制主页仍有未保存的修改，确认放弃更改并退出定制模式吗？</p>
      <template #footer>
        <div class="confirm-footer">
          <n-button secondary @click="customizerExitConfirmOpen = false">继续编辑</n-button>
          <n-button type="error" @click="discardAndExitCustomizer">放弃更改</n-button>
        </div>
      </template>
    </n-modal>

    <!-- 作者主页账号治理弹窗（禁言/解禁/封禁/解封） -->
    <ForumGovernanceModal
      v-model:show="governanceModalOpen"
      :intent="governanceIntent"
      @done="emit('retry-profile')"
    />
  </div>
</template>

<style scoped lang="scss">
.author-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 6px 0 36px;
  scrollbar-width: none;
  -ms-overflow-style: none;

  &::-webkit-scrollbar {
    display: none;
  }
}

.author-shell {
  container-type: inline-size;
  container-name: author-shell;
  width: 100%;
  max-width: 1020px;
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.author-crumb {
  display: flex;
  align-items: center;
}

.crumb-back {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 8px 4px 4px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 13px;
  cursor: pointer;
  transition: background-color 140ms ease, color 140ms ease;

  &:hover {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }
}

.author-card {
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel-elevated);
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.04);
}

.author-state-card {
  padding: 42px 24px;
  text-align: center;
}

// =============== 顶部知乎风格个人资料卡 ===============
.profile-card {
  position: relative;
  isolation: isolate;
  overflow: hidden;

  &.is-unified-cover .profile-banner {
    background: transparent;
    border-bottom-color: transparent;
  }
}

.profile-unified-cover {
  position: absolute;
  inset: 0;
  z-index: 0;
  overflow: hidden;
  pointer-events: none;
}

.profile-unified-cover-img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  object-position: center 60%;
  display: block;
}

.profile-unified-cover-top-scrim {
  position: absolute;
  inset: 0 0 auto 0;
  height: 76px;
  background: linear-gradient(to bottom, rgba(8, 12, 20, 0.24) 0%, transparent 100%);
  pointer-events: none;
}

.profile-banner {
  position: relative;
  height: 184px;
  overflow: hidden;
  background:
    radial-gradient(ellipse 75% 110% at 82% 20%, var(--ds-active-bg), transparent 72%),
    linear-gradient(125deg, var(--ds-bg-panel) 0%, var(--ds-hover-bg) 52%, var(--ds-active-bg) 100%);
  border-bottom: 1px solid var(--ds-border-subtle);

  &.is-drag-over::after {
    content: '';
    position: absolute;
    inset: 6px;
    z-index: 4;
    border: 1.5px dashed var(--ds-brand);
    border-radius: 4px;
    pointer-events: none;
  }
}

.profile-banner-img {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
  object-position: center;
  display: block;
}

.profile-banner-scrim {
  position: absolute;
  inset: 0;
  z-index: 1;
  background:
    linear-gradient(to bottom, rgba(8, 12, 20, 0.24) 0%, transparent 38%),
    linear-gradient(to top, rgba(8, 12, 20, 0.3) 0%, transparent 46%);
  pointer-events: none;
}

.profile-banner-drop-hint {
  position: absolute;
  inset: 0;
  z-index: 4;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--ds-overlay-bg);
  pointer-events: none;

  span {
    padding: 6px 14px;
    border-radius: 4px;
    border: 1px solid var(--ds-brand);
    background: var(--ds-bg-panel-elevated);
    color: var(--ds-text-primary);
    font-size: 13px;
    font-weight: 600;
  }
}

.profile-banner-tools {
  position: absolute;
  top: 12px;
  right: 14px;
  z-index: 2;
  display: inline-flex;
  align-items: center;
}

.banner-menu-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  padding: 0;
  border: 1px solid var(--ds-border-default);
  border-radius: 4px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-secondary);
  cursor: pointer;
  transition: background-color 140ms ease, border-color 140ms ease, color 140ms ease;

  &:hover:enabled {
    border-color: var(--ds-border-strong);
    background: var(--ds-bg-panel);
    color: var(--ds-text-primary);
  }

  &.over-image {
    border-color: rgba(255, 255, 255, 0.24);
    background: rgba(12, 16, 24, 0.58);
    color: #f8fafc;
    backdrop-filter: blur(8px);

    &:hover:enabled {
      border-color: rgba(255, 255, 255, 0.44);
      background: rgba(12, 16, 24, 0.8);
      color: #ffffff;
    }
  }

  &:disabled {
    opacity: 0.65;
    cursor: default;
  }
}

.profile-body {
  position: relative;
  display: flex;
  align-items: flex-start;
  gap: 20px;
  padding: 0 24px 20px;
}

.profile-unified-veil {
  --unified-veil-rise: 44px;
  --unified-veil-left: 96%;
  --unified-veil-mid: 93%;
  --unified-veil-right-mid: 80%;
  --unified-veil-right: 66%;
  position: absolute;
  top: calc(-1 * var(--unified-veil-rise));
  right: 0;
  bottom: 0;
  left: 0;
  z-index: 1;
  pointer-events: none;
  background: linear-gradient(
    90deg,
    color-mix(in srgb, var(--ds-bg-panel-elevated) var(--unified-veil-left), transparent) 0%,
    color-mix(in srgb, var(--ds-bg-panel-elevated) var(--unified-veil-mid), transparent) 38%,
    color-mix(in srgb, var(--ds-bg-panel-elevated) var(--unified-veil-right-mid), transparent) 64%,
    color-mix(in srgb, var(--ds-bg-panel-elevated) var(--unified-veil-right), transparent) 100%
  );
  -webkit-mask-image: linear-gradient(
    to bottom,
    transparent 0px,
    rgb(0 0 0 / 0.08) calc(var(--unified-veil-rise) * 0.28),
    rgb(0 0 0 / 0.34) calc(var(--unified-veil-rise) * 0.6),
    rgb(0 0 0 / 0.74) calc(var(--unified-veil-rise) * 0.92),
    rgb(0 0 0 / 0.95) calc(var(--unified-veil-rise) + 6px),
    #000 calc(var(--unified-veil-rise) + 12px),
    #000 100%
  );
  mask-image: linear-gradient(
    to bottom,
    transparent 0px,
    rgb(0 0 0 / 0.08) calc(var(--unified-veil-rise) * 0.28),
    rgb(0 0 0 / 0.34) calc(var(--unified-veil-rise) * 0.6),
    rgb(0 0 0 / 0.74) calc(var(--unified-veil-rise) * 0.92),
    rgb(0 0 0 / 0.95) calc(var(--unified-veil-rise) + 6px),
    #000 calc(var(--unified-veil-rise) + 12px),
    #000 100%
  );
}

:root[data-theme='dark'] .profile-unified-veil {
  --unified-veil-left: 94%;
  --unified-veil-mid: 89%;
  --unified-veil-right-mid: 72%;
  --unified-veil-right: 54%;
}

.profile-title-backdrop {
  position: absolute;
  inset: 0;
  z-index: 0;
  overflow: hidden;
  pointer-events: none;

  img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    object-position: center 45%;
    display: block;
    opacity: 0.24;
    -webkit-mask-image: linear-gradient(
      90deg,
      transparent 10%,
      rgb(0 0 0 / 0.18) 34%,
      rgb(0 0 0 / 0.68) 72%,
      rgb(0 0 0 / 0.92) 100%
    );
    mask-image: linear-gradient(
      90deg,
      transparent 10%,
      rgb(0 0 0 / 0.18) 34%,
      rgb(0 0 0 / 0.68) 72%,
      rgb(0 0 0 / 0.92) 100%
    );
  }

  &::after {
    content: '';
    position: absolute;
    inset: 0;
    background: linear-gradient(90deg, var(--ds-bg-panel-elevated) 12%, transparent 56%);
  }
}

:root[data-theme='dark'] .profile-title-backdrop img {
  opacity: 0.4;
}

.profile-avatar-box {
  position: relative;
  z-index: 3;
  width: 118px;
  height: 118px;
  margin-top: -50px;
  border-radius: 8px;
  border: 4px solid var(--ds-bg-panel-elevated);
  background: var(--ds-bg-panel);
  overflow: hidden;
  flex-shrink: 0;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.08);

  img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }

  &.is-uploading .avatar-edit-overlay {
    opacity: 1;
  }
}

.profile-avatar-trigger {
  position: relative;
  display: block;
  width: 100%;
  height: 100%;
  padding: 0;
  border: none;
  background: transparent;
  cursor: pointer;

  &:hover .avatar-edit-overlay,
  &:focus-visible .avatar-edit-overlay {
    opacity: 1;
  }

  &:focus-visible {
    outline: 2px solid var(--ds-brand);
    outline-offset: -2px;
  }

  &:disabled {
    cursor: default;
  }
}

.avatar-edit-overlay {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 4px;
  background: rgba(8, 12, 20, 0.58);
  color: #f8fafc;
  font-size: 12px;
  font-weight: 500;
  opacity: 0;
  transition: opacity 150ms ease;
}

.profile-main {
  position: relative;
  z-index: 2;
  flex: 1;
  min-width: 0;
  padding-top: 12px;
}

.profile-name-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 16px;
  min-height: 32px;
}

.profile-identity {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  min-width: 0;
}

.profile-name-wrap {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;

  &.is-editable {
    .profile-name {
      cursor: text;
      border-radius: 4px;
      padding: 0 4px;
      margin: 0 -4px;
      transition: background-color 140ms ease;

      &:hover {
        background: var(--ds-hover-bg);
      }
    }

    &:hover .inline-trigger-btn,
    &:focus-within .inline-trigger-btn {
      opacity: 1;
    }
  }
}

.profile-name {
  margin: 0;
  font-size: 23px;
  font-weight: 700;
  line-height: 1.25;
  color: var(--ds-text-primary);
  word-break: break-word;
}

.inline-trigger-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  padding: 0;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-muted);
  opacity: 0;
  cursor: pointer;
  flex-shrink: 0;
  transition: opacity 140ms ease, background-color 140ms ease, color 140ms ease;

  &:hover:enabled {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }
}

.self-badge {
  display: inline-flex;
  align-items: center;
  height: 22px;
  padding: 0 8px;
  border-radius: 3px;
  background: var(--ds-active-bg);
  color: var(--ds-text-secondary);
  font-size: 12px;
  white-space: nowrap;
  flex-shrink: 0;
}

// =============== 右侧个人联系信息与行内编辑控件 ===============
.profile-contact-strip {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: 6px 8px;
  margin-left: auto;
  min-width: 0;
}

.contact-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 26px;
  max-width: 250px;
  padding: 0 6px 0 8px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 4px;
  background: var(--ds-bg-panel);
  color: var(--ds-text-secondary);
  font-size: 12.5px;
  transition: border-color 140ms ease, background-color 140ms ease, color 140ms ease;

  &:hover,
  &:focus-within {
    border-color: var(--ds-border-default);
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);

    .contact-edit-btn {
      opacity: 1;
    }
  }

  &.is-empty {
    border-style: dashed;
    background: transparent;
    color: var(--ds-text-muted);
    cursor: pointer;

    &:hover {
      border-color: var(--ds-border-default);
      color: var(--ds-text-secondary);
    }
  }

  &.is-readonly {
    padding-right: 8px;
    cursor: default;

    &:hover {
      border-color: var(--ds-border-subtle);
      background: var(--ds-bg-panel);
      color: var(--ds-text-secondary);
    }
  }

  &.is-bind-trigger {
    padding-right: 8px;
    font: inherit;
    font-size: 12.5px;
  }
}

.profile-card.is-unified-cover .contact-chip.is-empty {
  background: color-mix(in srgb, var(--ds-bg-panel-elevated) 68%, transparent);
  backdrop-filter: blur(4px);

  &:hover,
  &:focus-within {
    background: color-mix(in srgb, var(--ds-bg-panel-elevated) 86%, transparent);
  }
}

.contact-icon {
  color: var(--ds-text-muted);
  flex-shrink: 0;

  &.is-verified {
    color: var(--ds-success);
  }
}

.contact-value {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;

  &.is-tabular {
    font-variant-numeric: tabular-nums;
  }
}

.contact-edit-btn {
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
  opacity: 0.45;
  flex-shrink: 0;
  cursor: pointer;
  transition: opacity 140ms ease, background-color 140ms ease, color 140ms ease;

  &:hover:enabled {
    background: var(--ds-active-bg);
    color: var(--ds-text-primary);
  }
}

.inline-edit-box {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 0 4px 0 8px;
  border: 1px solid var(--ds-brand);
  border-radius: 4px;
  background: var(--ds-bg-panel);

  &.is-name {
    height: 32px;
  }

  &.is-contact {
    height: 28px;
  }
}

.inline-field-icon {
  color: var(--ds-text-muted);
  flex-shrink: 0;
}

.inline-edit-input {
  border: none;
  outline: none;
  background: transparent;
  color: var(--ds-text-primary);
  font: inherit;
  min-width: 0;

  &::placeholder {
    color: var(--ds-text-muted);
    font-weight: 400;
  }

  &.is-name {
    width: clamp(140px, 22ch, 240px);
    font-size: 18px;
    font-weight: 700;
  }

  &.is-contact {
    width: clamp(145px, 20ch, 210px);
    font-size: 12.5px;
  }
}

.inline-edit-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  padding: 0;
  border: none;
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
  flex-shrink: 0;
  transition: background-color 140ms ease, color 140ms ease;

  &:hover:enabled {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &.is-confirm {
    color: var(--ds-brand);

    &:hover:enabled {
      background: var(--ds-active-bg);
    }
  }

  &:disabled {
    opacity: 0.5;
    cursor: default;
  }
}

.profile-bottom-row {
  margin-top: 10px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px 16px;
}

.profile-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px 16px;
  font-size: 13px;
  color: var(--ds-text-muted);
}

.profile-card.is-unified-cover .profile-meta {
  color: var(--ds-text-secondary);
}

.meta-item {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.profile-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.profile-card.is-unified-cover .profile-title-action-btn {
  --n-color: color-mix(in srgb, var(--ds-bg-panel-elevated) 84%, transparent) !important;
  --n-color-hover: color-mix(in srgb, var(--ds-bg-panel-elevated) 95%, transparent) !important;
  --n-color-pressed: var(--ds-bg-panel) !important;
  --n-color-focus: color-mix(in srgb, var(--ds-bg-panel-elevated) 95%, transparent) !important;
  --n-border: 1px solid var(--ds-border-default) !important;
  --n-border-hover: 1px solid var(--ds-border-strong) !important;
  --n-border-pressed: 1px solid var(--ds-border-strong) !important;
  --n-border-focus: 1px solid var(--ds-border-strong) !important;
  backdrop-filter: blur(6px);
}

:root[data-theme='dark'] .profile-card.is-unified-cover .profile-title-action-btn {
  --n-color: color-mix(in srgb, var(--ds-bg-panel-elevated) 78%, rgb(255 255 255 / 0.14)) !important;
  --n-color-hover: color-mix(in srgb, var(--ds-bg-panel-elevated) 72%, rgb(255 255 255 / 0.22)) !important;
  --n-color-pressed: color-mix(in srgb, var(--ds-bg-panel-elevated) 84%, rgb(255 255 255 / 0.1)) !important;
  --n-color-focus: color-mix(in srgb, var(--ds-bg-panel-elevated) 72%, rgb(255 255 255 / 0.22)) !important;
}

.profile-title-action-btn.is-customizing,
.profile-card.is-unified-cover .profile-title-action-btn.is-customizing {
  --n-text-color: var(--ds-brand) !important;
  --n-text-color-hover: var(--ds-brand) !important;
  --n-text-color-pressed: var(--ds-brand) !important;
  --n-text-color-focus: var(--ds-brand) !important;
  --n-border: 1px solid color-mix(in srgb, var(--ds-brand) 58%, var(--ds-border-default)) !important;
  --n-border-hover: 1px solid var(--ds-brand) !important;
  --n-border-pressed: 1px solid var(--ds-brand) !important;
  --n-border-focus: 1px solid var(--ds-brand) !important;
}

.confirm-text {
  margin: 0;
  font-size: 13.5px;
  line-height: 1.65;
  color: var(--ds-text-primary);
}

.confirm-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.is-spin {
  animation: author-spin 0.9s linear infinite;
}

@keyframes author-spin {
  to {
    transform: rotate(360deg);
  }
}

// =============== 7:3 双栏结构 ===============
.author-columns {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 288px;
  align-items: start;
  gap: 12px;
}

.feed-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px;
  padding: 14px 22px;
  border-bottom: 1px solid var(--ds-border-subtle);
}

.feed-title-group {
  display: inline-flex;
  align-items: center;
  gap: 8px;

  h2 {
    margin: 0;
    font-size: 15.5px;
    font-weight: 700;
    color: var(--ds-text-primary);
  }
}

.feed-count {
  font-size: 13px;
  font-variant-numeric: tabular-nums;
  line-height: 1;
  color: var(--ds-text-muted);
}

.feed-controls {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
}

.search-pill {
  position: relative;
  display: inline-flex;
  align-items: center;
  width: 220px;
  height: 30px;
  padding: 0 8px 0 9px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: transparent;
  transition: border-color 140ms ease;

  &:focus-within {
    border-color: var(--ds-brand);
  }

  input {
    flex: 1;
    min-width: 0;
    border: none;
    outline: none;
    background: transparent;
    color: var(--ds-text-primary);
    font: inherit;
    font-size: 13px;
    padding: 0 6px;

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
  border: none;
  border-radius: 50%;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;

  &:hover {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }
}

.sort-switch {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 2px;
  border-radius: 4px;
  background: var(--ds-bg-panel);
}

.sort-btn {
  height: 26px;
  padding: 0 10px;
  border: none;
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-muted);
  font: inherit;
  font-size: 12.5px;
  cursor: pointer;
  transition: background-color 140ms ease, color 140ms ease;

  &:hover {
    color: var(--ds-text-primary);
  }

  &.is-active {
    background: var(--ds-bg-panel-elevated);
    color: var(--ds-text-primary);
    font-weight: 600;
    box-shadow: 0 1px 2px rgba(0, 0, 0, 0.05);
  }
}

// =============== 知乎式帖子列表行 ===============
.feed-list {
  list-style: none;
  margin: 0;
  padding: 0;
}

.feed-item {
  position: relative;
  padding: 18px 22px;
  border-bottom: 1px solid var(--ds-border-subtle);
  cursor: pointer;
  transition: background-color 140ms ease;

  &:last-child {
    border-bottom: none;
  }

  &:hover {
    background: var(--ds-hover-bg);

    .item-title {
      color: var(--ds-brand);
    }
  }

  // 精华帖行（方案 A · 星环铭牌）：克制星金底晕 + 复用全局圆角流光括角，摒弃左侧竖线。
  &.is-featured {
    --bracket-color: var(--ds-featured-accent);
    --bracket-size: 18px;
    background: var(--ds-featured-surface-bg);

    &::after {
      --bracket-len: 9px;
      z-index: 2;
    }

    &:hover,
    &:focus-visible {
      background: var(--ds-featured-surface-hover-bg);

      &::after {
        --bracket-len: var(--bracket-size);
      }
    }
  }

  &.is-skeleton {
    cursor: default;

    &:hover {
      background: transparent;
    }
  }
}

.skel-fill {
  width: 100%;
  height: 100%;
  border-radius: 0;
}

.skel-banner-menu {
  width: 32px;
  height: 32px;
  border: 1px solid var(--ds-border-subtle);
}

.skel-contact-chip {
  height: 26px;
  border: 1px solid var(--ds-border-subtle);
}

.skel-feed-title {
  height: 18px;
  margin-block: 3px;
}

.skel-excerpt-lines {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 9px;
  padding-top: 2px;
}

.skel-studio-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  min-height: 52px;
  padding: 0 20px;
  border-bottom: 1px solid var(--ds-border-subtle);
}

.skel-studio-tabs {
  display: inline-flex;
  align-items: stretch;
  gap: 4px;
}

.skel-studio-tab {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 52px;
  padding: 0 10px;

  &.is-active::after {
    content: '';
    position: absolute;
    left: 8px;
    right: 8px;
    bottom: -1px;
    height: 2px;
    background: var(--ds-border-strong);
    border-radius: 1px;
  }
}

.skel-studio-controls {
  display: flex;
  align-items: center;
  gap: 8px;
}

.skel-status-bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  padding: 10px 20px;
  border-bottom: 1px solid var(--ds-border-subtle);
}

.skel-manage-list {
  list-style: none;
  margin: 0;
  padding: 0;
}

.skel-manage-row {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 15px 20px;
  border-bottom: 1px solid var(--ds-border-subtle);

  &:last-child {
    border-bottom: none;
  }
}

.skel-manage-thumb {
  width: 108px;
  aspect-ratio: 16 / 9;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 4px;
  overflow: hidden;
  flex-shrink: 0;
}

.skel-manage-body {
  flex: 1;
  min-width: 0;
}

.skel-manage-title-line {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 22px;
}

.skel-manage-meta {
  margin-top: 8px;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  color: var(--ds-text-muted);
}

.item-title-line {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  min-width: 0;
}

.item-featured-badge {
  margin-top: 3px;
}

.item-title {
  flex: 1;
  min-width: 0;
  margin: 0;
  font-size: 17px;
  font-weight: 700;
  line-height: 1.45;
  color: var(--ds-text-primary);
  word-break: break-word;
  transition: color 140ms ease;
}

.item-content {
  margin-top: 10px;

  &.has-cover {
    display: flex;
    align-items: flex-start;
    gap: 16px;
  }
}

.item-cover {
  width: 172px;
  aspect-ratio: 16 / 9;
  border-radius: 4px;
  overflow: hidden;
  background: var(--ds-bg-panel);
  flex-shrink: 0;

  img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }
}

.item-excerpt {
  margin: 0;
  flex: 1;
  min-width: 0;
  font-size: 14.5px;
  line-height: 1.7;
  color: var(--ds-text-secondary);
  display: -webkit-box;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.item-meta {
  margin-top: 12px;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  font-size: 13px;
  color: var(--ds-text-muted);
}

.meta-dot {
  opacity: 0.6;
}

.meta-replies {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.meta-resources {
  color: var(--ds-text-secondary);
}

.feed-state {
  padding: 46px 24px;
  text-align: center;
}

.state-title {
  margin: 0 0 6px;
  font-size: 15px;
  font-weight: 600;
  color: var(--ds-text-primary);
}

.state-desc {
  margin: 0 0 14px;
  font-size: 13px;
  color: var(--ds-text-muted);
}

.state-actions {
  display: inline-flex;
  gap: 8px;
}

.feed-pager {
  display: flex;
  justify-content: center;
  padding: 16px 22px;
  border-top: 1px solid var(--ds-border-subtle);
}

// =============== 右侧栏：创作成就 & 创作管理 ===============
.author-aside {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.side-card {
  padding: 16px 18px;
}

.side-heading {
  margin: 0 0 14px;
  font-size: 14.5px;
  font-weight: 700;
  color: var(--ds-text-primary);

  &.is-flush {
    margin: 0;
  }
}

.side-head-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 12px;
}

.side-action-link {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 2px 4px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-secondary);
  font-size: 12px;
  cursor: pointer;
  transition: color 140ms ease, background-color 140ms ease;

  &:hover {
    color: var(--ds-text-primary);
    background: var(--ds-hover-bg);
  }
}

.aside-level-block {
  display: flex;
  flex-direction: column;
  gap: 7px;
  padding-bottom: 12px;
  border-bottom: 1px solid var(--ds-border-subtle);
}

.aside-level-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.aside-level-name-group {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.aside-level-rank {
  font-size: 15px;
  font-weight: 700;
  color: var(--ds-text-primary);
  font-variant-numeric: tabular-nums;
}

.aside-level-title {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ds-text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.aside-level-exp {
  font-size: 11.5px;
  color: var(--ds-text-muted);
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

.aside-level-bar {
  width: 100%;
  height: 4px;
  border-radius: 2px;
  background: var(--ds-hover-bg);
  overflow: hidden;
}

.aside-level-fill {
  display: block;
  height: 100%;
  background: var(--ds-brand);
  border-radius: 2px;
  transition: width 260ms ease;
}

.aside-titles-block {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding-top: 12px;

  &:first-of-type {
    padding-top: 0;
  }
}

.aside-level-block + .aside-titles-block {
  padding-top: 12px;
}

.aside-titles-label {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 12px;
  color: var(--ds-text-muted);
}

.aside-titles-count {
  font-size: 11.5px;
  font-weight: 600;
  color: var(--ds-text-secondary);
  font-variant-numeric: tabular-nums;
}

.aside-titles-wall {
  display: flex;
  flex-wrap: wrap;
  gap: 10px 8px;
  padding-top: 2px;
}

.aside-titles-more {
  align-self: flex-start;
  padding: 2px 0;
  border: none;
  background: transparent;
  color: var(--ds-text-secondary);
  font-size: 11.5px;
  cursor: pointer;

  &:hover {
    color: var(--ds-text-primary);
    text-decoration: underline;
  }
}

.aside-titles-empty {
  margin: 0;
  font-size: 12px;
  line-height: 1.55;
  color: var(--ds-text-muted);
}

.achievement-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 12px;

  li {
    display: flex;
    align-items: center;
    gap: 10px;
    font-size: 13.5px;
    color: var(--ds-text-secondary);
  }
}

.ach-icon {
  color: var(--ds-text-muted);
  flex-shrink: 0;
}

.ach-label {
  flex: 1;
}

.ach-val {
  font-size: 14px;
  font-weight: 700;
  color: var(--ds-text-primary);
}

// =============== 容器宽度响应 ===============
// 说明：按主页内容区实际可用宽度切换双栏与名片排布，侧边栏展开/收起与窗口缩放均保持均衡比例。
@container author-shell (max-width: 780px) {
  .profile-banner {
    height: 152px;
  }

  .profile-unified-veil {
    --unified-veil-rise: 38px;
  }

  .author-columns {
    grid-template-columns: 1fr;
  }

  .profile-contact-strip {
    margin-left: 0;
    justify-content: flex-start;
  }
}

@container author-shell (max-width: 560px) {
  .profile-banner {
    height: 128px;
  }

  .profile-unified-veil {
    --unified-veil-rise: 32px;
    --unified-veil-right-mid: 88%;
    --unified-veil-right: 80%;
  }

  :root[data-theme='dark'] .profile-unified-veil {
    --unified-veil-right-mid: 82%;
    --unified-veil-right: 72%;
  }

  .profile-body {
    gap: 14px;
    padding: 0 16px 16px;
  }

  .profile-avatar-box {
    width: 88px;
    height: 88px;
    margin-top: -36px;
    border-width: 3px;
  }

  .profile-main {
    padding-top: 8px;
  }

  .profile-name {
    font-size: 20px;
  }

  .profile-bottom-row {
    flex-direction: column;
    align-items: flex-start;
  }

  .profile-actions {
    width: 100%;
  }

  .feed-header {
    padding: 12px 16px;
  }

  .feed-controls {
    width: 100%;
  }

  .search-pill {
    flex: 1;
    width: auto;
  }

  .skel-studio-head {
    flex-direction: column;
    align-items: stretch;
    gap: 8px;
    padding: 0 16px 10px;
  }

  .skel-studio-tab {
    height: 46px;
  }

  .skel-status-bar {
    padding: 9px 16px;
  }

  .skel-manage-row {
    padding: 14px 16px;
    gap: 12px;
  }

  .skel-manage-thumb {
    width: 96px;
  }
}

// =============== 共创开发者名片定制区、流光边框与作者置顶帖 ===============
// 说明：仅在 profile.coCreator.active 为真或治理态时生效，不改变普通用户主页任何样式。
//       流光边框采用 content-box / border-box 差集遮罩 + GPU 合成层纯 transform 旋转双光弧，
//       在 100%/125%/150%/200% DPI 下四边等宽无锯齿；减弱动态或关闭页面动画时停驻为对角静态流光。
.profile-card.has-cocreator-accent {
  border-color: color-mix(in srgb, var(--cc-accent) 26%, var(--ds-border-subtle));

  .profile-avatar-box {
    box-shadow: 0 0 0 1px var(--cc-accent-border), 0 2px 8px rgba(0, 0, 0, 0.12);
  }

  &:not(.is-unified-cover) .profile-banner:not(.has-image) {
    background:
      radial-gradient(ellipse 75% 110% at 82% 20%, var(--cc-accent-soft), transparent 72%),
      linear-gradient(125deg, var(--ds-bg-panel) 0%, var(--ds-hover-bg) 52%, var(--cc-accent-soft) 100%);
  }

  &.is-unified-cover .cocreator-dir-chip {
    background: color-mix(in srgb, var(--ds-bg-panel-elevated) 72%, var(--cc-accent-soft));
    backdrop-filter: blur(4px);
  }
}

.profile-cocreator-accent-border {
  position: absolute;
  inset: 0;
  z-index: 4;
  box-sizing: border-box;
  border-radius: 3px;
  padding: 2px;
  overflow: hidden;
  pointer-events: none;
  opacity: 0.78;
  -webkit-mask:
    linear-gradient(#000 0 0) content-box,
    linear-gradient(#000 0 0) border-box;
  -webkit-mask-composite: xor;
  mask:
    linear-gradient(#000 0 0) content-box,
    linear-gradient(#000 0 0) border-box;
  mask-composite: exclude;

  &::before {
    content: '';
    position: absolute;
    top: 50%;
    left: 50%;
    width: max(150%, 760px);
    aspect-ratio: 1;
    transform: translate(-50%, -50%) rotate(0deg);
    will-change: transform;
    background: conic-gradient(
      from 0deg,
      transparent 0deg,
      transparent 65deg,
      color-mix(in srgb, var(--cc-accent) 20%, transparent) 95deg,
      color-mix(in srgb, var(--cc-accent) 82%, transparent) 122deg,
      var(--cc-accent-text) 135deg,
      color-mix(in srgb, var(--cc-accent) 48%, transparent) 144deg,
      transparent 156deg,
      transparent 245deg,
      color-mix(in srgb, var(--cc-accent) 20%, transparent) 275deg,
      color-mix(in srgb, var(--cc-accent) 82%, transparent) 302deg,
      var(--cc-accent-text) 315deg,
      color-mix(in srgb, var(--cc-accent) 48%, transparent) 324deg,
      transparent 336deg,
      transparent 360deg
    );
    animation: profile-accent-border-flow 7.5s linear infinite;
  }
}

:root[data-theme='dark'] .profile-cocreator-accent-border {
  opacity: 0.96;
}

@keyframes profile-accent-border-flow {
  from {
    transform: translate(-50%, -50%) rotate(0deg);
  }
  to {
    transform: translate(-50%, -50%) rotate(360deg);
  }
}

@media (prefers-reduced-motion: reduce) {
  .profile-cocreator-accent-border::before {
    animation: none;
  }
}

.ds-page-animations-off .profile-cocreator-accent-border::before {
  animation: none;
}

.banned-status-badge {
  display: inline-flex;
  align-items: center;
  height: 22px;
  padding: 0 8px;
  border-radius: 3px;
  border: 1px solid var(--ds-error-border);
  background: var(--ds-error-bg);
  color: var(--ds-error);
  font-size: 11.5px;
  font-weight: 600;
  white-space: nowrap;
  flex-shrink: 0;
}

.cocreator-profile-strip {
  margin-top: 9px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.cocreator-tagline {
  margin: 0;
  font-size: 13.5px;
  line-height: 1.55;
  color: var(--ds-text-secondary);
  word-break: break-word;
}

.cocreator-tags-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 5px;
}

.cocreator-dir-chip {
  display: inline-flex;
  align-items: center;
  height: 21px;
  padding: 0 7px;
  border-radius: 3px;
  border: 1px solid var(--cc-accent-border);
  background: var(--cc-accent-soft);
  color: var(--cc-accent-text);
  font-size: 11.5px;
  font-weight: 600;
  line-height: 1;
}

.cocreator-skill-chip {
  display: inline-flex;
  align-items: center;
  height: 21px;
  padding: 0 7px;
  border-radius: 3px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
  color: var(--ds-text-secondary);
  font-size: 11.5px;
  line-height: 1;
}

.cocreator-social-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.cocreator-social-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 26px;
  max-width: 190px;
  padding: 0 9px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 12px;
  cursor: pointer;
  transition: border-color 140ms ease, background-color 140ms ease, color 140ms ease;

  span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  &:hover,
  &:focus-visible {
    border-color: var(--cc-accent-border);
    background: var(--cc-accent-soft);
    color: var(--cc-accent-text);
    outline: none;
  }
}

.pinned-posts-band {
  padding: 14px 22px 16px;
  border-bottom: 1px solid var(--ds-border-subtle);
  background: color-mix(in srgb, var(--cc-accent-soft) 55%, transparent);
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.pinned-band-head {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12.5px;
  font-weight: 700;
  color: var(--cc-accent-text);
}

.pinned-band-icon {
  flex-shrink: 0;
}

.pinned-posts-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;

  &.is-single {
    grid-template-columns: 1fr;
  }
}

.pinned-post-card {
  --bracket-color: var(--cc-accent);
  --bracket-size: 14px;
  --bracket-inset: -1px;

  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 12px 14px;
  border-radius: 4px;
  border: 1px solid var(--cc-accent-border);
  background: var(--ds-bg-panel-elevated);
  color: inherit;
  text-align: left;
  font: inherit;
  cursor: pointer;
  transition: border-color 140ms ease, background-color 140ms ease;

  &:hover,
  &:focus-visible {
    background: var(--ds-hover-bg);
    outline: none;

    .pinned-post-title {
      color: var(--cc-accent-text);
    }
  }
}

.pinned-post-title-row {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.pinned-post-title {
  flex: 1;
  min-width: 0;
  font-size: 14.5px;
  font-weight: 700;
  color: var(--ds-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  transition: color 140ms ease;
}

.pinned-post-excerpt {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.55;
  color: var(--ds-text-secondary);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.pinned-post-meta {
  margin-top: auto;
  padding-top: 2px;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 5px;
  font-size: 11.5px;
  color: var(--ds-text-muted);
}

@container author-shell (max-width: 640px) {
  .pinned-posts-grid {
    grid-template-columns: 1fr;
  }

  .pinned-posts-band {
    padding: 12px 16px 14px;
  }
}
</style>
