// 职责：协调全站预览阈值与前台渲染席位；使用：工作区及 viewer-panel；边界：后台实例由各自页面保留。
// 自动预览和性能提示共用建筑数量阈值；超过阈值仍允许用户手动打开，不作为蓝图导出限制。
export const BLUEPRINT_PREVIEW_BUILDING_LIMIT = 10000

let releaseCurrent: (() => void) | null = null

export const claimBlueprintPreview = (dispose: () => void): (() => void) => {
  if (releaseCurrent && releaseCurrent !== dispose) releaseCurrent()
  releaseCurrent = dispose
  return () => { if (releaseCurrent === dispose) releaseCurrent = null }
}
