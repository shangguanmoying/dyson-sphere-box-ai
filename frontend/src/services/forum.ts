import {ref, shallowRef} from 'vue'
import * as forumBindings from '../../wailsjs/go/forum/ForumService'
import {forum as forumModels} from '../../wailsjs/go/models'
import {ClipboardSetText} from '../../wailsjs/runtime/runtime'
import {accountSessionKey, syncAccountSessionFromBackend, verifiedAccountSession} from '../pages/services/account'
import {readUserMutedDetails, type ForumModerationTargetType, type UserMutedDetails} from '../types/cocreator'
import {normalizeCoCreatorDirections, normalizeCoCreatorPrivileges, normalizeCoCreatorProfile} from './cocreator'
import type {
  ForumAuthorProfile,
  ForumCategory,
  ForumCoverAction,
  ForumDeleteReplyResult,
  ForumLimits,
  ForumLocalDraftDetail,
  ForumLocalDraftSummary,
  ForumMentionSearchPage,
  ForumMyOverview,
  ForumMyPostDetail,
  ForumMyPostFilterStatus,
  ForumMyPostSummary,
  ForumMyTitleCenter,
  ForumPage,
  ForumPostDetail,
  ForumPostShareResult,
  ForumPostSort,
  ForumPostSummary,
  ForumReply,
  ForumReplyLocation,
  ForumReportTargetType,
  ForumResource,
  ForumSelectedLocalFile,
  ForumShareResolveResult,
  ForumTitleStylesheet,
  ForumUpdatePostResult,
  PendingForumModTarget,
} from '../types/forum'

// =============== 社区论坛 Wails 服务封装 ===============
// 说明：统一注入已验证账号 sessionKey、校验并发会话切走与标准化错误原因；媒体读取走 AssetServer 鉴权代理路径。
// 边界：不保存敏感令牌，不直接访问应用服务器；遇到登录失效或强制改密时同步重置前端会话。

export class ForumError extends Error {
  constructor(readonly reason: string, message: string, readonly details?: UserMutedDetails) {
    super(message)
  }
}

const errorLabels: Record<string, string> = {
  invalid: '提交内容或正文资源标签不符合要求，请检查后重试。',
  invalidInput: '请检查输入内容或所选文件后重试。',
  tooManyMentions: '提及用户数量超过上限（帖子最多 10 人，回复最多 5 人）。',
  mentionUserUnavailable: '所提及的用户不存在或当前不可用，请移除后重试。',
  notFound: '目标内容不存在、已隐藏或资源已下架。',
  categoryDisabled: '该分类已停用，请重新选择其他分类。',
  saveTooLarge: '存档超过 512 MiB 限制。',
  fileTooLarge: '上传文件超过该类型的大小限制。',
  requestTooLarge: '单次请求上传内容过大，请减少附件数量或体积后重试。',
  quotaExceeded: '当前账号托管文件已超过 2 GiB 容量上限。',
  alreadyHandled: '该举报已处理。',
  conflict: '请求标识已用于其他内容，或目标状态已变化。',
  rateLimited: '操作过于频繁，请稍后再试。',
  unavailable: '论坛服务暂不可用，请稍后重试。',
  shareUnavailable: '当前服务端暂未开放帖子分享链接，请稍后再试。',
  forbidden: '当前账号无权执行该论坛操作。',
  cannotModifySelf: '无法对本人执行此治理操作。',
  protectedTarget: '目标账号受保护，无法执行此治理操作。',
  userMuted: '当前账号处于禁言状态，暂时无法提交。',
  unsupported: '当前服务器暂未提供该社区论坛功能。',
  bridgeUnsupported: '当前客户端运行进程尚未包含最新社区接口，请重启客户端后重试。',
  timeout: '请求超时，请稍后重试。已填写的内容和所选文件会保留。',
  stale: '账号会话已切换。',
  canceled: '请求已取消。',
  unauthorized: '登录已失效，请重新登录。',
  passwordRequired: '请先在账号窗口修改密码。',
}

