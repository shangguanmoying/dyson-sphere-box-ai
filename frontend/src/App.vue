<script lang="ts" setup>
import { darkTheme, type GlobalThemeOverrides } from 'naive-ui'
import { computed, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import PageTransition from './components/layout/page-transition.vue'
import ForumDeepLinkListener from './components/forum/forum-deep-link-listener.vue'
import RoutePageFrame from './components/layout/route-page-frame.vue'
import BlankLayout from './layouts/BlankLayout.vue'
import MainLayout from './layouts/MainLayout.vue'
import { usePageAnimations } from './composables/usePageAnimations'
import { useThemeMode } from './composables/useThemeMode'
import { findWorkspace } from './navigation/registry'

const route = useRoute()
const { isDarkMode, loadThemeMode } = useThemeMode()
const { pageAnimationsEnabled, loadPageAnimations } = usePageAnimations()

const layouts = {
  main: MainLayout,
  blank: BlankLayout,
}

const layoutComponent = computed(() => layouts[route.meta.layout || 'main'])
const naiveTheme = computed(() => (isDarkMode.value ? darkTheme : null))
// =============== 主题组件映射 ===============
// 说明：让 Naive UI 控件跟随全局色彩（日间白灰黑无彩色、夜间深邃黑加炫蓝），色值需与 style.scss 中的 --ds-* Token 保持同步。
const naiveThemeOverrides = computed<GlobalThemeOverrides>(() => {
  const dark = isDarkMode.value
  const brand = dark ? '#4cc2ff' : '#1c1c1e'
  const brandHover = dark ? '#7dd4ff' : '#3a3a3d'
  const brandPressed = dark ? '#2a9be6' : '#000000'
  const brandContrast = dark ? '#03101f' : '#f5f5f5'
  const textPrimary = dark ? '#eceef8' : '#18181a'
  const textSecondary = dark ? 'rgb(214 216 236 / 0.76)' : 'rgb(24 24 26 / 0.74)'
  const textMuted = dark ? 'rgb(170 172 200 / 0.6)' : '#707072'
  const border = dark ? 'rgb(140 170 230 / 0.15)' : 'rgb(0 0 0 / 0.13)'
  const surface = dark ? '#0a0f1a' : '#f3f3f3'
  const surfaceRaised = dark ? '#0f1624' : '#f8f8f8'
  const page = dark ? '#03060d' : '#ebebeb'
  const input = dark ? '#060a13' : '#f8f8f8'

  return {
    common: {
      primaryColor: brand,
      primaryColorHover: brandHover,
      primaryColorPressed: brandPressed,
      primaryColorSuppl: brand,
      successColor: dark ? '#3ee0b0' : '#4a7560',
      infoColor: dark ? '#6aa8ff' : '#5a5a5e',
      warningColor: dark ? '#ffc15a' : '#94682a',
      errorColor: dark ? '#ff6b7f' : '#a8434a',
      bodyColor: page,
      cardColor: surface,
      modalColor: surfaceRaised,
      popoverColor: surfaceRaised,
      tableColor: surface,
      baseColor: page,
      borderColor: border,
      dividerColor: dark ? 'rgb(140 170 230 / 0.09)' : 'rgb(0 0 0 / 0.07)',
      textColorBase: textPrimary,
      textColor1: textPrimary,
      textColor2: textSecondary,
      textColor3: textMuted,
      placeholderColor: dark ? 'rgb(170 172 200 / 0.4)' : 'rgb(24 24 26 / 0.4)',
      inputColor: input,
      inputColorDisabled: surface,
      hoverColor: dark ? 'rgb(190 190 255 / 0.06)' : 'rgb(0 0 0 / 0.045)',
      fontFamily: "'Source Han Sans SC', 'Microsoft YaHei', 'PingFang SC', sans-serif",
      fontFamilyMono: "'JetBrains Mono', ui-monospace, 'Source Han Sans SC', 'Microsoft YaHei', monospace",
    },
    Button: {
      borderRadiusMedium: '4px',
      borderRadiusSmall: '4px',
      textColorPrimary: brandContrast,
      textColorHoverPrimary: brandContrast,
      textColorPressedPrimary: brandContrast,
      textColorFocusPrimary: brandContrast,
      colorPrimary: brand,
      colorHoverPrimary: brandHover,
      colorPressedPrimary: brandPressed,
      borderPrimary: `1px solid ${brand}`,
      borderHoverPrimary: `1px solid ${brandHover}`,
      borderPressedPrimary: `1px solid ${brandPressed}`,
    },
    Card: {
      borderRadius: '4px',
      color: surface,
      borderColor: border,
      titleTextColor: textPrimary,
      textColor: textSecondary,
    },
    Input: {
      borderRadius: '4px',
      color: input,
      colorFocus: input,
      border: `1px solid ${border}`,
      borderHover: `1px solid ${dark ? 'rgb(76 194 255 / 0.45)' : 'rgb(0 0 0 / 0.36)'}`,
      borderFocus: `1px solid ${brand}`,
      boxShadowFocus: `0 0 0 2px ${dark ? 'rgb(76 194 255 / 0.28)' : 'rgb(0 0 0 / 0.12)'}`,
      textColor: textPrimary,
      placeholderColor: textMuted,
    },
    Dialog: {
      borderRadius: '4px',
      color: surfaceRaised,
      titleTextColor: textPrimary,
      textColor: textSecondary,
    },
  }
})

onMounted(() => {
  void loadThemeMode()
  void loadPageAnimations()
})
</script>

<template>
  <n-config-provider
    :theme="naiveTheme"
    :theme-overrides="naiveThemeOverrides"
    :class="{ 'ds-page-animations-off': !pageAnimationsEnabled }"
  >
    <n-message-provider>
      <ForumDeepLinkListener />
      <n-dialog-provider>
      <component :is="layoutComponent">
        <!-- ~ 路由页面渲染 -->
        <!-- * 说明：默认先出后进，画布密集页面直接切换并短暂淡入。 -->
        <!-- * 交互：正文在固定的可视区内过渡，各页面拥有自己的滚动容器。 -->
        <!-- * 依赖：使用 RouterView 插槽中的路由决定缓存身份。 -->
        <!-- * 边界：工作区子页面按 path 各保留一个实例，其他页面沿用 meta.keepAlive 和 fullPath。 -->
        <RouterView v-slot="{ Component, route }">
          <div class="app-route-viewport">
            <PageTransition :fade-only="route.meta.pageTransition === 'fade'">
              <KeepAlive include="RoutePageFrame">
                <component
                  :is="findWorkspace(route) || route.meta.keepAlive === true ? RoutePageFrame : 'div'"
                  v-if="Component"
                  :key="findWorkspace(route) ? route.path : route.fullPath"
                  class="app-route-page"
                >
                  <div class="app-route-scroll" :class="{ 'is-full-bleed': route.meta.fullBleed }">
                    <component :is="Component" />
                  </div>
                </component>
              </KeepAlive>
            </PageTransition>
          </div>
        </RouterView>
      </component>
      </n-dialog-provider>
    </n-message-provider>
  </n-config-provider>
</template>

<style scoped lang="scss">
.app-route-viewport {
  position: relative;
  height: 100%;
  overflow: clip;
}

.app-route-page {
  position: relative;
  min-width: 0;
  height: 100%;
}

.app-route-scroll {
  position: relative;
  height: 100%;
  overflow: auto;
  scrollbar-gutter: stable;
}

// 全幅场景页由页面自身锁定可视区，不预留滚动条槽位，确保画布铺满至最右侧边缘。
.app-route-scroll.is-full-bleed {
  overflow: clip;
  scrollbar-gutter: auto;
}
</style>
