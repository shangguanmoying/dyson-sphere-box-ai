// =============== 论坛治理时间文案 ===============
// 说明：禁言提示条与治理弹窗共用截止时间文案，治理记录使用相同的本地日期时间格式。

// 说明：忽略无效日期及服务端零值时间，避免在治理记录中展示无意义的日期。
export function formatGovernanceDateTime(raw?: string): string {
  if (!raw) return ''
  const date = new Date(raw)
  if (Number.isNaN(date.getTime()) || date.getFullYear() <= 1) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

// 说明：按永久禁言、有效截止时间或缺失时间生成禁言时效文案。
export function formatMuteDeadline(permanent?: boolean, expiresAt?: string): string {
  if (permanent) return '永久禁言'
  const formatted = formatGovernanceDateTime(expiresAt)
  return formatted ? `至 ${formatted}` : '限时禁言中'
}
