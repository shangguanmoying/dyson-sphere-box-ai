// =============== 应用开发版本判定 ===============
// 说明：统一识别未注入正式版本号的本地开发构建（如 v0.0.0、0.0.0、0.0.0-dev、dev 或空值）。
// 使用：由自动更新首次弹窗等运行期策略调用，避免开发调试时反复打断工作流。
// 边界：只用于客户端行为开关，不改变后端 Release 比较逻辑，也不隐藏标题栏手动更新入口。
const DEV_ZERO_VERSION_PATTERN = /^0\.0\.0(?:[-+].*)?$/
const DEV_TAG_PATTERN = /(?:^|[-+.])dev(?:$|[-+.\d])/

export function isDevAppVersion(version: string | null | undefined): boolean {
  const normalized = (version ?? '').trim().replace(/^v/i, '').toLowerCase()
  if (!normalized) return true
  if (normalized === 'dev' || DEV_TAG_PATTERN.test(normalized)) return true
  return DEV_ZERO_VERSION_PATTERN.test(normalized)
}
