import {effectScope, onScopeDispose, watch} from 'vue'
import {accountSessionKey} from '../../pages/services/account'
import {onCommunityCacheUpdate} from '../../services/community-cache-updates'
import {forumRepository} from '../../services/forum-repository'

// =============== 社区头衔动态样式表控制器 ===============
// 说明：按当前已验证账号会话向客户端 Go 层拉取服务端受控编译后的头衔自定义 CSS，并以单一 <style> 节点热注入页面。
// 边界：前端绝不直连应用服务器；切号/注销或连接旧版服务端时静默清空样式节点，不阻塞论坛与社区首页正常渲染。

const STYLE_ELEMENT_ID = 'ds-forum-custom-title-styles'

const stylesheetScope = effectScope(true)
let installed = false

function applyStylesheetToDocument(css: string): void {
  if (typeof document === 'undefined') return
  const trimmed = css.trim()
  let el = document.getElementById(STYLE_ELEMENT_ID) as HTMLStyleElement | null
  if (!trimmed) {
    if (el) el.remove()
    return
  }
  if (!el) {
    el = document.createElement('style')
    el.id = STYLE_ELEMENT_ID
    el.setAttribute('data-source', 'dsbox-forum-titles')
    document.head.appendChild(el)
  }
  if (el.textContent !== trimmed) {
    el.textContent = trimmed
  }
}

async function syncForumTitleStylesheet(force = false): Promise<void> {
  if (!accountSessionKey.value) return
  try {
    await forumRepository.titleStyles.load(true, force)
  } catch {
    // 旧服务端或网络异常时保留当前会话已加载的头衔样式。
  }
}

/** 社区首次访问时订阅共享样式表，在整应用生命周期内维护一个样式节点。 */
export function useForumTitleStylesheet() {
  if (!installed) {
    installed = true
    stylesheetScope.run(() => {
      onScopeDispose(onCommunityCacheUpdate(({api}) => {
        if (api === 'forum.titleStylesheet') void forumRepository.titleStyles.sync(true, {snapshotOnly: true}).catch(() => undefined)
      }))
      const stylesheet = forumRepository.titleStyles.use(() => true)
      watch(accountSessionKey, () => applyStylesheetToDocument(''), {flush: 'sync'})
      watch(stylesheet.data, (data) => applyStylesheetToDocument(data?.css ?? ''), {immediate: true})
    })
  }
  return {syncForumTitleStylesheet}
}

if (import.meta.hot) import.meta.hot.dispose(() => {
  stylesheetScope.stop()
  applyStylesheetToDocument('')
})
