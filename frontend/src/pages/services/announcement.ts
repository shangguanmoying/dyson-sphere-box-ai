import {
  CaptureSession,
  GetDetail,
  GetHistory,
  GetHistoryItem,
  GetLatest,
  MarkDetailRead,
  MarkHistoryRead,
  MarkRead,
} from '../../../wailsjs/go/system/AnnouncementService'
import type {announcement, system} from '../../../wailsjs/go/models'

export type NoticeItem = system.ClientNoticeItem
export type NoticeLatest = announcement.NoticeLatestDTO
export type NoticeReceipt = system.ClientNoticeMarkReadReceipt
export type NoticeHistoryEntry = system.ClientNoticeHistoryEntry
export type NoticeHistory = announcement.NoticeHistoryDTO
export type NoticeDetail = announcement.NoticeDetailDTO

export interface AnnouncementFailureInfo {
  kind: string
  message: string
}

/** 解析 Go 公告层返回的结构化错误，便于前端区分公告失效与版本更新。 */
export function parseAnnouncementFailure(cause: unknown): AnnouncementFailureInfo {
  const raw = cause instanceof Error ? cause.message : String(cause ?? '')
  try {
    const parsed: unknown = JSON.parse(raw)
    if (parsed && typeof parsed === 'object') {
      const record = parsed as {kind?: unknown; message?: unknown}
      if (typeof record.kind === 'string' && typeof record.message === 'string') {
        return {kind: record.kind, message: record.message}
      }
    }
  } catch {
    // 非 JSON 文本原样保留为普通错误消息
  }
  return {kind: 'error', message: raw.trim() || '公告请求失败，请稍后重试'}
}

export const captureAnnouncementSession = (): Promise<string> => CaptureSession()
export const fetchLatestAnnouncement = (sessionID: string): Promise<NoticeLatest> => GetLatest(sessionID)
export const markAnnouncementRead = (sessionID: string, id: string, revision: number): Promise<NoticeReceipt> => MarkRead(sessionID, id, revision)
export const fetchAnnouncementHistory = (sessionID: string, page: number, pageSize: number): Promise<NoticeHistory> => GetHistory(sessionID, page, pageSize)
export const fetchAnnouncementHistoryItem = (sessionID: string, id: string, revision: number): Promise<NoticeHistoryEntry> => GetHistoryItem(sessionID, id, revision)
export const markAnnouncementHistoryRead = (sessionID: string, id: string, revision: number): Promise<NoticeReceipt> => MarkHistoryRead(sessionID, id, revision)
export const fetchAnnouncementDetail = (sessionID: string, id: string): Promise<NoticeDetail> => GetDetail(sessionID, id)
export const markAnnouncementDetailRead = (sessionID: string, id: string, revision: number): Promise<NoticeReceipt> => MarkDetailRead(sessionID, id, revision)