function normalizeForumError(error: unknown): ForumError {
  if (error instanceof ForumError) return error
  const messageField = error && typeof error === 'object' && 'message' in error ? error.message : ''
  const raw = typeof error === 'string' ? error : typeof messageField === 'string' ? messageField : ''
  let payload: Record<string, unknown> = {}
  try {
    const parsed: unknown = JSON.parse(raw)
    if (parsed && typeof parsed === 'object') payload = parsed as Record<string, unknown>
  } catch {
    // 非结构化异常走兜底提示
  }
  const reason = typeof payload.reason === 'string' ? payload.reason : 'requestFailed'
  const message = typeof payload.message === 'string' && payload.message.trim()
    ? payload.message.trim()
    : errorLabels[reason] || '连接社区论坛失败，请稍后重试。'
  return new ForumError(reason, message, reason === 'userMuted' ? readUserMutedDetails(payload) : undefined)
}

function assertBridgeMethod(name: keyof typeof forumBindings): void {
  const bridge = (window as Window & {go?: {forum?: {ForumService?: Record<string, unknown>}}}).go?.forum?.ForumService
  if (typeof bridge?.[name] !== 'function') {
    throw new ForumError('bridgeUnsupported', errorLabels.bridgeUnsupported)
  }
}

async function runSessionCall<T>(methodName: keyof typeof forumBindings, invoke: (sessionKey: string) => Promise<T>): Promise<T> {
  const sessionKey = accountSessionKey.value
  if (!sessionKey) {
    throw new ForumError('stale', errorLabels.stale)
  }
  assertBridgeMethod(methodName)
  try {
    const result = await invoke(sessionKey)
    if (sessionKey !== accountSessionKey.value) {
      throw new ForumError('stale', errorLabels.stale)
    }
    return result
  } catch (error) {
    if (sessionKey !== accountSessionKey.value) {
      throw new ForumError('stale', errorLabels.stale)
    }
    const failure = normalizeForumError(error)
    if (failure.reason === 'unauthorized' || failure.reason === 'passwordRequired' || failure.reason === 'stale') {
      void syncAccountSessionFromBackend(failure.reason, failure.message)
    }
    throw failure
  }
}

// =============== 论坛分享桥接 ===============
// 说明：生成和反查均由后端捕获并校验当前已验证会话，前端复核在途响应所属会话。
/** 获取公开帖子的规范短链及分享文案。 */
export function createForumPostShare(postId: number): Promise<ForumPostShareResult> {
  return runSessionCall('CreatePostShare', () => forumBindings.CreatePostShare(postId))
}

/** 实时解析公开帖子的短码。 */
export function resolveForumPostShare(code: string): Promise<ForumShareResolveResult> {
  return runSessionCall('ResolvePostShare', () => forumBindings.ResolvePostShare(code))
}

/** 使用桌面剪贴板原样写入后端生成的文案或短链。 */
export async function copyForumShareText(text: string): Promise<void> {
  if (!await ClipboardSetText(text)) throw new Error('写入剪贴板失败，请重试')
}

/** 打开系统保存对话框将分享卡片 PNG 写入本机；用户取消时返回空字符串。 */
export async function saveForumShareCardImage(fileName: string, pngBase64: string): Promise<string> {
  assertBridgeMethod('SaveShareCardImage')
  try {
    return await forumBindings.SaveShareCardImage(fileName, pngBase64)
  } catch (error) {
    throw normalizeForumError(error)
  }
}

// 说明：生成经 Wails AssetServer 鉴权代理的远端媒体地址；附带会话代次避免切换账号后读到缓存。
export function buildForumMediaUrl(resourceId: number): string {
  const rawGen = String(verifiedAccountSession.value?.generation ?? '').trim()
  return rawGen && rawGen !== '0'
    ? `/__dsbox/forum/media/${resourceId}?g=${encodeURIComponent(rawGen)}`
    : `/__dsbox/forum/media/${resourceId}`
}

// 说明：将服务端返回的个人主页封面路径（含可选 v 版本查询串）映射为经 Wails AssetServer 鉴权代理的地址。
// 边界：空串表示未设置自定义封面，返回空串交由界面回退默认渐变；附带会话代次防止切号读取旧图。
export function buildForumAuthorBannerUrl(authorId: number, bannerPath?: string): string {
  const rawBanner = bannerPath?.trim() ?? ''
  if (!authorId || authorId <= 0 || !rawBanner) return ''
  const params = new URLSearchParams()
  try {
    const parsed = new URL(rawBanner, 'http://local.invalid')
    const version = parsed.searchParams.get('v')?.trim() ?? ''
    if (version) params.set('v', version)
  } catch {
    // 非标准查询串时省略版本号，交由服务端读取该作者当前生效封面
  }
  const rawGen = String(verifiedAccountSession.value?.generation ?? '').trim()
  if (rawGen && rawGen !== '0') {
    params.set('g', rawGen)
  }
  const query = params.toString()
  return query ? `/__dsbox/forum/author-banner/${authorId}?${query}` : `/__dsbox/forum/author-banner/${authorId}`
}

