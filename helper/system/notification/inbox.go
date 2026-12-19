package notification

// 职责：转换站内信分页用于桌面桥接，并执行批量标读未读站内信；使用：通知服务；边界：投递 ID 在 JavaScript 中始终保留十进制字符串。

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"

	systemAPI "DysonSphereBox/apiDefinition/system"
)

const (
	// markAllPageSize 与服务端桌面收件箱单页上限保持一致，减少批量标读往返次数。
	markAllPageSize = 100
	// markAllMaxBatches 防止服务端返回异常分页时陷入无限循环，单次最多处理 5000 条未读。
	markAllMaxBatches = 50
)

// InboxDetail 职责：提供面向桌面端的结构化站内信明细；使用：站内信手风琴展开详情；边界：全部字段为空时不输出，防止界面渲染空结构区。
type InboxDetail struct {
	// Action 职责：稳定业务动作枚举；使用：前端驱动状态图标、色系与标签；边界：未知值回退默认样式。
	Action string `json:"action,omitempty"`
	// ActorName 职责：操作人或审核人昵称快照；使用：元信息行展示；边界：空字符串时不渲染该行。
	ActorName string `json:"actorName,omitempty"`
	// ActorAvatar 职责：操作人或审核人头像地址；使用：落款头像渲染；边界：前端经统一安全头像解析器加载并在缺失或失败时回退默认头像。
	ActorAvatar string `json:"actorAvatar,omitempty"`
	// Reason 职责：收件人可见的说明或原因；使用：元信息说明块展示；边界：保留内部换行，首尾空白已裁剪。
	Reason string `json:"reason,omitempty"`
	// ExpiresAt 职责：限时处置截止时间；使用：限时禁言等场景；边界：RFC3339 字符串，空值不渲染。
	ExpiresAt string `json:"expiresAt,omitempty"`
	// Permanent 职责：永久生效标记；使用：永久禁言等场景；边界：仅永久场景为 true。
	Permanent bool `json:"permanent,omitempty"`
	// TargetTitle 职责：关联对象标题；使用：关联帖子或头衔展示；边界：空值不渲染。
	TargetTitle string `json:"targetTitle,omitempty"`
}

// InboxEntry 职责：提供无精度损失的投递数据；使用：消息列表和标读；边界：业务 ID 保持服务端字符串格式，结构化字段缺省时回退纯文本 body。
type InboxEntry struct {
	// ID 职责：投递记录 ID；使用：标读；边界：不要转换为 JS 数值。
	ID string `json:"ID"`
	// Title 职责：标题；使用：列表；边界：纯文本。
	Title string `json:"title"`
	// Body 职责：完整正文；使用：旧数据与未覆盖模板兜底展示；边界：纯文本。
	Body string `json:"body"`
	// Summary 职责：精简主文案；使用：已覆盖模板的折叠摘要与展开主文；边界：空值时前端回退 body。
	Summary string `json:"summary,omitempty"`
	// TemplateCode 职责：服务端模板编码；使用：精确识别通知类型、标签与语义图标；边界：未知编码回退 bizType。
	TemplateCode string `json:"templateCode,omitempty"`
	// BizType 职责：业务类别；使用：跳转分发；边界：未知类型可阅读。
	BizType string `json:"bizType"`
	// BizID 职责：业务对象 ID；使用：跳转参数；边界：不能用于标读。
	BizID string `json:"bizID"`
	// Detail 职责：结构化详情投影；使用：展开态操作人、原因等分层展示；边界：无结构化信息时为 nil。
	Detail *InboxDetail `json:"detail,omitempty"`
	// ReadAt 职责：已读时间；使用：标记未读；边界：未读为空。
	ReadAt string `json:"readAt"`
	// RecalledAt 职责：撤回时间；使用：屏蔽跳转及标读；边界：未撤回为空。
	RecalledAt string `json:"recalledAt"`
	// CreatedAt 职责：投递时间；使用：列表显示；边界：保留服务端格式。
	CreatedAt string `json:"createdAt"`
}

// InboxPage 职责：提供桌面收件箱分页；使用：Wails 结果；边界：总数以服务端为准。
type InboxPage struct {
	// Page 职责：页码；使用：分页；边界：从 1 起。
	Page int `json:"page"`
	// PageSize 职责：每页条数；使用：计算页数；边界：使用远端实际值。
	PageSize int `json:"pageSize"`
	// Total 职责：总条数；使用：分页；边界：可能随消息撤回变化。
	Total int64 `json:"total"`
	// List 职责：当页条目；使用：列表渲染；边界：空页为空数组。
	List []InboxEntry `json:"list"`
}

