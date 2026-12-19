// =============== 赞助模块前端类型定义 ===============
// 说明：与服务端 /client/sponsor/* 契约及 Go apiDefinition/sponsor DTO 保持同构，供服务封装、状态编排与界面组件共用。
// 边界：只描述前端视图模型与传输契约，不耦合后端数据库字段或管理端接口字段。

/** 当前账号的赞助权益状态：未绑定、已绑定但当前无生效权益、永久权益已生效 */
export type SponsorMembershipState = 'unbound' | 'bound_pending' | 'unlocked'

/** 匿名公开目录接口返回的单条启用赞助档位（固定六个字段） */
export interface SponsorCatalogLevel {
  readonly level: number
  readonly code: string
  readonly name: string
  readonly description: string
  readonly minAmountCents: number
  readonly hasPlanId: boolean
}

/** GET /open/sponsor/catalog 返回的匿名公开赞助目录 */
export interface SponsorCatalogResult {
  readonly levels: readonly SponsorCatalogLevel[]
}

/** 服务端启用的单个公开赞助档位（含已登录态额外返回的 planId 与权益编码） */
export interface SponsorPublicLevel extends SponsorCatalogLevel {
  readonly planId: string
  readonly entitlements: readonly string[]
}

/** 当前盒子账号与爱发电账号的一对一绑定信息 */
export interface SponsorBinding {
  readonly bound: boolean
  readonly provider: string
  readonly afdianUserId: string
  readonly afdianName: string
  readonly boundAt: string | null
  readonly canUnbind: boolean
}

/** 当前账号的赞助权益快照与升级基准 */
export interface SponsorMembership {
  readonly state: SponsorMembershipState
  readonly isActive: boolean
  readonly isPermanent: boolean
  readonly level: number
  readonly levelCode: string
  readonly levelName: string
  readonly accumulatedCents: number
  readonly thresholdCents: number
  readonly nextLevelCents: number | null
  readonly remainingCents: number
  readonly entitlements: readonly string[]
  readonly unlockedAt: string | null
}

/** verify 与 claim 接口返回的完整赞助视图数据 */
export interface SponsorVerification {
  readonly userId: number
  readonly binding: SponsorBinding
  readonly membership: SponsorMembership
  readonly levels: readonly SponsorPublicLevel[]
}

/** checkout 接口返回的爱发电收银台跳链结果 */
export interface SponsorCheckoutResult {
  readonly checkoutUrl: string
  readonly customOrderId: string
  readonly expireAt: string
}

/** 赞助卡片当前选中的方案：正整数档位编号或 'custom'（自选金额） */
export type SponsorSelection = number | 'custom'

/** 游客选中档位并触发登录时暂存的核对基准，用于登录后按 verify 结果校验价格与在售状态 */
export interface SponsorPendingGuestSelection {
  readonly selection: SponsorSelection
  readonly expectedMinAmountCents?: number
  readonly expectedName?: string
}

/** 同会话、同方案有效期内本地记忆的最近一次跳链，用于重新打开付款页而不重复生成新关联标识 */
export interface SponsorActiveCheckout {
  readonly sessionKey: string
  readonly selection: SponsorSelection
  readonly checkoutUrl: string
  readonly customOrderId: string
  readonly expireAt: string
}

/** 致谢名单个人公开展示意愿枚举 */
export type SponsorAcknowledgmentVisibility = 'hidden' | 'named' | 'anonymous'

/** 公开赞助致谢名单中的单条脱敏展示记录（纯文本 + 可选公开头像地址） */
export interface SponsorAcknowledgmentItem {
  readonly displayName: string
  readonly avatar: string
  readonly anonymous: boolean
  readonly message: string
}

/** 公开赞助致谢名单中的单个档位分区 */
export interface SponsorAcknowledgmentTierGroup {
  readonly level: number
  readonly code: string
  readonly name: string
  readonly minAmountCents: number
  readonly totalSponsors: number
  readonly sponsors: readonly SponsorAcknowledgmentItem[]
}

/** GET /open/sponsor/acknowledgments 返回的分页结果 */
export interface SponsorAcknowledgmentsPage {
  readonly page: number
  readonly pageSize: number
  readonly total: number
  readonly list: readonly SponsorAcknowledgmentTierGroup[]
  readonly asOf: string
}

/** GET / PUT /client/sponsor/acknowledgment 返回的个人致谢资格与展示设置 */
export interface SponsorMyAcknowledgment {
  readonly eligible: boolean
  readonly canSetMessage: boolean
  readonly listed: boolean
  readonly visibility: SponsorAcknowledgmentVisibility
  readonly displayName: string
  readonly message: string
}