// 说明：生成经 Wails AssetServer 同源代理的作者头像地址，供分享卡片 Canvas 无跨域污染地绘制真实头像。
// 边界：空串或协议相对地址返回空串，交由调用方回退默认头像；附带会话代次避免切号复用旧缓存。
export function buildForumAvatarProxyUrl(rawAvatar: string | undefined): string {
  const raw = rawAvatar?.trim() ?? ''
  if (!raw || raw.startsWith('//')) return ''
  const params = new URLSearchParams()
  params.set('src', raw)
  const rawGen = String(verifiedAccountSession.value?.generation ?? '').trim()
  if (rawGen && rawGen !== '0') {
    params.set('g', rawGen)
  }
  return `/__dsbox/forum/avatar-proxy?${params.toString()}`
}

// 说明：生成用于发帖和带图回复重试幂等的 UUID v4。
export function createForumRequestId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (char) => {
    const rand = Math.floor(Math.random() * 16)
    const value = char === 'x' ? rand : (rand & 0x3) | 0x8
    return value.toString(16)
  })
}

/** 读取论坛分类，显式刷新时跳过 Go 层已保存的结果。 */
export async function fetchForumCategories(force = false, snapshotOnly = false): Promise<ForumCategory[]> {
  return runSessionCall('Categories', (sessionKey) =>
    forumBindings.Categories(forumModels.SessionRequest.createFrom({sessionKey, force, snapshotOnly})),
  ) as Promise<ForumCategory[]>
}

export interface FetchForumPostsInput {
  categoryId?: number
  authorId?: number
  keyword?: string
  onlyFeatured?: boolean
  sort?: ForumPostSort
  page: number
  pageSize: number
  force?: boolean
  snapshotOnly?: boolean
}

/** 读取公开帖子分页列表，支持按分类、作者、关键词、仅看精华及排序条件筛选。 */
export async function fetchForumPosts(
  input: FetchForumPostsInput,
): Promise<ForumPage<ForumPostSummary>> {
  return runSessionCall('Posts', (sessionKey) =>
    forumBindings.Posts(forumModels.PostListRequest.createFrom({
      categoryId: input.categoryId ?? 0,
      authorId: input.authorId ?? 0,
      keyword: input.keyword ?? '',
      onlyFeatured: Boolean(input.onlyFeatured),
      sort: input.sort ?? '',
      page: input.page,
      pageSize: input.pageSize,
      force: Boolean(input.force),
      snapshotOnly: input.snapshotOnly,
      sessionKey,
    })),
  ) as Promise<ForumPage<ForumPostSummary>>
}

/** 读取作者公开主页资料与创作统计。 */
export async function fetchForumAuthorProfile(authorId: number, force = false, snapshotOnly = false): Promise<ForumAuthorProfile> {
  const result = await runSessionCall('AuthorProfile', (sessionKey) =>
    forumBindings.AuthorProfile(forumModels.AuthorProfileRequest.createFrom({sessionKey, authorId, force, snapshotOnly})),
  )
  const coCreator = result.coCreator
  return {
    ...result,
    coCreator: coCreator ? {
      ...coCreator,
      directions: normalizeCoCreatorDirections(coCreator.directions),
      profile: coCreator.profile ? normalizeCoCreatorProfile(coCreator.profile) : null,
      pinnedPosts: (coCreator.pinnedPosts ?? []) as ForumPostSummary[],
    } : undefined,
    governanceTarget: result.governanceTarget ?? undefined,
  } as ForumAuthorProfile
}

/** 上传或替换当前登录作者的个人主页封面图片，返回最新封面路径。 */
export async function uploadForumMyBanner(fileName: string, contentBase64: string): Promise<{banner: string}> {
  return runSessionCall('UploadMyBanner', (sessionKey) =>
    forumBindings.UploadMyBanner(forumModels.UploadMyBannerRequest.createFrom({
      sessionKey,
      fileName,
      contentBase64,
    })),
  )
}

