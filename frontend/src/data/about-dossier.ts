import darksklAvatar from '../assets/images/about/darkskl.png'
import lalalaAvatar from '../assets/images/about/lalala.jpg'
import type {
  AboutContactItem,
  AboutCreditGroup,
  AboutDeveloperProfile,
  AboutLinkItem,
} from '../types/about'

// =============== 项目档案基础信息 ===============
// 说明：统一维护星纪页的项目外链、联系方式、开发者档案（含 Gitee 身份别名映射）与致谢名单。
// 使用：由 pages/system/about.vue、utils/about-chronicle.ts 与子组件读取。
// 边界：时间线提交记录不再在此写死，改由 Gitee 主分支打包快照 + 运行期在线同步双层机制驱动；
//       运行期版本号由 useAppVersion 从后端读取。
export const ABOUT_PROJECT_URL = 'https://gitee.com/Dark-Skl/dyson-sphere-box'

export const ABOUT_DISCLAIMER = '本工具仅提供模组安装与工程辅助，模组版权归原作者所有。使用模组可能影响游戏稳定性，请提前备份存档并自行承担风险。'

export const ABOUT_PROJECT_LINKS: readonly AboutLinkItem[] = [
  { label: '项目主页', shortLabel: '主页', url: ABOUT_PROJECT_URL },
  { label: 'Gitee Issues', shortLabel: '反馈', url: `${ABOUT_PROJECT_URL}/issues` },
  { label: '更新日志', shortLabel: '日志', url: `${ABOUT_PROJECT_URL}/releases` },
]

export const ABOUT_CONTACTS: readonly AboutContactItem[] = [
  { label: '微信', value: 'DarkSKL' },
  { label: 'QQ 群', value: '779182569' },
]

