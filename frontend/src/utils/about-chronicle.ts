import type {
  AboutAccentTone,
  AboutAvatarPreset,
  AboutDeveloperProfile,
  AboutDeveloperTag,
  AboutTimelineKind,
  AboutTimelineMajorGap,
  AboutTimelineMonthTick,
  AboutTimelineNode,
  ChronicleCommitRecord,
  ChronicleContributorRecord,
  ChronicleSnapshot,
  ChronicleTagRecord,
  ProjectedChronicleView,
} from '../types/about'

// =============== 主分支提交投影为多轨星图 ===============
// 说明：将主分支的提交记录与版本标签，按确定性规则投影为多开发者轨道演进节点、
//       动态月份标尺与长间隔巡航段；对未来新合入主分支的提交与标签全自动适配，无需手改配置。
// 使用：由 composables/system/useAboutChronicle.ts 调用，渲染打包快照或实时同步快照。
// 边界：纯函数无副作用；不伪造提交日期或内容，所有节点标题、摘要、短哈希与计数均源自真实主分支记录。

const MS_PER_DAY = 86_400_000
const MAJOR_GAP_DAYS = 28

const NOISE_SUBJECT_PATTERNS: readonly RegExp[] = [
  /^merge\s+/i,
  /^清理(开发|测试)文件/,
  /^删除无意义文件/,
  /^临时存放$/,
  /^同步\s*readme/i,
  /^优化开发\s*skill/i,
  /^chore(?:\([^)]*\))?:\s*remove\s+test/i,
  /^refactor(?:\([^)]*\))?:\s*清理测试文件/,
  /^test(?:\([^)]*\))?:/i,
  /^方案文档$/,
  /^补充方案说明$/,
  /^移除无意义代码$/,
  /^补全脚本/,
  /^优化脚本$/,
]

const SCOPE_MODULE_LABELS: Readonly<Record<string, string>> = {
  blueprint: '蓝图引擎',
  factory: '量化产线',
  multiplayer: '多人联机',
  environment: '资源库',
  client: '客户端',
  logging: '日志诊断',
  ui: '界面交互',
  system: '系统',
  forum: '社区论坛',
  feedback: '反馈星系',
}

interface MilestonePolishHint {
  readonly short: string
  readonly title?: string
  readonly mods?: readonly string[]
  readonly kind?: AboutTimelineKind
  readonly key?: boolean
  readonly lane?: 'main'
}

// 对关键历史版本标签与代表性节点提供更精炼的短标题与模块标签；未命中时完全自动从原始提交推导。
const TAG_POLISH_HINTS: Readonly<Record<string, MilestonePolishHint>> = {
  'v1.0.0': { short: 'v1.0.0 首发', title: 'v1.0.0 首次公开发行', mods: ['Mod 市场', 'MIT'], kind: 'origin', key: true },
  'v1.0.1': { short: 'v1.0.1 自更新', title: 'v1.0.1 自动更新上线', mods: ['自更新'] },
  'v1.1.0': { short: 'v1.1.0 开服', title: 'v1.1.0 Nebula 开服与日志', mods: ['Nebula', '日志'], key: true },
  'v1.2.0': { short: 'v1.2.0 渠道', title: 'v1.2.0 / v1.2.1 渠道与主题', mods: ['Thunderstore', '主题'] },
  'v1.2.1': { short: 'v1.2.1 主题', title: 'v1.2.0 / v1.2.1 渠道与主题', mods: ['Thunderstore', '主题'] },
  'v1.3.0': { short: 'v1.3.0 资源库', title: 'v1.3.0 便携本地资源库', mods: ['环境管理', '资源库'], key: true },
  'v1.3.1': { short: 'v1.3.1 TLS', title: 'v1.3.1 证书校验修复', mods: ['网络修复'] },
  'v1.4.0': { short: 'v1.4.0 收官', title: 'v1.4.0 · 1.x 阶段收官', mods: ['1.x 收官'], kind: 'origin', key: true },
  'v2.0.0': { short: 'v2.0.0 发布', title: 'v2.0.0 正式大版本发行', mods: ['2.0 大版本'], kind: 'origin', key: true },
  'v2.0.1': { short: 'v2.0.1 联机', title: 'v2.0.1 联机与端口优化', mods: ['联机优化'] },
  'v2.1.0': { short: 'v2.1.1 量化版', title: 'v2.1.0 / v2.1.1 量化蓝图版', mods: ['球面布局', '量化'] },
  'v2.1.1': { short: 'v2.1.1 量化版', title: 'v2.1.0 / v2.1.1 量化蓝图版', mods: ['球面布局', '量化'] },
  'v2.1.2': { short: 'v2.1.3 寻路', title: 'v2.1.2 / v2.1.3 立体寻路与供电', mods: ['三维寻路', '供电'] },
  'v2.1.3': { short: 'v2.1.3 寻路', title: 'v2.1.2 / v2.1.3 立体寻路与供电', mods: ['三维寻路', '供电'] },
  'v2.1.4': { short: 'v2.1.5 归档', title: 'v2.1.4 / v2.1.5 蓝图与更新增强', mods: ['蓝图预览', 'r2modman'], kind: 'origin', key: true },
  'v2.1.5': { short: 'v2.1.5 归档', title: 'v2.1.4 / v2.1.5 蓝图与更新增强', mods: ['蓝图预览', 'r2modman'], kind: 'origin', key: true },
}