/** 移除当前登录作者的个人主页封面，恢复默认背景。 */
export async function deleteForumMyBanner(): Promise<{banner: string}> {
  return runSessionCall('DeleteMyBanner', (sessionKey) =>
    forumBindings.DeleteMyBanner(forumModels.SessionRequest.createFrom({sessionKey, force: true})),
  )
}

export interface FetchForumMyPostsInput {
  status?: ForumMyPostFilterStatus
  keyword?: string
  page: number
  pageSize: number
  force?: boolean
  snapshotOnly?: boolean
}

/** 读取当前登录作者的「我的帖子」分页列表。 */
export async function fetchForumMyPosts(input: FetchForumMyPostsInput): Promise<ForumPage<ForumMyPostSummary>> {
  return runSessionCall('MyPosts', (sessionKey) =>
    forumBindings.MyPosts(forumModels.MyPostListRequest.createFrom({
      sessionKey,
      status: input.status ?? 'all',
      keyword: input.keyword ?? '',
      page: input.page,
      pageSize: input.pageSize,
      force: Boolean(input.force),
      snapshotOnly: input.snapshotOnly,
    })),
  ) as Promise<ForumPage<ForumMyPostSummary>>
}

/** 读取作者私有帖子完整详情，用于编辑回填及待审/驳回/下架帖私读。 */
export async function fetchForumMyPostDetail(postId: number, force = false, snapshotOnly = false): Promise<ForumMyPostDetail> {
  return runSessionCall('MyPostDetail', (sessionKey) =>
    forumBindings.MyPostDetail(forumModels.PostDetailRequest.createFrom({sessionKey, postId, force, snapshotOnly})),
  ) as Promise<ForumMyPostDetail>
}

/** 读取服务端当前生效的论坛内容与附件限制配置（由服务端 config.yaml 驱动）。 */
export async function fetchForumLimits(force = false, snapshotOnly = false): Promise<ForumLimits> {
  const result = await runSessionCall('Limits', (sessionKey) =>
    forumBindings.Limits(forumModels.SessionRequest.createFrom({sessionKey, force, snapshotOnly})),
  )
  return {
    ...result,
    coCreatorPrivileges: result.coCreatorPrivileges ? normalizeCoCreatorPrivileges(result.coCreatorPrivileges) : undefined,
    governanceCapabilities: result.governanceCapabilities ?? undefined,
    muteStatus: result.muteStatus ?? undefined,
  }
}

/** 设置或取消帖子精华，权限和目标状态由服务端校验。 */
export function setForumPostFeatured(postId: number, featured: boolean): Promise<void> {
  return runSessionCall('SetPostFeatured', () => forumBindings.SetPostFeatured(postId, featured))
}

/** 提交版务隐藏操作，帖子和回复使用各自的目标 ID。 */
export function hideForumTarget(targetType: ForumModerationTargetType, targetId: number, reason: string): Promise<void> {
  return runSessionCall('HideTarget', () => forumBindings.HideTarget(targetType, targetId, reason))
}

/** 版务撤回回复，父帖 ID 用于定位对话及刷新关联缓存。 */
export function withdrawForumReplyByModerator(postId: number, replyId: number, reason: string): Promise<void> {
  return runSessionCall('WithdrawReplyByModerator', () => forumBindings.WithdrawReplyByModerator(postId, replyId, reason))
}

/** 读取当前登录作者的托管配额与各状态帖子统计。 */
export async function fetchForumMyOverview(force = false, snapshotOnly = false): Promise<ForumMyOverview> {
  return runSessionCall('MyOverview', (sessionKey) =>
    forumBindings.MyOverview(forumModels.SessionRequest.createFrom({sessionKey, force, snapshotOnly})),
  ) as Promise<ForumMyOverview>
}

/** 读取当前登录用户的永久头衔库、当前佩戴状态与等级成长进度。 */
export async function fetchForumMyTitles(force = false, snapshotOnly = false): Promise<ForumMyTitleCenter> {
  return runSessionCall('MyTitles', (sessionKey) =>
    forumBindings.MyTitles(forumModels.SessionRequest.createFrom({sessionKey, force, snapshotOnly})),
  ) as Promise<ForumMyTitleCenter>
}