// =============== 开发者专属轨道档案 ===============
// 说明：gitAliases 用于将 Gitee 主分支不同邮箱/昵称的提交准确归属到对应开发者轨道；
//       若远端主分支出现未在下方登记的新贡献者，投影器也会自动为其分配新轨道。
// 边界：hidden 为 true 的条目保留资料但不参与轨道与右上角头像群渲染。
export const ABOUT_DEVELOPERS: readonly AboutDeveloperProfile[] = [
  {
    id: 'darkskl',
    code: 'DEV-01',
    name: 'DarkSKL',
    role: '主创 · 架构',
    laneSlot: -1,
    tone: 'cyan',
    avatarPreset: 'lead',
    avatarSrc: darksklAvatar,
    avatarPosition: 'center 20%',
    bio: '主导过多个商业项目落地；负责戴森球盒子整体架构、量化求解与球面蓝图引擎、libp2p 联机传输及本地资源库建设。',
    gitAliases: ['darkskl', 'dark-skl', '18214780622@163.com'],
    tags: [
      {
        key: 'cert-hcip',
        label: '华为认证 HCIP · 数通与云服务',
        tone: 'cert',
        tooltip: '华为认证数通与云服务高级工程师：将扎实的数通协议、云端架构与链路排障功底沉淀为盒子的 libp2p 直连打洞、云中继与全链路网络诊断能力。',
      },
      {
        key: 'eng-fullstack',
        label: '全栈工程师',
        tone: 'engineering',
        tooltip: '主导过多个商业项目从架构设计到上线落地，贯通 Go 后端、桌面客户端与前端工程化全链路。',
      },
      {
        key: 'career-sh-mechatronics',
        label: '上海机电行业 · 软件部主管',
        tone: 'career',
        tooltip: '曾任上海工业机电企业软件部主管：将高可靠工业软件架构、容错设计与异常恢复思维带入盒子的事务级资源库与零破坏自更新机制。',
      },
      {
        key: 'career-hf-ai',
        label: '合肥 AI 行业 · 项目经理',
        tone: 'career',
        tooltip: '曾任合肥 AI 领先新锐企业项目经理：将复杂多模块拆解、跨端协同与敏捷迭代节奏带入戴森球盒子的持续演进与交付体系。',
      },
    ],
  },
  {
    id: 'lalala',
    code: 'DEV-02',
    name: '啦啦啦',
    role: '联合开发者',
    laneSlot: 1,
    tone: 'teal',
    avatarPreset: 'rain',
    avatarSrc: lalalaAvatar,
    avatarPosition: 'center 22%',
    bio: '负责算法协同、离线图鉴与客户端功能共建及多场景验收，同时深耕算法、小程序与鸿蒙应用研发。',
    gitAliases: ['啦啦啦', '南萤', '白雨雨', 'suwwll', '15207217+suwwll@user.noreply.gitee.com'],
    tags: [
      {
        key: 'lalala-algo',
        label: '算法工程师',
        tone: 'engineering',
        tooltip: '参与量化计算与蓝图工作区算法协同及结果多场景验证。',
      },
      {
        key: 'lalala-mini',
        label: '小程序工程师',
        tone: 'engineering',
        tooltip: '多端前端工程化经验，助力客户端界面细节与交互体验打磨。',
      },
      {
        key: 'lalala-harmony',
        label: '鸿蒙工程师',
        tone: 'engineering',
        tooltip: '跨端生态开发经验，共同完善应用自更新与桌面使用体验。',
      },
    ],
  },
  {
    id: 'zhitongdaohe',
    code: 'DEV-03',
    name: '志同道合',
    role: '核心共创',
    laneSlot: 2,
    tone: 'gold',
    avatarPreset: 'prism',
    bio: '提供蓝图三维预览器，并参与模型资源打包及在资源库、蓝图工作台与论坛中的深度集成。',
    gitAliases: ['志同道合', '1700278198@qq.com', 'sharedvalues@foxmail.com'],
    tags: [
      {
        key: 'ztdh-3d',
        label: '蓝图三维预览器',
        tone: 'engineering',
        tooltip: '提供戴森球蓝图三维预览核心引擎，赋能资源库、蓝图工作台与社区帖子内嵌预览体验。',
      },
      {
        key: 'ztdh-model',
        label: '模型资源与增量渲染',
        tone: 'engineering',
        tooltip: '负责三维模型资源服务、增量预览协议适配与预览面板桥接层重构。',
      },
    ],
  },
]

// =============== 致谢频段配置 ===============
// 说明：按「核心共创 / 生态基石 / 模组作者」三组频段维护致谢名单，有公开主页的条目支持外部浏览器直达。
export const ABOUT_CREDIT_GROUPS: readonly AboutCreditGroup[] = [
  {
    key: 'co-create',
    title: '核心共创',
    subtitle: '直接促成工作台能力',
    entries: [
      {
        channel: 'CH-01',
        name: '神不在的黄昏',
        tag: 'B 站 UP',
        role: '蓝图生成器思路',
      },
      {
        channel: 'CH-02',
        name: '志同道合',
        role: '蓝图三维预览器',
      },
    ],
  },
  {
    key: 'ecosystem',
    title: '生态基石',
    subtitle: '开源框架与社区',
    entries: [
      {
        channel: 'CH-03',
        name: 'Thunderstore',
        role: '模组社区与分发',
        url: 'https://thunderstore.io/c/dyson-sphere-program/',
      },
      {
        channel: 'CH-04',
        name: 'Nebula Multiplayer 团队',
        role: '多人联机框架',
        url: 'https://github.com/NebulaModTeam/nebula',
      },
      {
        channel: 'CH-05',
        name: 'BepInEx',
        role: '模组加载框架',
        url: 'https://github.com/BepInEx/BepInEx',
      },
    ],
  },
  {
    key: 'modders',
    title: '模组作者',
    subtitle: '社区长期创作',
    entries: [
      {
        channel: 'CH-06',
        name: 'AssemblerUI、BottleneckUI、DSPCalculator、FactoryLocator、CAAP_N',
        role: '社区模组作者',
      },
    ],
  },
]
