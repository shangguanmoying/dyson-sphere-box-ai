import type {CSSProperties} from 'vue'
import {BrowserOpenURL} from '../../../wailsjs/runtime/runtime'
import {
  COCREATOR_DIRECTIONS,
  COCREATOR_PROJECT_KINDS,
  COCREATOR_SOCIAL_PLATFORMS,
  isSafeCoCreatorHttpsUrl,
  type CoCreatorAccentTheme,
  type CoCreatorDirection,
  type CoCreatorProjectKind,
  type CoCreatorSocialPlatform,
} from '../../types/cocreator'

// =============== 论坛作者主页展示元数据 ===============
// 说明：供论坛作者主页及定制抽屉共用强调色、认证方向、项目和社交平台文案。
// 边界：不持有业务请求或持久化状态；所有外链跳转必须先经 isSafeCoCreatorHttpsUrl 校验后再调用 BrowserOpenURL。

interface CoCreatorAccentPalette {
  readonly accent: string
  readonly soft: string
  readonly border: string
  readonly hairline: string
  readonly text: string
}

interface CoCreatorAccentDescriptor {
  readonly value: CoCreatorAccentTheme
  readonly label: string
  readonly desc: string
  readonly light: CoCreatorAccentPalette
  readonly dark: CoCreatorAccentPalette
}

export const COCREATOR_ACCENT_DESCRIPTORS: readonly CoCreatorAccentDescriptor[] = [
  {
    value: 'default',
    label: '默认',
    desc: '跟随当前日夜主题',
    light: {
      accent: '#2c2c30',
      soft: 'rgb(28 28 30 / 0.055)',
      border: 'rgb(28 28 30 / 0.22)',
      hairline: 'linear-gradient(90deg, #1c1c1e 0%, #6e6e73 55%, transparent 100%)',
      text: '#1c1c1e',
    },
    dark: {
      accent: '#4cc2ff',
      soft: 'rgb(76 194 255 / 0.11)',
      border: 'rgb(76 194 255 / 0.36)',
      hairline: 'linear-gradient(90deg, #4cc2ff 0%, rgb(76 194 255 / 0.42) 58%, transparent 100%)',
      text: '#7dd4ff',
    },
  },
  {
    value: 'starlight_gold',
    label: '星光金',
    desc: '暖金强调色',
    light: {
      accent: '#a66a12',
      soft: 'rgb(166 106 18 / 0.09)',
      border: 'rgb(166 106 18 / 0.36)',
      hairline: 'linear-gradient(90deg, #b87a1c 0%, #d8a94e 58%, transparent 100%)',
      text: '#7e4e08',
    },
    dark: {
      accent: '#ffc464',
      soft: 'rgb(255 196 100 / 0.12)',
      border: 'rgb(255 196 100 / 0.42)',
      hairline: 'linear-gradient(90deg, #ffc464 0%, #ffdf9a 58%, transparent 100%)',
      text: '#ffd98a',
    },
  },
  {
    value: 'aurora_cyan',
    label: '极光青',
    desc: '青绿强调色',
    light: {
      accent: '#0e8577',
      soft: 'rgb(14 133 119 / 0.085)',
      border: 'rgb(14 133 119 / 0.34)',
      hairline: 'linear-gradient(90deg, #0e8577 0%, #44b5a6 58%, transparent 100%)',
      text: '#0a655a',
    },
    dark: {
      accent: '#3ee0b0',
      soft: 'rgb(62 224 176 / 0.12)',
      border: 'rgb(62 224 176 / 0.4)',
      hairline: 'linear-gradient(90deg, #3ee0b0 0%, #4cc2ff 60%, transparent 100%)',
      text: '#74f0cb',
    },
  },
  {
    value: 'nebula_violet',
    label: '星云紫',
    desc: '紫罗兰强调色',
    light: {
      accent: '#614596',
      soft: 'rgb(97 69 150 / 0.085)',
      border: 'rgb(97 69 150 / 0.34)',
      hairline: 'linear-gradient(90deg, #614596 0%, #987cc9 58%, transparent 100%)',
      text: '#4c3479',
    },
    dark: {
      accent: '#b08cff',
      soft: 'rgb(176 140 255 / 0.13)',
      border: 'rgb(176 140 255 / 0.42)',
      hairline: 'linear-gradient(90deg, #b08cff 0%, #7d96ff 60%, transparent 100%)',
      text: '#cfbaff',
    },
  },
  {
    value: 'amber_flare',
    label: '琥珀橙',
    desc: '暖橙强调色',
    light: {
      accent: '#b35424',
      soft: 'rgb(179 84 36 / 0.085)',
      border: 'rgb(179 84 36 / 0.34)',
      hairline: 'linear-gradient(90deg, #b35424 0%, #db8452 58%, transparent 100%)',
      text: '#8c3e16',
    },
    dark: {
      accent: '#ff8e53',
      soft: 'rgb(255 142 83 / 0.13)',
      border: 'rgb(255 142 83 / 0.42)',
      hairline: 'linear-gradient(90deg, #ff8e53 0%, #ffc15a 60%, transparent 100%)',
      text: '#ffb488',
    },
  },
] as const

