package community

// 文件职责：声明玩家活动详情的请求路径、传输字段和 HTTP 策略。
// 使用：社区 helper 通过盒子服务器请求目录发起活动详情查询。
// 边界：仅包含面向玩家的可渲染字段，活动可见性和内容编译由服务器裁定。

import (
	"net/http"
	"time"

	api "DysonSphereBox/apiDefinition"
)

// PathClientActivity 职责：定位玩家活动详情；使用：GET；边界：Slug 必须符合活动标识契约。
const PathClientActivity = "/client/activities/{{Slug}}"

// ActivityActionID 标识活动操作成功后的视图失效来源，不包含任何报名字段。
const ActivityActionID = "community.activityAction"

// ActivityPath 职责：绑定活动详情的路径占位符；使用：请求适配器；边界：不承载查询参数。
type ActivityPath struct {
	Slug string // 3 至 64 位小写活动标识。
}

// ActivityPageDTO 职责：承载玩家可访问的活动详情；使用：服务端解码及 Wails 桥接；边界：时间字段可空。
type ActivityPageDTO struct {
	ID              uint           `json:"id"`              // 活动唯一标识。
	Slug            string         `json:"slug"`            // 对外活动标识。
	Title           string         `json:"title"`           // 活动主标题。
	Subtitle        string         `json:"subtitle"`        // 活动副标题。
	Badge           string         `json:"badge"`           // 展示徽标文案。
	CoverImageURL   string         `json:"coverImageUrl"`   // 可选封面地址。
	Status          string         `json:"status"`          // 后台配置的活动状态。
	EffectiveStatus string         `json:"effectiveStatus"` // 根据排期计算的展示状态。
	PublicVisible   bool           `json:"publicVisible"`   // 是否允许官网展示。
	StartsAt        *string        `json:"startsAt"`        // UTC RFC3339 开始时间。
	EndsAt          *string        `json:"endsAt"`          // UTC RFC3339 结束时间。
	PublishedAt     *string        `json:"publishedAt"`     // UTC RFC3339 发布时间。
	SanitizedHTML   string         `json:"sanitizedHtml"`   // 服务端白名单净化后的正文。
	CompiledCSS     string         `json:"compiledCss"`     // 服务端编译的活动作用域 CSS。
	StyleVersion    string         `json:"styleVersion"`    // 编译样式的内容版本。
	Meta            map[string]any `json:"meta"`            // 服务端提供的活动视图。
}

// ActivityDetailAPI 职责：声明已验证会话的活动详情请求；使用：查阅活动或核验轮播目标；边界：每次查询复核可见性，并读取错误外壳区分下线与旧版路由。
var ActivityDetailAPI = &api.ApiDesc{
	ID:          "community.activityDetail",
	Description: "查询社区活动详情",
	URL:         PathClientActivity,
	Method:      http.MethodGet,
	Auth:        api.AuthVerified,
	Sensitive:   true,
	Timeout:     8 * time.Second,
	Envelope:    api.EnvelopePolicy{RequireMessage: true, ObjectData: true, RenewOnHTTPError: true},
}

// ActivityActionRequest 仅包含活动操作协议允许的四项数据，认证与路径由适配器单独设置。
type ActivityActionRequest struct {
	Revision  string         `json:"revision"`
	ActionID  string         `json:"actionId"`
	RequestID string         `json:"requestId"`
	Values    map[string]any `json:"values"`
}

// ActivityActionResult 将服务端重新裁决的完整视图与本次操作反馈一并交付。
type ActivityActionResult struct {
	Page    ActivityPageDTO `json:"page"`
	Message string          `json:"message"`
}

// ActivityActionAPI 通过已验证会话提交单次操作；不合并请求、不记录请求体、不保存响应快照。
var ActivityActionAPI = &api.ApiDesc{
	ID: ActivityActionID, Description: "提交社区活动操作", URL: PathClientActivity + "/actions",
	Method: http.MethodPost, Auth: api.AuthVerified, Sensitive: true, Timeout: 8 * time.Second,
	RequestLimit: 32 << 10, AfterMiddleware: []api.MiddlewareID{InvalidateRelatedViews},
	Envelope: api.EnvelopePolicy{RequireMessage: true, ObjectData: true, RenewOnHTTPError: true, BusinessHint: true},
}
