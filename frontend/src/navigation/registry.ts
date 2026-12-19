import type { Component } from 'vue'
import type { RouteLocationNormalizedLoaded } from 'vue-router'
import {
  IconAdjustmentsHorizontal,
  IconFileText,
  IconGitBranch,
  IconHeartHandshake,
  IconHome,
  IconMessage2,
  IconNetwork,
  IconUser,
} from '@tabler/icons-vue'
import CommunityPlanetsIcon from './community-planets-icon.vue'
import FeedbackNebulaIcon from './feedback-nebula-icon.vue'
import {gameNavigationIcons} from './game-icons'

/** 描述可由侧边导航渲染的路由入口。 */
export interface NavigationEntry {
  readonly key: string
  readonly label: string
  readonly to: string
  readonly icon: Component
  /** 需要登录后才能进入；未登录时点击改为提示并打开登录弹窗 */
  readonly requiresAuth?: boolean
}

/** 描述快捷栏中的工作区，以及该工作区的第二层选项。 */
export interface WorkspaceNavigationDefinition {
  readonly key: string
  readonly label: string
  readonly shortLabel: string
  readonly to: string
  readonly icon: Component
  readonly navigation: readonly NavigationEntry[]
  /** 需要登录后才能进入；未登录时点击改为提示并打开登录弹窗 */
  readonly requiresAuth?: boolean
}

/** 全局导航入口由快捷栏渲染，统一使用 Tabler 图标，不混入游戏选项列表。 */
export const globalNavigationEntries: readonly NavigationEntry[] = [
  { key: 'system-about', label: '星纪', to: '/system/about', icon: IconGitBranch },
  { key: 'system-credits', label: '致谢', to: '/system/credits', icon: IconHeartHandshake },
  { key: 'system-log', label: '日志', to: '/system/log', icon: IconFileText },
  { key: 'global-settings', label: '全局设置', to: '/system/settings', icon: IconAdjustmentsHorizontal },
]

/** 工作区注册表统一声明游戏、社区入口及各自的子导航。 */
export const workspaceNavigationRegistry: readonly WorkspaceNavigationDefinition[] = [
  {
    key: 'dyson-sphere-program',
    label: '戴森球计划',
    shortLabel: '戴森球',
    to: '/dysonSphere',
    icon: gameNavigationIcons.planet,
    navigation: [
      { key: 'home', label: '首页', to: '/dysonSphere', icon: gameNavigationIcons.home },
      { key: 'mods', label: '模组', to: '/dysonSphere/mod', icon: gameNavigationIcons.mods },
      { key: 'resources', label: '资源', to: '/dysonSphere/environment', icon: gameNavigationIcons.resources },
      { key: 'factory', label: '量化与蓝图', to: '/dysonSphere/blueprint-generator', icon: gameNavigationIcons.factory },
      { key: 'encyclopedia', label: '图鉴', to: '/dysonSphere/encyclopedia', icon: gameNavigationIcons.encyclopedia },
      { key: 'headless', label: '开服', to: '/dysonSphere/headless', icon: gameNavigationIcons.headless },
      { key: 'settings', label: '游戏设置', to: '/dysonSphere/settings', icon: gameNavigationIcons.settings },
    ],
  },
  {
    key: 'community',
    label: '社区',
    shortLabel: '社区',
    to: '/community',
    icon: CommunityPlanetsIcon,
    requiresAuth: true,
    navigation: [
      { key: 'home', label: '首页', to: '/community', icon: IconHome, requiresAuth: true },
      { key: 'forum', label: '论坛', to: '/community/forum', icon: IconMessage2, requiresAuth: true },
      { key: 'multiplayer', label: '联机', to: '/community/multiplayer', icon: IconNetwork, requiresAuth: true },
      { key: 'feedback', label: '反馈星系', to: '/community/feedback', icon: FeedbackNebulaIcon, requiresAuth: true },
      { key: 'profile', label: '个人', to: '/community/profile', icon: IconUser, requiresAuth: true },
    ],
  },
]

/** 根据实际匹配到的路由查找工作区，供侧栏和路由缓存共用。 */
export function findWorkspace(route: RouteLocationNormalizedLoaded): WorkspaceNavigationDefinition | undefined {
  return workspaceNavigationRegistry.find((workspace) => route.matched.some(({ path }) => (
    path === workspace.to || path.startsWith(`${workspace.to}/`)
  )))
}

/** 返回子导航在侧栏中的位置，未命中入口时返回 -1。 */
export function findWorkspaceNavIndex(workspace: WorkspaceNavigationDefinition, path: string): number {
  return workspace.navigation.findIndex((item) => (
    path === item.to || (item.to !== workspace.to && path.startsWith(`${item.to}/`))
  ))
}
