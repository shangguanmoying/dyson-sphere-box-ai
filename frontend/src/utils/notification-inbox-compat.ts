import type {notification} from '../../wailsjs/go/models'

// =============== 站内信数据兼容 ===============
// 说明：优先采用服务端结构化字段，兼容内置旧模板；普通消息的正文直接作为摘要。
// 边界：论坛发布审核仅向桌面视图提供结果与说明；无法识别的自定义文案不推断业务字段。

export type InboxEntry = Pick<notification.InboxEntry,
  'ID' | 'title' | 'templateCode' | 'bizType' | 'bizID' | 'readAt' | 'recalledAt' | 'createdAt' | 'detail'
> & {summary: string}

const FORUM_REVIEW_TEMPLATE = 'box_forum_publication_review'

export function isForumPublicationReview(entry: Pick<InboxEntry, 'templateCode' | 'bizType'>): boolean {
  return entry.templateCode === FORUM_REVIEW_TEMPLATE || entry.bizType === 'forum.review'
}

const LEGACY_TEMPLATES: ReadonlyArray<{code: string; bizType: string; pattern: RegExp; action?: string}> = [
  {code: FORUM_REVIEW_TEMPLATE, bizType: 'forum.review', pattern: /^(?<lead>您的论坛(?:帖子|回复)发布审核)(?<result>未通过|通过)/u},
  {code: 'box_feedback_review', bizType: 'feedback', pattern: /^(?<lead>您的社区反馈内容审核)(?<result>未通过|通过)/u},
  {code: 'box_cocreator_application_reviewed', bizType: 'cocreator', pattern: /^(?<lead>您的核心共创计划申请审核)(?<result>未通过|通过)/u},
  {code: 'box_cocreator_status_changed', bizType: 'cocreator', pattern: /^(?<lead>您的核心共创资格已)(?<result>授予|撤销|恢复)/u},
  {code: 'box_cocreator_privileges_updated', bizType: 'cocreator', pattern: /^(?<lead>您的核心共创权益已)(?<result>更新)/u},
  {code: 'box_forum_title_changed', bizType: 'forum.title', pattern: /^(?<lead>您的论坛头衔)「(?<target>.+?)」已(?<result>授予|撤销|恢复)/su},
  {code: 'box_forum_post_featured', bizType: 'forum.post', pattern: /^(?<lead>您的帖子)「(?<target>.+?)」已被(?:「(?<actor>.*?)」|论坛版务)(?<result>设为精华)/su},
  {code: 'box_forum_content_moderated', bizType: 'forum.moderation', pattern: /^(?<lead>您的论坛(?:帖子|回复|资源))(?:（关联帖子「(?<target>.*?)」）)?已被(?:「(?<actor>.*?)」|版务)(?<result>隐藏|恢复|下架|删除|撤回)/su},
  {code: 'box_forum_report_handled', bizType: 'forum.report', pattern: /^(?<lead>您提交的论坛举报（编号 \d+）)已(?<result>处理完成)/u},
  {code: 'box_account_mute_changed', bizType: 'community.mute', pattern: /^(?<lead>您的盒子账号)已被(?:「(?<actor>.*?)」|管理员)(?<result>禁言|解禁)(?:（(?<duration>[^）]+)）)?/su},
  {code: 'box_account_status_changed', bizType: 'community.account', pattern: /^(?<lead>您的盒子账号)已(?:被(?:「(?<actor>.*?)」|管理员))?(?<result>封禁|解封)/su},
  {code: 'box_forum_reply_published', bizType: 'forum.post', pattern: /^(?<lead>您的帖子)「(?<target>.+?)」(?<result>收到了一条新回复)/su, action: 'reply'},
  {code: 'box_feedback_comment', bizType: 'feedback', pattern: /^(?<lead>您的反馈星收到了一条新留言)(?:，请前往社区反馈查看。)?/u, action: 'comment'},
  {code: 'box_feedback_likes', bizType: 'feedback', pattern: /^(?<lead>您的反馈星已从其他用户处收到 \d+ 个点赞)/u, action: 'like'},
  {code: 'box_feedback_progress', bizType: 'feedback', pattern: /^(?<lead>您的反馈已有官方回应)/u, action: 'respond'},
  {code: 'box_feedback_progress', bizType: 'feedback', pattern: /^(?<lead>您的反馈已被官方采纳)/u, action: 'accept'},
  {code: 'box_feedback_progress', bizType: 'feedback', pattern: /^(?<lead>您的反馈已在版本 .+? 中实现)/u, action: 'implement'},
  {code: 'box_feedback_progress', bizType: 'feedback', pattern: /^(?<lead>您发布的反馈内容已由管理员移除)/u, action: 'remove'},
]