// toInboxDetail 职责：清洗并转换远端结构化明细；使用：ToInboxPage 构建桌面条目；边界：所有有效字段均为空时返回 nil，避免向前端传递空对象。
func toInboxDetail(detail *systemAPI.NotificationDetail) *InboxDetail {
	if detail == nil {
		return nil
	}
	projected := &InboxDetail{
		Action:      strings.TrimSpace(detail.Action),
		ActorName:   strings.TrimSpace(detail.ActorName),
		ActorAvatar: strings.TrimSpace(detail.ActorAvatar),
		Reason:      strings.TrimSpace(detail.Reason),
		ExpiresAt:   strings.TrimSpace(detail.ExpiresAt),
		Permanent:   detail.Permanent,
		TargetTitle: strings.TrimSpace(detail.TargetTitle),
	}
	if projected.Action == "" && projected.ActorName == "" && projected.ActorAvatar == "" && projected.Reason == "" && projected.ExpiresAt == "" && !projected.Permanent && projected.TargetTitle == "" {
		return nil
	}
	return projected
}

// ToInboxPage 职责：转换契约数据；使用：服务出参；边界：在 Go 侧将整数 ID 转为字符串，并保留结构化明细与模板编码。
func ToInboxPage(page systemAPI.NotificationPage) InboxPage {
	entries := make([]InboxEntry, 0, len(page.List))
	for _, entry := range page.List {
		entries = append(entries, InboxEntry{
			ID:           strconv.FormatUint(entry.ID, 10),
			Title:        entry.Title,
			Body:         entry.Body,
			Summary:      strings.TrimSpace(entry.Summary),
			TemplateCode: strings.TrimSpace(entry.TemplateCode),
			BizType:      entry.BizType,
			BizID:        entry.BizID,
			Detail:       toInboxDetail(entry.Detail),
			ReadAt:       entry.ReadAt,
			RecalledAt:   entry.RecalledAt,
			CreatedAt:    entry.CreatedAt,
		})
	}
	return InboxPage{Page: page.Page, PageSize: page.PageSize, Total: page.Total, List: entries}
}

// MarkAllUnread 职责：分批查询并确认当前账号全部桌面可见未读站内信；使用：通知服务一键已读入口；边界：受单次批次上限保护，仅提交未撤回且未读的投递 ID，出现重复或零进展时立即结束。
// 逻辑流：1. 按 unread=true 拉取当前首页未读投递 => 2. 过滤已撤回与已提交 ID 后批量调用 markRead => 3. 累计影响行数并在清空或无进展时返回。
func MarkAllUnread(ctx context.Context, sessionKey string) (systemAPI.NotificationReadResult, error) {
	seen := make(map[uint64]struct{})
	var totalAffected int64
	for batch := 0; batch < markAllMaxBatches; batch++ {
		if err := ctx.Err(); err != nil {
			return systemAPI.NotificationReadResult{Affected: totalAffected}, err
		}
		query := url.Values{
			"page":     {"1"},
			"pageSize": {strconv.Itoa(markAllPageSize)},
			"unread":   {"true"},
		}
		page, err := Request[systemAPI.NotificationPage](ctx, sessionKey, systemAPI.NotificationInboxAPI, query, nil)
		if err != nil {
			return systemAPI.NotificationReadResult{Affected: totalAffected}, err
		}
		if page.Page < 1 || page.PageSize < 1 || page.Total < 0 {
			return systemAPI.NotificationReadResult{Affected: totalAffected}, errors.New("消息分页响应无效")
		}
		ids := make([]uint64, 0, len(page.List))
		for _, entry := range page.List {
			if entry.ID == 0 || entry.ReadAt != "" || entry.RecalledAt != "" {
				continue
			}
			if _, exists := seen[entry.ID]; exists {
				continue
			}
			seen[entry.ID] = struct{}{}
			ids = append(ids, entry.ID)
		}
		if len(ids) == 0 {
			break
		}
		result, err := Request[systemAPI.NotificationReadResult](ctx, sessionKey, systemAPI.NotificationReadAPI, nil, &systemAPI.NotificationReadRequest{IDs: ids})
		if err != nil {
			return systemAPI.NotificationReadResult{Affected: totalAffected}, err
		}
		totalAffected += result.Affected
		if result.Affected == 0 || page.Total <= int64(len(page.List)) || len(page.List) < page.PageSize {
			break
		}
	}
	return systemAPI.NotificationReadResult{Affected: totalAffected}, nil
}
