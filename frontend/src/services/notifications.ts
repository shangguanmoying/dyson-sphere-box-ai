import {GetInbox, GetUnread, MarkAllRead, MarkRead} from '../../wailsjs/go/system/NotificationService'
import type {notification, system} from '../../wailsjs/go/models'
import {adaptInboxEntry, type InboxEntry} from '../utils/notification-inbox-compat'

export type {InboxEntry}
export type InboxPage = Pick<notification.InboxPage, 'page' | 'pageSize' | 'total'> & {list: InboxEntry[]}
export type UnreadCount = system.NotificationUnread

// =============== 收件箱 Wails 桥接 ===============
// 说明：以账号作用域保护查询和标读，投递 ID 在 WebView 中保持字符串。
export function fetchNotificationUnread(key: string): Promise<UnreadCount> {
  return GetUnread(key)
}

export async function fetchNotificationInbox(key: string, page: number): Promise<InboxPage> {
  const result = await GetInbox(key, page, 20)
  return {...result, list: result.list.map(adaptInboxEntry)}
}

export function markNotificationRead(key: string, id: string): Promise<system.NotificationReadResult> {
  return MarkRead(key, id)
}

export function markAllNotificationsRead(key: string): Promise<system.NotificationReadResult> {
  return MarkAllRead(key)
}