/** 切换当前佩戴头衔；titleCode 传空串表示恢复自动跟随最高等级头衔。 */
export async function equipForumMyTitle(titleCode: string): Promise<ForumMyTitleCenter> {
  return runSessionCall('EquipMyTitle', (sessionKey) =>
    forumBindings.EquipMyTitle(forumModels.EquipMyTitleRequest.createFrom({sessionKey, titleCode})),
  ) as Promise<ForumMyTitleCenter>
}

/** 读取服务端聚合编译后的头衔自定义 CSS 与内容版本号。 */
export async function fetchForumTitleStylesheet(force = false, snapshotOnly = false): Promise<ForumTitleStylesheet> {
  return runSessionCall('TitleStylesheet', (sessionKey) =>
    forumBindings.TitleStylesheet(forumModels.SessionRequest.createFrom({sessionKey, force, snapshotOnly})),
  ) as Promise<ForumTitleStylesheet>
}

/** 读取帖子详情，刷新资源状态时跳过 Go 层已保存的结果。 */
export async function fetchForumPostDetail(postId: number, force = false, snapshotOnly = false): Promise<ForumPostDetail> {
  return runSessionCall('PostDetail', (sessionKey) =>
    forumBindings.PostDetail(forumModels.PostDetailRequest.createFrom({sessionKey, postId, force, snapshotOnly})),
  ) as Promise<ForumPostDetail>
}

export async function fetchForumReplies(postId: number, page: number, pageSize: number, force = false, snapshotOnly = false): Promise<ForumPage<ForumReply>> {
  return runSessionCall('Replies', (sessionKey) =>
    forumBindings.Replies(forumModels.ReplyListRequest.createFrom({sessionKey, postId, page, pageSize, force, snapshotOnly})),
  ) as Promise<ForumPage<ForumReply>>
}

/** 分页读取指定顶层主楼下的全部可见子回复。 */
export async function fetchForumReplyChildren(
  postId: number,
  replyId: number,
  page: number,
  pageSize = 10,
  force = false,
  snapshotOnly = false,
): Promise<ForumPage<ForumReply>> {
  return runSessionCall('ReplyChildren', (sessionKey) =>
    forumBindings.ReplyChildren(forumModels.ReplyChildrenRequest.createFrom({
      sessionKey,
      postId,
      replyId,
      page,
      pageSize,
      force,
      snapshotOnly,
    })),
  ) as Promise<ForumPage<ForumReply>>
}

/** 定位单条回复所在的主楼页码与子回复页码，供站内信与审核通知一键直达。 */
export async function locateForumReply(
  postId: number,
  replyId: number,
  pageSize = 20,
  childPageSize = 10,
): Promise<ForumReplyLocation> {
  return runSessionCall('LocateReply', (sessionKey) =>
    forumBindings.LocateReply(forumModels.ReplyLocateRequest.createFrom({
      sessionKey,
      postId,
      replyId,
      pageSize,
      childPageSize,
    })),
  ) as Promise<ForumReplyLocation>
}

/** 撤回当前登录作者本人发布的单条可见评论（顶层主楼或二级子回复）。 */
export async function deleteForumReply(postId: number, replyId: number): Promise<ForumDeleteReplyResult> {
  return runSessionCall('DeleteReply', (sessionKey) =>
    forumBindings.DeleteReply(forumModels.DeleteReplyRequest.createFrom({
      sessionKey,
      postId,
      replyId,
    })),
  ) as Promise<ForumDeleteReplyResult>
}

export interface SearchForumMentionUsersInput {
  keyword: string
  postId?: number
  page?: number
  pageSize?: number
}

/** 按昵称关键词检索可供 @ 提及的社区用户候选分页（需由调用方保证关键词非空）。 */
export async function searchForumMentionUsers(input: SearchForumMentionUsersInput): Promise<ForumMentionSearchPage> {
  return runSessionCall('SearchMentionUsers', (sessionKey) =>
    forumBindings.SearchMentionUsers(forumModels.MentionUserSearchRequest.createFrom({
      sessionKey,
      keyword: input.keyword,
      postId: input.postId ?? 0,
      page: input.page ?? 1,
      pageSize: input.pageSize ?? 8,
    })),
  ) as Promise<ForumMentionSearchPage>
}