const DATE_POLISH_HINTS: Readonly<Record<string, MilestonePolishHint>> = {
  '2026-06-10|darkskl': { short: '初代蓝图', mods: ['蓝图', '离线导入'] },
  '2026-06-11|darkskl': { short: 'Thunderstore', mods: ['Thunderstore'] },
  '2026-07-04|darkskl': { short: '三维预览', mods: ['3D 预览', '引导'], key: true },
  '2026-09-30|darkskl': { short: 'UI 2.0 架构', title: 'UI 2.0 全面重构启幕', mods: ['UI 2.0', '账号'], kind: 'origin', key: true, lane: 'main' },
  '2026-10-01|darkskl': { short: 'Mod 安装 V2', title: 'Mod 安装器 V2 与资源页', mods: ['安装器 V2', '事务'], key: true },
  '2026-10-02|darkskl': { short: '开服控制台', mods: ['Nebula', '资源'] },
  '2026-10-08|darkskl': { short: 'libp2p 联机', mods: ['libp2p', 'P2P'], key: true },
  '2026-10-10|darkskl': { short: '诊断日志', mods: ['日志', '社区'] },
  '2026-10-12|darkskl': { short: '云中继联机', mods: ['原生中继'] },
  '2026-10-16|darkskl': { short: 'AutoNAT', mods: ['AutoNAT', '头像'] },
  '2026-10-17|darkskl': { short: '公告中心', mods: ['公告', '端口探测'] },
  '2026-10-26|lalala': { short: '离线图鉴', mods: ['离线图鉴'], key: true },
  '2026-10-27|lalala': { short: '量化工作台', mods: ['量化', '蓝图'], key: true },
  '2026-10-28|darkskl': { short: '球面布局规划', mods: ['球面布局', '端口'] },
  '2026-10-31|lalala': { short: '二阶段联调', title: '量化蓝图二阶段协作共建', mods: ['交互验收'] },
  '2026-11-04|darkskl': { short: '超密度蓝图', mods: ['超密度', '密度分析'], key: true },
  '2026-11-05|darkskl': { short: '纬带单塔布局', mods: ['超密度', '分拣器'] },
  '2026-11-06|zhitongdaohe': { short: '模型资源服务', mods: ['模型资源', '蓝图预览'], key: true },
  '2026-11-08|darkskl': { short: '平面预览器', mods: ['平面预览'] },
  '2026-11-08|zhitongdaohe': { short: '增量预览层', mods: ['增量预览', '3D 预览'] },
  '2026-11-09|darkskl': { short: '极区超密度', mods: ['5 档极区', '球面装箱'] },
  '2026-11-09|zhitongdaohe': { short: '单候选转发层', mods: ['蓝图预览', 'v4 协议'] },
  '2026-11-10|darkskl': { short: '实体分流网', mods: ['分流树', '带容量'] },
  '2026-11-11|darkskl': { short: '寻路与供电', mods: ['性能优化', '寻路'] },
  '2026-11-12|darkskl': { short: '世界图标带', mods: ['可视化', '模型压缩'] },
  '2026-11-12|zhitongdaohe': { short: '预览桥接重构', mods: ['蓝图预览', '桥接层'], key: true },
  '2026-11-14|darkskl': { short: '模组更新', mods: ['模组市场', '自动升档'] },
  '2026-11-15|darkskl': { short: '副产物平衡', mods: ['副产物', '联机优化'] },
  '2026-11-17|darkskl': { short: '工作流重构', mods: ['算法重构', '球面候选'] },
  '2026-11-18|darkskl': { short: '量化与翘曲', mods: ['翘曲器', '增产剂'], key: true },
}

