package announcement

// 文件职责：维护按公告ID直达查询单条当前有效公告及独立手动已读确认绑定。
// 使用：AnnouncementService.GetDetail 与 MarkDetailRead 调用，主要服务社区首页轮播公告直达。
// 边界：不覆盖启动最新弹窗或消息中心历史分页绑定；GET 绝不触发已读回执，过期或失效公告不开放首次确认。
// 逻辑流：1. 校验会话句柄与正整数十进制 ID => 2. 取消上一条直达请求并请求 /clientNotice/getDetail => 3. 严格校验主体、窗口与状态 => 4. 绑定当前详情版本供用户手动确认。

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	systemAPI "DysonSphereBox/apiDefinition/system"
)

// NoticeDetailDTO 是按ID查询单条有效公告的返回结果。
// 职责：向前端传递校验后的账号主体、服务端时间与完整公告条目。
// 使用：社区首页点击公告类型轮播后渲染详情弹窗。
// 边界：Item 与历史条目同构，正文仍需前端清洗。
type NoticeDetailDTO struct {
	// SubjectID 职责：当前已验证账号主体；使用：核对会话归属；边界：十进制正整数串。
	SubjectID string `json:"subjectId"`
	// ServerTime 职责：服务端响应时刻（UTC RFC3339）；使用：前端估算剩余有效期；边界：UTC 时间。
	ServerTime string `json:"serverTime"`
	// Item 职责：当前有效的已发布公告详情；使用：渲染正文与查阅状态；边界：始终非空。
	Item systemAPI.ClientNoticeHistoryEntry `json:"item"`
}

// GetDetail 按正整数十进制字符串 ID 查询单条当前有效公告并建立手动确认绑定。
// 职责：请求 GET /clientNotice/getDetail?id=...、执行协议与有效期校验并更新直达详情绑定。
// 使用：AnnouncementService.GetDetail 调用；遇到 revisionChanged 后前端也会重调此方法刷新版本。
// 边界：已失效/未生效/下线公告返回 announcementUnavailable；不影响启动最新弹窗与历史列表状态。
func GetDetail(ctx context.Context, sessionID, noticeID string) (*NoticeDetailDTO, error) {
	session := sessionByID(sessionID)
	if session == nil {
		return nil, errors.New("公告会话已失效")
	}
	cleanID := strings.TrimSpace(noticeID)
	if !positiveID(cleanID) {
		return nil, fail("invalid", "公告标识无效")
	}
	sequence, detailCtx := beginDetailQuery(sessionID, ctx)
	if detailCtx == nil {
		return nil, errors.New("公告会话已失效")
	}
	requestStartedAt := time.Now()
	query := url.Values{"id": {cleanID}}
	raw, err := requestNotice(detailCtx, session, systemAPI.NoticeDetailAPI, query, nil)
	if err != nil {
		return nil, err
	}
	result, err := validateDetail(raw, session.subject, cleanID)
	if err != nil {
		return nil, err
	}
	validUntil := time.Time{}
	if result.Item.EndsAt != nil {
		end, err := parseUTC(*result.Item.EndsAt)
		if err != nil {
			return nil, err
		}
		now, err := parseUTC(result.ServerTime)
		if err != nil {
			return nil, err
		}
		validUntil = requestStartedAt.Add(end.Sub(now))
		if !time.Now().Before(validUntil) {
			return nil, fail("announcementUnavailable", "公告不存在或已失效")
		}
	}
	if sessionByID(sessionID) == nil || !bindDetailSelection(sessionID, sequence, result.Item.ID, result.Item.Revision, result.Item.Read, validUntil) {
		return nil, fail("stale", "公告查询已被替换")
	}
	return result, nil
}

// MarkDetailRead 提交当前按ID打开公告的手动已查阅回执。
// 职责：核对直达详情版本与有效期后调用 POST /clientNotice/markRead 并同步各通道已读状态。
// 使用：用户在直达公告详情弹窗点击「已查阅」按钮后由 AnnouncementService.MarkDetailRead 调用。
// 边界：已读或已过期条目禁止首次提交；若服务端返回 revisionChanged，错误原样上抛供前端重拉新版本。
func MarkDetailRead(ctx context.Context, sessionID, id string, revision int64) (*MarkReadDTO, error) {
	session := sessionByID(sessionID)
	if session == nil || session.selectedDetail == nil || session.selectedDetail.id != id || session.selectedDetail.revision != revision {
		return nil, errors.New("公告显示句柄与账号或版本不匹配")
	}
	selected := session.selectedDetail
	if selected.read {
		return nil, errors.New("公告已查阅")
	}
	if !selected.validUntil.IsZero() && !time.Now().Before(selected.validUntil) {
		return nil, errors.New("公告已到期，不能首次确认")
	}
	sessions.Lock()
	currentSession := sessions.values[sessionID]
	if currentSession == nil || currentSession.detailSequence != session.detailSequence || currentSession.selectedDetail == nil || currentSession.selectedDetail.id != id || currentSession.selectedDetail.revision != revision {
		sessions.Unlock()
		return nil, errors.New("公告详情选择已变化")
	}
	selectionCtx := currentSession.detailCtx
	sessions.Unlock()
	requestCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	if selectionCtx != nil {
		stop := context.AfterFunc(selectionCtx, cancel)
		defer stop()
	}
	raw, err := requestNotice(requestCtx, session, systemAPI.MarkNoticeReadAPI, nil, systemAPI.ClientNoticeMarkReadRequest{ID: id, Revision: revision})
	if err != nil {
		return nil, err
	}
	current := sessionByID(sessionID)
	if current == nil || current.detailSequence != session.detailSequence || current.selectedDetail == nil || current.selectedDetail.id != id || current.selectedDetail.revision != revision {
		return nil, errors.New("公告会话已失效")
	}
	receipt, err := validateReceipt(raw, session.subject, id, revision)
	if err != nil {
		return nil, err
	}
	if !bindReadReceipt(sessionID, session, receipt, receiptModeDetail) {
		return nil, fail("stale", "公告详情选择已变化")
	}
	return receipt, nil
}

// beginDetailQuery 清除旧直达详情绑定并分配新一轮直达查询代次。
// 职责：取消旧详情请求上下文并撤销旧版本提交权。
// 使用：GetDetail 发起网络请求前调用。
// 边界：不触碰启动最新弹窗与历史分页状态。
func beginDetailQuery(id string, caller context.Context) (uint64, context.Context) {
	sessions.Lock()
	defer sessions.Unlock()
	if session := sessions.values[id]; session != nil {
		if session.detailCancel != nil {
			session.detailCancel()
		}
		session.detailSequence++
		session.selectedDetail = nil
		session.detailCtx, session.detailCancel = context.WithCancel(caller)
		return session.detailSequence, session.detailCtx
	}
	return 0, nil
}

// bindDetailSelection 将校验通过的单条公告版本绑定到当前直达查询代次。
// 职责：仅允许最新代次的成功结果获得手动确认权。
// 使用：GetDetail 协议校验通过后调用。
// 边界：迟到响应无法覆盖较新查询。
func bindDetailSelection(sessionID string, sequence uint64, id string, revision int64, read bool, validUntil time.Time) bool {
	sessions.Lock()
	defer sessions.Unlock()
	session := sessions.values[sessionID]
	if session == nil || session.detailSequence != sequence {
		return false
	}
	session.selectedDetail = &historySelection{
		id:         id,
		revision:   revision,
		read:       read,
		validUntil: validUntil,
	}
	return true
}