const LEGACY_ACTIONS: Readonly<Record<string, string>> = {
  通过: 'approve',
  未通过: 'reject',
  授予: 'grant',
  撤销: 'revoke',
  恢复: 'restore',
  更新: 'update',
  设为精华: 'feature',
  隐藏: 'hide',
  下架: 'takeDown',
  删除: 'delete',
  撤回: 'withdraw',
  处理完成: 'handle',
  禁言: 'mute',
  解禁: 'unmute',
  封禁: 'ban',
  解封: 'unban',
}

const LEGACY_SIGNOFF = /^\s*[（(]\s*(?:审批人|审核人|操作人)\s*[：:]\s*([\s\S]*?)[）)](?=\s*[。.，,]|\s*$)/u
const FEEDBACK_SIGNOFF = /^。操作人：([\s\S]*?)(?=。(?:说明：|$))/u
const LEGACY_REASON = /^\s*[。.]\s*(?:说明|审核意见|原因)\s*[：:]\s*([\s\S]*)$/u
const REVIEWER_LABEL = /(?:审批人|审核人|操作人)\s*[：:]/u

// 按模板拆分已有旧文案。保留正文中的跳转提示和限时处置时长。
function readLegacyPresentation(
  entry: Pick<InboxEntry, 'templateCode' | 'bizType'>,
  text: string,
): {templateCode: string; summary: string; detail: notification.InboxDetail} | undefined {
  const isMention = /^forum\.(?:post|reply)\.mention$/u.test(entry.bizType)
  if (entry.templateCode === 'box_forum_interaction' || isMention) {
    const action = isMention ? 'mention' : entry.bizType === 'forum.reply' ? 'reply' : undefined
    return {
      templateCode: 'box_forum_interaction',
      summary: text,
      detail: {action},
    }
  }

  for (const {code, bizType, pattern, action} of LEGACY_TEMPLATES) {
    if (entry.templateCode ? entry.templateCode !== code : entry.bizType !== bizType) continue
    const match = pattern.exec(text)
    if (!match?.groups) continue

    const {lead, result, target, actor, duration} = match.groups
    const isFeedbackProgress = code === 'box_feedback_progress'
    const rest = isFeedbackProgress
      ? text.slice(match[0].length).replace(/请前往社区反馈查看详情。$/u, '')
      : text.slice(match[0].length)
    const signoff = (isFeedbackProgress ? FEEDBACK_SIGNOFF : LEGACY_SIGNOFF).exec(rest)
    const tail = rest.slice(signoff?.[0].length ?? 0).trim()
    if (tail && !/^[。.，,]/u.test(tail)) continue

    const reason = LEGACY_REASON.exec(tail)
    const joinedLead = action || lead.endsWith('审核') || lead.endsWith('已') ? lead : `${lead}已`
    const durationText = duration && duration !== '永久' ? `（${duration}）` : ''
    const reasonText = isFeedbackProgress ? reason?.[1].replace(/。$/u, '') : reason?.[1]
    return {
      templateCode: code,
      summary: `${joinedLead}${result || ''}${durationText}${reason ? '。' : tail || '。'}`,
      detail: {
        action: action || LEGACY_ACTIONS[result],
        actorName: (actor || signoff?.[1])?.trim() || undefined,
        targetTitle: target?.trim() || undefined,
        permanent: duration === '永久' || undefined,
        reason: reasonText?.trim() || undefined,
      },
    }
  }
}

// 在进入收件箱缓存前建立统一的数据结构，避免视图再次读取旧版原始正文。
export function adaptInboxEntry({body, summary, detail, ...entry}: notification.InboxEntry): InboxEntry {
  const forumReview = isForumPublicationReview(entry)
  const text = summary?.trim() || ''
  const rawBody = body?.trim() || ''
  const legacy = readLegacyPresentation(entry, rawBody)
  const displayDetail = detail ?? legacy?.detail

  if (!forumReview) {
    return {
      ...entry,
      templateCode: entry.templateCode || legacy?.templateCode,
      summary: text || legacy?.summary || rawBody,
      detail: displayDetail,
    }
  }

  const legacySummary = readLegacyPresentation({templateCode: FORUM_REVIEW_TEMPLATE, bizType: entry.bizType}, text)
  const reviewDetail = displayDetail ?? legacySummary?.detail
  const title = REVIEWER_LABEL.test(entry.title) ? '论坛发布审核' : entry.title
  const safeSummary = [legacySummary?.summary || text, legacy?.summary].find((value) => value && !REVIEWER_LABEL.test(value))
  return {
    ...entry,
    title,
    templateCode: FORUM_REVIEW_TEMPLATE,
    summary: safeSummary || title.trim(),
    detail: reviewDetail && {...reviewDetail, actorName: undefined, actorAvatar: undefined},
  }
}
