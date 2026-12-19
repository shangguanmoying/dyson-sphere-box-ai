import 'vue-router'

export type RouteLayout = 'main' | 'blank'

declare module 'vue-router' {
  interface RouteMeta {
    layout?: RouteLayout
    keepAlive?: boolean
    title?: string
    /** 画布密集页面直接切换并淡入，省去退场等待与整页模糊。 */
    pageTransition?: 'fade'
    /** 全幅非滚动场景页：关闭路由容器的滚动条槽位预留，避免最右侧出现未铺满场景的缝隙 */
    fullBleed?: boolean
  }
}