// =============== 发布审核通知 ===============
// 说明：按审核记录 ID 查询作者可见结果。通过的目标交给当前论坛页消费，账号作用域随目标一起传递。
export function fetchForumPublicationReview(id: string): Promise<forumModels.PublicationReview> {
  return runSessionCall('PublicationReview', (sessionKey) => forumBindings.PublicationReview(sessionKey, id))
}

export const forumReviewTarget = shallowRef<{sessionKey: string; postId: number; replyId: number} | null>(null)
// 说明：跨路由跳转到社区个人页时传递目标分区与筛选状态，仅在匹配当前已验证会话时消费一次。
export const forumSelfStudioTarget = shallowRef<{
  sessionKey: string
  section?: 'posts' | 'drafts'
  status?: ForumMyPostFilterStatus
  force?: boolean
} | null>(null)

export interface PublishForumPostPayload {
  coverJpeg?: string
  requestId: string
  categoryId: number
  title: string
  body: string
  bodyFormat?: 'markdown' | 'plain'
  blueprint?: {name: string; blueprintCode: string}
  blueprintFilePath?: string
  mod?: {namespace?: string; packageName?: string; version?: string; url?: string}
  modFilePath?: string
  saveFilePath?: string
  media?: Array<{slot: string; path: string}>
}

export async function publishForumPost(payload: PublishForumPostPayload): Promise<{id: number}> {
  return runSessionCall('PublishPost', (sessionKey) =>
    forumBindings.PublishPost(forumModels.PublishPostRequest.createFrom({
      sessionKey,
      requestId: payload.requestId,
      categoryId: payload.categoryId,
      coverJpeg: payload.coverJpeg,
      title: payload.title,
      body: payload.body,
      bodyFormat: payload.bodyFormat || 'markdown',
      blueprint: payload.blueprint,
      blueprintFilePath: payload.blueprintFilePath || '',
      mod: payload.mod,
      modFilePath: payload.modFilePath || '',
      saveFilePath: payload.saveFilePath || '',
      media: payload.media ?? [],
    })),
  )
}

export interface UpdateForumPostPayload {
  postId: number
  requestId: string
  categoryId: number
  title: string
  body: string
  bodyFormat?: 'markdown' | 'plain'
  coverAction: ForumCoverAction
  coverJpeg?: string
  blueprint?: {name: string; blueprintCode: string}
  blueprintFilePath?: string
  mod?: {namespace?: string; packageName?: string; version?: string; url?: string}
  modFilePath?: string
  saveFilePath?: string
  keepResourceIds?: number[]
  media?: Array<{slot: string; path: string}>
}

/** 提交帖子编辑或审核驳回后的重新提交，支持封面三态及已有远端资源无损保留。 */
export async function updateForumPost(payload: UpdateForumPostPayload): Promise<ForumUpdatePostResult> {
  return runSessionCall('UpdatePost', (sessionKey) =>
    forumBindings.UpdatePost(forumModels.UpdatePostRequest.createFrom({
      sessionKey,
      postId: payload.postId,
      requestId: payload.requestId,
      categoryId: payload.categoryId,
      title: payload.title,
      body: payload.body,
      bodyFormat: payload.bodyFormat || 'markdown',
      coverAction: payload.coverAction,
      coverJpeg: payload.coverJpeg || '',
      blueprint: payload.blueprint,
      blueprintFilePath: payload.blueprintFilePath || '',
      mod: payload.mod,
      modFilePath: payload.modFilePath || '',
      saveFilePath: payload.saveFilePath || '',
      keepResourceIds: payload.keepResourceIds ?? [],
      media: payload.media ?? [],
    })),
  ) as Promise<ForumUpdatePostResult>
}

/** 永久删除当前登录作者的帖子并释放对应托管空间。 */
export async function deleteForumPost(postId: number): Promise<{id: number}> {
  return runSessionCall('DeletePost', (sessionKey) =>
    forumBindings.DeletePost(forumModels.DeletePostRequest.createFrom({sessionKey, postId})),
  )
}

// =============== 本地 SQLite 草稿箱 ===============
// 说明：草稿仅保存在本地设备 SQLite 中，按当前服务器与登录账号隔离；不计入远端托管空间。

export async function listForumLocalDrafts(): Promise<ForumLocalDraftSummary[]> {
  return runSessionCall('ListLocalDrafts', (sessionKey) =>
    forumBindings.ListLocalDrafts(forumModels.SessionRequest.createFrom({sessionKey, force: true})),
  ) as Promise<ForumLocalDraftSummary[]>
}

