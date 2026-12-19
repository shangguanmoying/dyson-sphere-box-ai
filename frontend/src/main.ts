import { createApp } from 'vue'
import { VueQueryPlugin } from '@tanstack/vue-query'
import App from './App.vue'
import { router } from './router'
import './style.scss'
import './styles/forum-text-style.scss'
import { installDiagnostics } from './pages/services/diagnostics'
import { bootstrapAccountSession, installAccountSessionSync } from './pages/services/account'
import { installWebviewDropGuard } from './pages/services/webview-drop'
import { installNotificationSync } from './composables/useNotifications'
import { queryClient } from './services/query'
import { installInstalledModSync } from './services/installed-mod-repository'
import { installCommunityCacheSync } from './services/community-cache-updates'

// =============== 应用引导 ===============
// 说明：创建 Vue 实例、挂载路由并立即注册会话事件与账号自登录引导；引导内部会等待 Go 后端 startup 完成。
// 边界：账号同步失败不阻塞页面渲染，离线时后台自动退避重试，账号入口仍可手动重试。
const app = createApp(App)
const disposeDiagnostics = installDiagnostics(app)
const disposeDropGuard = installWebviewDropGuard()
const disposeAccountSession = installAccountSessionSync()
const disposeNotifications = installNotificationSync()
const disposeInstalledModSync = installInstalledModSync()
const disposeCommunityCache = installCommunityCacheSync()
app.use(VueQueryPlugin, {queryClient}).use(router).mount('#app')
void bootstrapAccountSession()
if (import.meta.hot) import.meta.hot.dispose(() => {
  disposeDiagnostics()
  disposeDropGuard()
  disposeAccountSession()
  disposeNotifications()
  disposeInstalledModSync()
  disposeCommunityCache()
})
