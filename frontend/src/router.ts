import {createRouter, createWebHashHistory} from 'vue-router'
import {routes} from 'vue-router/auto-routes'

/** 将历史表单地址与轮播预检统一到同一份活动，避免请求已下线的独立表单。 */
export function activityTarget(slug: string) {
  const form = slug === 'co-creator-form'
  return {name: '/community/activity/[slug]' as const, params: {slug: form ? 'co-creator' : slug}, hash: form ? '#apply' : ''}
}

export const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    ...routes,
    {path: '/community/co-creator', redirect: to => ({...activityTarget('co-creator'), query: to.query, hash: to.hash})},
  ],
})

// 旧表单已下线。路由解析时直接进入主活动，避免旧页面挂载或留下多余的返回记录。
router.beforeEach(to => {
  if (to.name === '/community/activity/[slug]' && to.params.slug === 'co-creator-form') {
    return {...activityTarget(to.params.slug), query: to.query}
  }
})