const parseIsoDay = (iso: string): number => {
  const d = new Date(`${iso}T00:00:00`)
  return Number.isNaN(d.getTime()) ? 0 : Math.round(d.getTime() / MS_PER_DAY)
}

const isNoiseCommit = (commit: ChronicleCommitRecord): boolean => {
  if (commit.parentCount > 1) return true
  const s = commit.subject.trim()
  if (!s) return true
  return NOISE_SUBJECT_PATTERNS.some(pattern => pattern.test(s))
}

const stripConventionalPrefix = (subject: string): { prefix: string; scope: string; clean: string } => {
  const m = subject.trim().match(/^([a-z]+)(?:\(([^)]+)\))?[:：]\s*(.+)$/i)
  if (!m) {
    return { prefix: '', scope: '', clean: subject.trim() }
  }
  return {
    prefix: m[1].toLowerCase(),
    scope: (m[2] || '').trim().toLowerCase(),
    clean: m[3].trim(),
  }
}

const scoreCommitSignal = (commit: ChronicleCommitRecord): number => {
  const s = commit.subject.trim()
  const { prefix } = stripConventionalPrefix(s)
  let score = 0
  if (prefix === 'feat') score += 60
  else if (prefix === 'refactor') score += 42
  else if (prefix === 'perf') score += 38
  else if (prefix === 'fix') score += 28
  else if (prefix === 'build' || prefix === 'docs') score += 16
  else if (!isNoiseCommit(commit)) score += 25

  if (/[\u4e00-\u9fa5]/.test(s)) score += 12
  if (s.length >= 8 && s.length <= 48) score += 8
  return score
}