export async function getForumLocalDraft(id: number): Promise<ForumLocalDraftDetail> {
  return runSessionCall('GetLocalDraft', (sessionKey) =>
    forumBindings.GetLocalDraft(forumModels.LocalDraftIDRequest.createFrom({sessionKey, id})),
  ) as Promise<ForumLocalDraftDetail>
}

export interface SaveForumLocalDraftPayload {
  id?: number
  categoryId: number
  title: string
  body: string
  coverJpeg?: string
  bindingsJson: string
  resourceSummary: string
}

export async function saveForumLocalDraft(payload: SaveForumLocalDraftPayload): Promise<ForumLocalDraftSummary> {
  return runSessionCall('SaveLocalDraft', (sessionKey) =>
    forumBindings.SaveLocalDraft(forumModels.SaveLocalDraftRequest.createFrom({
      sessionKey,
      id: payload.id ?? 0,
      categoryId: payload.categoryId,
      title: payload.title,
      body: payload.body,
      coverJpeg: payload.coverJpeg || '',
      bindingsJson: payload.bindingsJson,
      resourceSummary: payload.resourceSummary,
    })),
  ) as Promise<ForumLocalDraftSummary>
}

export async function deleteForumLocalDraft(id: number): Promise<void> {
  await runSessionCall('DeleteLocalDraft', (sessionKey) =>
    forumBindings.DeleteLocalDraft(forumModels.LocalDraftIDRequest.createFrom({sessionKey, id})),
  )
}

export interface PublishForumReplyPayload {
  postId: number
  requestId: string
  body: string
  bodyFormat?: 'markdown' | 'plain'
  replyToReplyId?: number
  images?: Array<{slot: string; path: string}>
}

export async function publishForumReply(payload: PublishForumReplyPayload): Promise<ForumReply> {
  return runSessionCall('PublishReply', (sessionKey) =>
    forumBindings.PublishReply(forumModels.PublishReplyRequest.createFrom({
      sessionKey,
      postId: payload.postId,
      requestId: payload.requestId,
      body: payload.body,
      bodyFormat: payload.bodyFormat || 'markdown',
      replyToReplyId: payload.replyToReplyId || 0,
      images: payload.images ?? [],
    })),
  ) as Promise<ForumReply>
}

export async function reportForumTarget(targetType: ForumReportTargetType, targetId: number, reason: string): Promise<{id: number}> {
  return runSessionCall('Report', (sessionKey) =>
    forumBindings.Report(forumModels.ReportRequest.createFrom({
      sessionKey,
      targetType,
      targetId,
      reason,
    })),
  )
}

export async function verifyForumResource(resourceId: number): Promise<ForumResource> {
  return runSessionCall('GetResource', (sessionKey) =>
    forumBindings.GetResource(forumModels.ResourceActionRequest.createFrom({sessionKey, resourceId})),
  ) as Promise<ForumResource>
}

export async function fetchForumBlueprintCode(resourceId: number): Promise<{name: string; blueprintCode: string}> {
  return runSessionCall('FetchBlueprintCode', (sessionKey) =>
    forumBindings.FetchBlueprintCode(forumModels.ResourceActionRequest.createFrom({sessionKey, resourceId})),
  )
}

export async function importForumBlueprint(resourceId: number): Promise<{message: string; name: string; type: string; source: string}> {
  return runSessionCall('ImportBlueprint', (sessionKey) =>
    forumBindings.ImportBlueprint(forumModels.ResourceActionRequest.createFrom({sessionKey, resourceId})),
  )
}

export async function importForumSave(resourceId: number): Promise<{message: string; name: string; type: string; source: string}> {
  return runSessionCall('ImportSave', (sessionKey) =>
    forumBindings.ImportSave(forumModels.ResourceActionRequest.createFrom({sessionKey, resourceId})),
  )
}

export async function importForumMod(resourceId: number): Promise<{message: string; name: string; type: string; source: string}> {
  return runSessionCall('ImportMod', (sessionKey) =>
    forumBindings.ImportMod(forumModels.ResourceActionRequest.createFrom({sessionKey, resourceId})),
  )
}