const accentMap = new Map<CoCreatorAccentTheme, CoCreatorAccentDescriptor>(
  COCREATOR_ACCENT_DESCRIPTORS.map((item) => [item.value, item]),
)

/** 根据强调色枚举和当前主题返回对应的 CSS 自定义变量，供论坛作者主页名片和精选项目区共用。 */
export function buildCoCreatorAccentStyle(
  theme: CoCreatorAccentTheme | string | undefined,
  isDark: boolean,
): CSSProperties {
  const descriptor = accentMap.get((theme || 'default') as CoCreatorAccentTheme) ?? COCREATOR_ACCENT_DESCRIPTORS[0]
  const palette = isDark ? descriptor.dark : descriptor.light
  return {
    '--cc-accent': palette.accent,
    '--cc-accent-soft': palette.soft,
    '--cc-accent-border': palette.border,
    '--cc-accent-hairline': palette.hairline,
    '--cc-accent-text': palette.text,
  } as CSSProperties
}

// =============== 枚举标签与语义色点 ===============
// 说明：将共创资料字段映射为作者主页及抽屉的展示标签，未知枚举保留原值。

const directionLabelMap = new Map<string, string>(
  COCREATOR_DIRECTIONS.map((item) => [item.value, item.label]),
)

const projectKindLabelMap = new Map<string, string>(
  COCREATOR_PROJECT_KINDS.map((item) => [item.value, item.label]),
)

const socialPlatformLabelMap = new Map<string, string>(
  COCREATOR_SOCIAL_PLATFORMS.map((item) => [item.value, item.label]),
)

export function getDirectionLabel(value: CoCreatorDirection | string): string {
  return directionLabelMap.get(value) ?? value
}

export function getProjectKindLabel(value: CoCreatorProjectKind | string): string {
  return projectKindLabelMap.get(value) ?? value
}

export function getSocialPlatformLabel(value: CoCreatorSocialPlatform | string): string {
  return socialPlatformLabelMap.get(value) ?? value
}

const PROJECT_KIND_DOT_COLORS: Readonly<Record<CoCreatorProjectKind, {light: string; dark: string}>> = {
  mod: {light: '#0e8577', dark: '#3ee0b0'},
  tool: {light: '#2878c4', dark: '#4cc2ff'},
  website: {light: '#614596', dark: '#b08cff'},
  blueprint: {light: '#a66a12', dark: '#ffc464'},
  opensource: {light: '#4a7560', dark: '#5ce0a8'},
  i18n: {light: '#b35424', dark: '#ff8e53'},
  other: {light: '#707072', dark: '#94a3b8'},
}

export function getProjectKindDotColor(kind: CoCreatorProjectKind | string, isDark: boolean): string {
  const entry = PROJECT_KIND_DOT_COLORS[kind as CoCreatorProjectKind] ?? PROJECT_KIND_DOT_COLORS.other
  return isDark ? entry.dark : entry.light
}

// =============== 安全外链打开与域名提取 ===============

/** 仅放行通过协议校验的 HTTPS 外链，防止非安全协议跳转。 */
export function openSafeCoCreatorUrl(raw: string | undefined): boolean {
  if (!isSafeCoCreatorHttpsUrl(raw)) return false
  BrowserOpenURL(raw!)
  return true
}

/** 提取外链主机名用于悬停提示，非法地址回退为空串。 */
export function extractCoCreatorUrlHost(raw?: string): string {
  if (!raw) return ''
  try {
    return new URL(raw).hostname
  } catch {
    return ''
  }
}