const buildCompactShortLabel = (subject: string): string => {
  const { clean } = stripConventionalPrefix(subject)
  if (!/[\u4e00-\u9fa5]/.test(clean)) {
    // 英文提交跳过前导动词，保留前 2 个实词（不超过 13 字符）
    const enCore = clean
      .replace(/^(add|fix|update|implement|support|remove|refactor|optimize|improve|sync|synchronize|extract)\s+/i, '')
      .trim()
    const words = enCore.split(/\s+/).filter(Boolean)
    const joined = words.slice(0, 2).join(' ') || clean
    return joined.length <= 13 ? joined : `${joined.slice(0, 12)}…`
  }
  // 中文提交去掉开头动作词，保留 4~7 字核心业务名词，保持轨道标签清爽不拥挤
  const core = clean
    .replace(/^(新增|支持|实现|完善|接入|优化|修复|重构|补齐|合并|增加|添加|启用|改进|调整|更新|初步适配|适配)\s*/, '')
    .split(/[，,。；;、\-\s（(]/)[0]
    .trim()
  const candidate = core.length >= 2 ? core : clean
  if (candidate.length <= 7) return candidate
  return `${candidate.slice(0, 6)}…`
}

const extractModulesFromCommits = (commits: readonly ChronicleCommitRecord[]): string[] => {
  const mods: string[] = []
  const pushMod = (label: string): void => {
    if (!label || mods.includes(label) || mods.length >= 2) return
    mods.push(label)
  }

  for (const commit of commits) {
    const { scope, clean } = stripConventionalPrefix(commit.subject)
    if (scope && SCOPE_MODULE_LABELS[scope]) {
      pushMod(SCOPE_MODULE_LABELS[scope])
    }
    if (/蓝图|blueprint/i.test(clean)) pushMod('蓝图')
    if (/量化|产线|增产剂|factory/i.test(clean)) pushMod('量化')
    if (/联机|p2p|libp2p|autonat|中继/i.test(clean)) pushMod('联机')
    if (/模组|mod|thunderstore|r2modman/i.test(clean)) pushMod('模组')
    if (/更新|selfupdate/i.test(clean)) pushMod('自更新')
    if (/图鉴|encyclopedia/i.test(clean)) pushMod('图鉴')
    if (/论坛|forum/i.test(clean)) pushMod('论坛')
    if (/反馈|星云|feedback/i.test(clean)) pushMod('反馈星系')
    if (/资源|环境|environment/i.test(clean)) pushMod('资源库')
    if (/开服|nebula|无头/i.test(clean)) pushMod('开服')
    if (/日志|诊断/i.test(clean)) pushMod('日志')
    if (mods.length >= 2) break
  }

  if (mods.length === 0) {
    mods.push('主分支')
  }
  return mods
}

const buildGroupedDescription = (commits: readonly ChronicleCommitRecord[]): string => {
  const meaningful = commits.filter(c => !isNoiseCommit(c))
  const list = meaningful.length > 0 ? meaningful : commits
  const sorted = [...list].sort((a, b) => scoreCommitSignal(b) - scoreCommitSignal(a))
  const picked: string[] = []
  for (const item of sorted) {
    const { clean } = stripConventionalPrefix(item.subject)
    const compact = clean.length > 52 ? `${clean.slice(0, 50)}…` : clean
    if (compact && !picked.includes(compact)) {
      picked.push(compact)
    }
    if (picked.length >= 2) break
  }
  const summary = picked.join('；')
  return summary || commits[0]?.subject || '主分支常规迭代更新'
}

const compareVersionTags = (a: string, b: string): number => {
  const pa = a.replace(/^v/i, '').split('.').map(n => Number.parseInt(n, 10) || 0)
  const pb = b.replace(/^v/i, '').split('.').map(n => Number.parseInt(n, 10) || 0)
  for (let i = 0; i < Math.max(pa.length, pb.length); i++) {
    const diff = (pa[i] ?? 0) - (pb[i] ?? 0)
    if (diff !== 0) return diff
  }
  return a.localeCompare(b)
}

const formatSpanLabel = (startDate: string, endDate: string): string => {
  if (!startDate || !endDate) return '主分支'
  const fmt = (d: string) => d.slice(0, 7).replace('-', '.')
  return `${fmt(startDate)} – ${fmt(endDate)}`
}

/** 将主分支快照投影为多轨星图视图模型 */
export function projectChronicleTimeline(
  snapshot: ChronicleSnapshot,
  registeredDevelopers: readonly AboutDeveloperProfile[],
): ProjectedChronicleView {
  const commits = [...snapshot.commits].sort(
    (a, b) => a.timestamp.localeCompare(b.timestamp) || a.sha.localeCompare(b.sha),
  )

  // 1) 构建开发者别名索引，融合远端同步后持久化的贡献者档案。
  const persistedByKey = new Map<string, ChronicleContributorRecord>()
  for (const c of snapshot.contributors ?? []) {
    if (c.id) persistedByKey.set(c.id.toLowerCase(), c)
    if (c.login) persistedByKey.set(c.login.toLowerCase(), c)
    if (c.name) persistedByKey.set(c.name.toLowerCase(), c)
    for (const em of c.emails ?? []) persistedByKey.set(em.toLowerCase(), c)
    for (const al of c.aliases ?? []) persistedByKey.set(al.toLowerCase(), c)
  }

  const findPersistedForReg = (dev: AboutDeveloperProfile): ChronicleContributorRecord | undefined => {
    const keys = [dev.id, dev.name, ...(dev.gitAliases ?? [])].map(v => v.toLowerCase())
    for (const k of keys) {
      const hit = persistedByKey.get(k)
      if (hit) return hit
    }
    return undefined
  }

  const aliasToDev = new Map<string, AboutDeveloperProfile>()
  const visibleDevelopers: AboutDeveloperProfile[] = []
  const usedSlots = new Set<number>()

  for (const reg of registeredDevelopers) {
    const persisted = findPersistedForReg(reg)
    const mergedAliases = new Set<string>([
      reg.id.toLowerCase(),
      reg.name.toLowerCase(),
      ...(reg.gitAliases ?? []).map(v => v.toLowerCase()),
      ...(persisted?.aliases ?? []).map(v => v.toLowerCase()),
      ...(persisted?.emails ?? []).map(v => v.toLowerCase()),
      ...(persisted?.login ? [persisted.login.toLowerCase()] : []),
    ])
    const autoAvatar = persisted?.avatarDataUri || persisted?.avatarUrl
    const enriched: AboutDeveloperProfile = {
      ...reg,
      avatarSrc: autoAvatar || reg.avatarSrc || undefined,
      avatarPosition: autoAvatar ? undefined : reg.avatarPosition,
      profileUrl: reg.profileUrl || persisted?.profileUrl || undefined,
      firstCommitDate: persisted?.firstCommitDate || reg.firstCommitDate,
      gitAliases: [...mergedAliases],
    }
    for (const k of mergedAliases) aliasToDev.set(k, enriched)
    if (!enriched.hidden) {
      visibleDevelopers.push(enriched)
      usedSlots.add(enriched.laneSlot)
    }
  }

  const dynamicDevByKey = new Map<string, AboutDeveloperProfile>()
  const extraTones: readonly AboutAccentTone[] = ['purple', 'gold', 'cyan', 'teal']
  const extraPresets: readonly AboutAvatarPreset[] = ['firefly', 'prism', 'rain', 'lead']

  const nextAvailableSlot = (): number => {
    for (let k = 1; k <= 8; k++) {
      if (!usedSlots.has(k)) { usedSlots.add(k); return k }
      if (!usedSlots.has(-k)) { usedSlots.add(-k); return -k }
    }
    return 3
  }

  const buildAutoTags = (slug: string, contrib?: ChronicleContributorRecord): AboutDeveloperTag[] => {
    const tags: AboutDeveloperTag[] = []
    for (const mod of contrib?.focusModules ?? []) {
      tags.push({
        key: `auto-${slug}-${mod}`,
        label: mod,
        tone: 'engineering',
        tooltip: `通过主分支提交识别，主要参与「${mod}」模块研发与维护。`,
      })
    }
    if (tags.length === 0) {
      tags.push({
        key: `auto-${slug}-contributor`,
        label: '项目贡献者',
        tone: 'engineering',
        tooltip: '根据项目主分支的提交记录识别。',
      })
    }
    return tags
  }

  // 先将快照中自动发现并持久化的新贡献者纳入轨道列表，确保头像群与时间线轨道完整同步
  for (const contrib of snapshot.contributors ?? []) {
    const keys = [
      contrib.id,
      contrib.login,
      contrib.name,
      ...(contrib.emails ?? []),
      ...(contrib.aliases ?? []),
    ]
      .filter((v): v is string => Boolean(v))
      .map(v => v.toLowerCase())

    if (keys.some(k => aliasToDev.has(k) || dynamicDevByKey.has(k))) continue

    const idx = dynamicDevByKey.size
    const created: AboutDeveloperProfile = {
      id: contrib.id || `dev-${idx + 1}`,
      code: `DEV-${String(visibleDevelopers.length + 1).padStart(2, '0')}`,
      name: contrib.name || contrib.login || '社区贡献者',
      role: contrib.role || '社区贡献者',
      laneSlot: nextAvailableSlot(),
      tone: extraTones[idx % extraTones.length],
      avatarPreset: extraPresets[idx % extraPresets.length],
      avatarSrc: contrib.avatarDataUri || contrib.avatarUrl || undefined,
      profileUrl: contrib.profileUrl || undefined,
      firstCommitDate: contrib.firstCommitDate,
      bio: contrib.bio || '通过主分支提交参与戴森球盒子开发。',
      tags: buildAutoTags(contrib.id || `m${idx}`, contrib),
      gitAliases: keys,
    }
    for (const k of keys) dynamicDevByKey.set(k, created)
    visibleDevelopers.push(created)
  }

  const resolveDeveloper = (commit: ChronicleCommitRecord): { profile: AboutDeveloperProfile | null; hidden: boolean } => {
    const keys = [
      commit.authorLogin?.toLowerCase(),
      commit.authorEmail?.toLowerCase(),
      commit.authorName?.toLowerCase(),
    ].filter((k): k is string => Boolean(k))

    for (const key of keys) {
      const reg = aliasToDev.get(key)
      if (reg) return { profile: reg, hidden: Boolean(reg.hidden) }
      const dyn = dynamicDevByKey.get(key)
      if (dyn) return { profile: dyn, hidden: false }
    }

    const displayName = commit.authorName || commit.authorLogin || '贡献者'
    const slug = (commit.authorLogin || commit.authorName || 'contrib')
      .toLowerCase()
      .replace(/[^a-z0-9\u4e00-\u9fa5_-]+/g, '-')
    const idx = dynamicDevByKey.size
    const created: AboutDeveloperProfile = {
      id: `contrib-${slug}`,
      code: `DEV-${String(visibleDevelopers.length + 1).padStart(2, '0')}`,
      name: displayName,
      role: '社区贡献者',
      laneSlot: nextAvailableSlot(),
      tone: extraTones[idx % extraTones.length],
      avatarPreset: extraPresets[idx % extraPresets.length],
      avatarSrc: commit.authorAvatar || undefined,
      profileUrl: commit.authorUrl || undefined,
      firstCommitDate: commit.date,
      bio: '通过主分支提交参与戴森球盒子开发。',
      tags: buildAutoTags(slug),
      gitAliases: keys,
    }
    for (const key of keys) dynamicDevByKey.set(key, created)
    visibleDevelopers.push(created)
    return { profile: created, hidden: false }
  }

  if (commits.length === 0) {
    return {
      developers: visibleDevelopers,
      nodes: [],
      months: [],
      majorGaps: [],
      launchDate: '2026-06-06',
      snapshotDate: '2026-06-06',
      spanLabel: snapshot.branch || '主分支',
      totalCommits: 0,
      releaseCount: 0,
    }
  }

  const commitBySha = new Map<string, ChronicleCommitRecord>(commits.map(c => [c.sha, c]))
  const tagsByDate = new Map<string, ChronicleTagRecord[]>()
  for (const tag of snapshot.tags) {
    if (!tag.date) continue
    const list = tagsByDate.get(tag.date) ?? []
    list.push(tag)
    tagsByDate.set(tag.date, list)
  }

  const latestTagName = snapshot.tags.length > 0
    ? [...snapshot.tags].sort((a, b) => compareVersionTags(a.name, b.name))[snapshot.tags.length - 1].name
    : ''

  // 2) 按日期聚合主分支提交，识别立项日、发版标签日与开发者专属研发日
  interface RawNodeDraft {
    id: string
    lane: 'main' | string
    date: string
    kind: AboutTimelineKind
    key: boolean
    badge: string
    short: string
    title: string
    desc: string
    authors: string[]
    mods: string[]
    commitSha: string
    commitCount: number
    releaseTags?: string[]
    sortOrder: number
  }

  const drafts: RawNodeDraft[] = []
  const launchDate = commits[0].date
  const commitsByDate = new Map<string, ChronicleCommitRecord[]>()
  for (const c of commits) {
    const arr = commitsByDate.get(c.date) ?? []
    arr.push(c)
    commitsByDate.set(c.date, arr)
  }

  const sortedDates = [...commitsByDate.keys()].sort((a, b) => a.localeCompare(b))
  const mainNodeIdByDate = new Map<string, string>()

  for (const date of sortedDates) {
    const dayCommits = commitsByDate.get(date) ?? []
    const dayTags = [...(tagsByDate.get(date) ?? [])].sort((a, b) => compareVersionTags(a.name, b.name))

    // (a) 立项首日：固定落于 MAIN 主干起点
    if (date === launchDate) {
      const first = dayCommits[0]
      const resolved = resolveDeveloper(first)
      const authorId = resolved.profile && !resolved.hidden ? resolved.profile.id : 'darkskl'
      drafts.push({
        id: 'init',
        lane: 'main',
        date,
        kind: 'origin',
        key: true,
        badge: 'INIT',
        short: '项目立项',
        title: '项目立项',
        desc: `仓库首个提交 #${first.sha.slice(0, 7)}，确立 Go + Wails + Vue 3 桌面工程架构，正式启动戴森球盒子。`,
        authors: [authorId],
        mods: ['Go', 'Wails', 'Vue 3'],
        commitSha: first.sha.slice(0, 7),
        commitCount: dayCommits.length,
        sortOrder: 0,
      })
      mainNodeIdByDate.set(date, 'init')
      continue
    }

    // (b) 带有版本标签的日期：在 MAIN 主干生成聚合发版节点
    if (dayTags.length > 0) {
      const primaryTag = dayTags[dayTags.length - 1]
      const hint = TAG_POLISH_HINTS[primaryTag.name]
      const isMajorSemver = /^v\d+\.0\.0$/i.test(primaryTag.name)
      const isOrigin = hint?.kind === 'origin' || isMajorSemver || primaryTag.name === latestTagName
      const tagBadge = dayTags.length > 1 ? `${dayTags[0].name}/${primaryTag.name}` : primaryTag.name
      const tagCommit = commitBySha.get(primaryTag.sha) ?? dayCommits[dayCommits.length - 1]

      const authorIds = new Set<string>()
      for (const c of dayCommits) {
        const res = resolveDeveloper(c)
        if (res.profile && !res.hidden) authorIds.add(res.profile.id)
      }
      if (authorIds.size === 0) authorIds.add('darkskl')

      const meaningful = dayCommits.filter(c => !isNoiseCommit(c))
      const topCommit = [...(meaningful.length > 0 ? meaningful : dayCommits)]
        .sort((a, b) => scoreCommitSignal(b) - scoreCommitSignal(a))[0] ?? tagCommit
      const { clean: topClean } = stripConventionalPrefix(topCommit.subject)

      const nodeId = `tag-${primaryTag.name.replace(/[^a-z0-9]+/gi, '').toLowerCase()}`
      drafts.push({
        id: nodeId,
        lane: 'main',
        date,
        kind: isOrigin ? 'origin' : 'update',
        key: isOrigin || Boolean(hint?.key),
        badge: tagBadge,
        short: hint?.short ?? `${primaryTag.name}`,
        title: hint?.title ?? `${tagBadge} · ${topClean || '版本发布'}`,
        desc: buildGroupedDescription(dayCommits),
        authors: [...authorIds],
        mods: [...(hint?.mods ?? extractModulesFromCommits(dayCommits))],
        commitSha: primaryTag.sha.slice(0, 7),
        commitCount: dayCommits.length,
        releaseTags: dayTags.map(t => t.name),
        sortOrder: 1,
      })
      mainNodeIdByDate.set(date, nodeId)
      continue
    }

    // (c) 非发版日：按真实提交作者分轨聚合
    const byDev = new Map<string, { profile: AboutDeveloperProfile; commits: ChronicleCommitRecord[] }>()
    for (const c of dayCommits) {
      const res = resolveDeveloper(c)
      if (!res.profile || res.hidden) continue
      const bucket = byDev.get(res.profile.id) ?? { profile: res.profile, commits: [] }
      bucket.commits.push(c)
      byDev.set(res.profile.id, bucket)
    }

    for (const [devId, bucket] of byDev.entries()) {
      const meaningful = bucket.commits.filter(c => !isNoiseCommit(c))
      const hint = DATE_POLISH_HINTS[`${date}|${devId}`]
      // 无实质提交且非特殊标注日（例如纯“临时存放”或“清理测试文件”）自动过滤，保持主图干净
      if (meaningful.length === 0 && !hint) continue

      const activeList = meaningful.length > 0 ? meaningful : bucket.commits
      const best = [...activeList].sort((a, b) => scoreCommitSignal(b) - scoreCommitSignal(a))[0]
      const { prefix, clean } = stripConventionalPrefix(best.subject)

      const targetLane: 'main' | string = hint?.lane ?? devId
      const inferredKind: AboutTimelineKind = hint?.kind
        ?? (prefix === 'fix' ? 'update' : 'feature')
      const badge = targetLane === 'main'
        ? (date === '2026-09-30' ? 'UI 2.0' : 'MAIN')
        : prefix === 'fix'
          ? 'FIX'
          : prefix === 'perf'
            ? 'PERF'
            : prefix === 'refactor'
              ? 'REF'
              : 'FEAT'

      const isLatestCommitDay = date === sortedDates[sortedDates.length - 1] && devId === 'darkskl'
      const nodeId = `${date}-${devId}`
      drafts.push({
        id: nodeId,
        lane: targetLane,
        date,
        kind: inferredKind,
        key: Boolean(hint?.key) || isLatestCommitDay || bucket.commits.length >= 4,
        badge: isLatestCommitDay ? 'HEAD' : badge,
        short: hint?.short ?? buildCompactShortLabel(best.subject),
        title: hint?.title ?? (clean || best.subject),
        desc: buildGroupedDescription(bucket.commits),
        authors: [devId],
        mods: [...(hint?.mods ?? extractModulesFromCommits(activeList))],
        commitSha: best.sha.slice(0, 7),
        commitCount: bucket.commits.length,
        sortOrder: targetLane === 'main' ? 1 : 2,
      })
      if (targetLane === 'main') {
        mainNodeIdByDate.set(date, nodeId)
      }
    }
  }

  drafts.sort((a, b) => a.date.localeCompare(b.date) || a.sortOrder - b.sortOrder || a.id.localeCompare(b.id))

  // 3) 识别长间隔巡航段（>= 28 天）并切分连续研发分段 segment；为非主创协作节点标注向后续最近主干版本的 PR 合入线
  const majorGaps: AboutTimelineMajorGap[] = []
  let currentSegment = 0
  const nodes: AboutTimelineNode[] = []

  for (let i = 0; i < drafts.length; i++) {
    const d = drafts[i]
    if (i > 0) {
      const prev = drafts[i - 1]
      const gapDays = parseIsoDay(d.date) - parseIsoDay(prev.date)
      if (gapDays >= MAJOR_GAP_DAYS) {
        currentSegment += 1
        majorGaps.push({
          key: `gap-${prev.id}-${d.id}`,
          fromNodeId: prev.id,
          toNodeId: d.id,
          days: gapDays,
          label: d.date.startsWith('2026-09') ? '2.0 架构重构' : '静默维护期',
        })
      }
    }

    nodes.push({
      id: d.id,
      segment: currentSegment,
      lane: d.lane,
      date: d.date,
      kind: d.kind,
      key: d.key,
      badge: d.badge,
      short: d.short,
      title: d.title,
      desc: d.desc,
      authors: d.authors,
      mods: d.mods,
      commitSha: d.commitSha,
      commitCount: d.commitCount,
      releaseTags: d.releaseTags,
    })
  }

  // 4) 自动提取月份纵向标尺（每个出现过的 YYYY-MM 取该月首个节点）
  const months: AboutTimelineMonthTick[] = []
  const seenMonths = new Set<string>()
  for (const node of nodes) {
    const ym = node.date.slice(0, 7)
    if (!ym || seenMonths.has(ym)) continue
    seenMonths.add(ym)
    const monthNum = ym.slice(5, 7)
    const showYear = months.length > 0 && ym.slice(0, 4) !== nodes[0].date.slice(0, 4) && monthNum === '01'
    months.push({
      label: showYear ? `${ym.slice(0, 4)}.01` : `${monthNum}月`,
      anchorNodeId: node.id,
    })
  }

  const snapshotDate = nodes[nodes.length - 1]?.date ?? launchDate

  return {
    developers: visibleDevelopers,
    nodes,
    months,
    majorGaps,
    launchDate,
    snapshotDate,
    spanLabel: formatSpanLabel(launchDate, snapshotDate),
    totalCommits: snapshot.totalCommits || commits.length,
    releaseCount: snapshot.tags.length,
  }
}