export async function selectForumImages(maxCount: number): Promise<{files: ForumSelectedLocalFile[]; canceled: boolean}> {
  assertBridgeMethod('SelectImages')
  try {
    const result = await forumBindings.SelectImages(maxCount)
    return {
      files: (result.files ?? []) as ForumSelectedLocalFile[],
      canceled: Boolean(result.canceled),
    }
  } catch (error) {
    throw normalizeForumError(error)
  }
}

export type CropImageKind = 'avatar' | 'authorBanner' | 'postCover'
export const cropImageTypes: readonly string[] = ['image/jpeg', 'image/png', 'image/webp', 'image/gif', 'image/bmp']
let cropImageDialogOpen = false

/** 打开桌面单图选择器。取消时返回空结果，调用方负责在读取后释放本地预览。 */
export async function selectForumCropImage(kind: CropImageKind): Promise<ForumSelectedLocalFile | undefined> {
  if (cropImageDialogOpen) return undefined
  assertBridgeMethod('SelectCropImage')
  cropImageDialogOpen = true
  try {
    const file = await forumBindings.SelectCropImage(kind)
    return file.previewUrl ? file : undefined
  } catch (error) {
    throw normalizeForumError(error)
  } finally {
    cropImageDialogOpen = false
  }
}

/** 校验拖入编辑器的本机图片路径并注册受控本地预览，不复制原文件。 */
export async function prepareForumDroppedImages(
  paths: string[],
  maxCount: number,
): Promise<{files: ForumSelectedLocalFile[]; canceled: boolean}> {
  assertBridgeMethod('PrepareImages')
  try {
    const result = await forumBindings.PrepareImages(paths, maxCount)
    return {
      files: (result.files ?? []) as ForumSelectedLocalFile[],
      canceled: Boolean(result.canceled),
    }
  } catch (error) {
    throw normalizeForumError(error)
  }
}

/** 在无法解析磁盘路径时暂存拖入图片二进制并注册受控本地预览。 */
export async function stageForumDroppedImages(
  files: Array<{name: string; contentBase64: string}>,
  maxCount: number,
): Promise<{files: ForumSelectedLocalFile[]; canceled: boolean}> {
  assertBridgeMethod('StageDroppedImages')
  try {
    const result = await forumBindings.StageDroppedImages(
      forumModels.StageDroppedImagesRequest.createFrom({files, maxCount}),
    )
    return {
      files: (result.files ?? []) as ForumSelectedLocalFile[],
      canceled: Boolean(result.canceled),
    }
  } catch (error) {
    throw normalizeForumError(error)
  }
}

export async function selectForumVideo(): Promise<{files: ForumSelectedLocalFile[]; canceled: boolean}> {
  assertBridgeMethod('SelectVideo')
  try {
    const result = await forumBindings.SelectVideo()
    return {
      files: (result.files ?? []) as ForumSelectedLocalFile[],
      canceled: Boolean(result.canceled),
    }
  } catch (error) {
    throw normalizeForumError(error)
  }
}

export async function selectForumResourceFile(kind: 'blueprint' | 'mod' | 'save'): Promise<{files: ForumSelectedLocalFile[]; canceled: boolean}> {
  assertBridgeMethod('SelectResourceFile')
  try {
    const result = await forumBindings.SelectResourceFile(kind)
    return {
      files: (result.files ?? []) as ForumSelectedLocalFile[],
      canceled: Boolean(result.canceled),
    }
  } catch (error) {
    throw normalizeForumError(error)
  }
}

export async function releaseForumLocalPreviews(tokens: string[]): Promise<void> {
  if (!tokens.length) return
  try {
    assertBridgeMethod('ReleaseLocalPreviews')
    await forumBindings.ReleaseLocalPreviews(tokens)
  } catch {
    // 清理预览令牌失败不阻塞界面状态更新
  }
}

// =============== 模组市场跳转协同状态 ===============
// 说明：论坛模组卡点击「在模组市场查看」时写入目标包坐标，由模组页激活后消费并自动定位打开对应包或版本。
export const pendingForumModTarget = ref<PendingForumModTarget | null>(null)

export function setPendingForumModTarget(target: PendingForumModTarget | null): void {
  pendingForumModTarget.value = target
}

export function consumePendingForumModTarget(): PendingForumModTarget | null {
  const current = pendingForumModTarget.value
  pendingForumModTarget.value = null
  return current
}
