package sponsor

// 文件职责：封装独立致谢页的公开赞助名单分页读取与本人展示设置读写辅助逻辑。
// 使用：由 service/sponsor/SponsorService 编排调用。
// 边界：不持有账号凭据或持久化状态；负责分页参数校验、展示模式与文本码点预检以及空切片归一化。
// 逻辑流：1. 校验分页或展示设置入参 => 2. 构造查询串或最小 JSON 替换载荷 => 3. 通过 DoJSON 访问 /open/sponsor/acknowledgments 或 /client/sponsor/acknowledgment => 4. 归一化切片与状态后返回。

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	api "DysonSphereBox/apiDefinition/sponsor"
	"DysonSphereBox/core/request"
)

// 赞助致谢页参数约束常量组。
// 职责：与服务端契约同步分页上限与公开署名/星际寄语的 Unicode 码点上限。
// 使用：FetchAcknowledgments 与 UpdateMyAcknowledgment 入参预检时引用。
// 边界：仅做前端体验友好的前置校验，服务端仍执行完整合规与隐私文本核验。
const (
	// maxAcknowledgmentsPageSize 约束致谢名单每页人数上限为 100。
	maxAcknowledgmentsPageSize = 100
	// maxDisplayNameRunes 约束公开署名最多 24 个 Unicode 码点。
	maxDisplayNameRunes = 24
	// maxTributeMessageRunes 约束星际寄语最多 80 个 Unicode 码点。
	maxTributeMessageRunes = 80
)

// updateAcknowledgmentWirePayload 描述发往服务端 PUT /client/sponsor/acknowledgment 的请求体。
// 职责：严格只包含 visibility、displayName、message 三个协议字段，非署名模式省略旧文本。
// 使用：UpdateMyAcknowledgment 构造完整替换载荷时使用。
// 边界：不携带 SessionKey 或额外未知字段。
type updateAcknowledgmentWirePayload struct {
	// Visibility 职责：目标展示模式（hidden/named/anonymous）；使用：必填协议字段；边界：枚举值。
	Visibility string `json:"visibility"`
	// DisplayName 职责：署名模式下的公开署名；使用：仅在 named 模式且非空时发送；边界：留空时由服务端取当前盒子昵称快照。
	DisplayName string `json:"displayName,omitempty"`
	// Message 职责：署名模式下的星际寄语；使用：仅在 named 模式且非空时发送；边界：无寄语资格时不可发送非空值。
	Message string `json:"message,omitempty"`
}

// FetchAcknowledgments 匿名分页查询公开赞助致谢名单。
// 职责：校验分页参数、请求 GET /open/sponsor/acknowledgments 并归一化分区与成员切片。
// 使用：SponsorService.Acknowledgments 调用。
// 边界：不要求登录；每页人数不超过 100，返回结果保证 List 及每个分区的 Sponsors 均非 nil。
func FetchAcknowledgments(ctx context.Context, input api.AcknowledgmentsRequest) (api.AcknowledgmentsResult, error) {
	if input.Page < 0 || input.PageSize < 0 || input.PageSize > maxAcknowledgmentsPageSize {
		return api.AcknowledgmentsResult{}, failure("invalidInput", "致谢名单分页参数无效")
	}

	query := url.Values{}
	if input.Page > 0 {
		query.Set("page", strconv.FormatInt(input.Page, 10))
	}
	if input.PageSize > 0 {
		query.Set("pageSize", strconv.FormatInt(input.PageSize, 10))
	}

	result, err := DoJSON[api.AcknowledgmentsResult](ctx, api.AcknowledgmentsAPI, request.Input{
		Query: query,
	})
	if err != nil {
		return api.AcknowledgmentsResult{}, err
	}
	return normalizeAcknowledgments(result), nil
}

// FetchMyAcknowledgment 读取当前已验证账号的致谢上榜资格与个人展示设置。
// 职责：请求 GET /client/sponsor/acknowledgment 并归一化展示意愿默认值。
// 使用：SponsorService.GetMyAcknowledgment 调用。
// 边界：普通非赞助账号亦可调用并返回 Eligible=false、Visibility=hidden。
func FetchMyAcknowledgment(ctx context.Context, input api.MyAcknowledgmentRequest) (api.MyAcknowledgmentResult, error) {
	result, err := DoJSON[api.MyAcknowledgmentResult](ctx, api.MyAcknowledgmentAPI, request.Input{
		SessionKey: input.SessionKey,
	})
	if err != nil {
		return api.MyAcknowledgmentResult{}, err
	}
	return normalizeMyAcknowledgment(result), nil
}

// UpdateMyAcknowledgment 完整替换当前已验证账号的致谢展示模式、公开署名与星际寄语。
// 职责：校验枚举值、单行与码点长度后请求 PUT /client/sponsor/acknowledgment。
// 使用：SponsorService.UpdateMyAcknowledgment 调用。
// 边界：hidden 与 anonymous 模式只发送 visibility；named 模式裁剪首尾空白并保留用户确认的完整字段。
func UpdateMyAcknowledgment(ctx context.Context, input api.UpdateMyAcknowledgmentRequest) (api.MyAcknowledgmentResult, error) {
	visibility := strings.TrimSpace(input.Visibility)
	if visibility != "hidden" && visibility != "named" && visibility != "anonymous" {
		return api.MyAcknowledgmentResult{}, failure("invalidInput", "请选择有效的致谢展示方式")
	}

	payload := updateAcknowledgmentWirePayload{
		Visibility: visibility,
	}
	if visibility == "named" {
		displayName := strings.TrimSpace(input.DisplayName)
		message := strings.TrimSpace(input.Message)
		if strings.ContainsAny(displayName, "\r\n") {
			return api.MyAcknowledgmentResult{}, failure("invalidText", "公开署名仅支持单行纯文本")
		}
		if utf8.RuneCountInString(displayName) > maxDisplayNameRunes {
			return api.MyAcknowledgmentResult{}, failure("invalidText", "公开署名最多 24 个字符")
		}
		if strings.ContainsAny(message, "\r\n") {
			return api.MyAcknowledgmentResult{}, failure("invalidText", "星际寄语仅支持单行纯文本")
		}
		if utf8.RuneCountInString(message) > maxTributeMessageRunes {
			return api.MyAcknowledgmentResult{}, failure("invalidText", "星际寄语最多 80 个字符")
		}
		payload.DisplayName = displayName
		payload.Message = message
	}

	result, err := DoJSON[api.MyAcknowledgmentResult](ctx, api.UpdateMyAcknowledgmentAPI, request.Input{
		SessionKey: input.SessionKey,
		Payload:    payload,
	})
	if err != nil {
		return api.MyAcknowledgmentResult{}, err
	}
	return normalizeMyAcknowledgment(result), nil
}

// normalizeAcknowledgments 归一化公开致谢分页结果中的切片字段。
// 职责：确保 List 及各档位分区的 Sponsors 均为非 nil 切片。
// 使用：FetchAcknowledgments 返回结果前调用。
// 边界：保持服务端返回的档位排序、人数统计与纯文本内容不变。
func normalizeAcknowledgments(result api.AcknowledgmentsResult) api.AcknowledgmentsResult {
	if result.List == nil {
		result.List = []api.AcknowledgmentTierGroup{}
	}
	for index := range result.List {
		if result.List[index].Sponsors == nil {
			result.List[index].Sponsors = []api.AcknowledgmentSponsor{}
			continue
		}
		for sIdx := range result.List[index].Sponsors {
			if result.List[index].Sponsors[sIdx].Anonymous {
				result.List[index].Sponsors[sIdx].Avatar = ""
				result.List[index].Sponsors[sIdx].Message = ""
			} else {
				result.List[index].Sponsors[sIdx].Avatar = strings.TrimSpace(result.List[index].Sponsors[sIdx].Avatar)
			}
		}
	}
	return result
}

// normalizeMyAcknowledgment 归一化本人致谢设置的可见性枚举值。
// 职责：异常空值回退为 hidden，避免前端状态机出现未知枚举。
// 使用：FetchMyAcknowledgment 与 UpdateMyAcknowledgment 返回前调用。
// 边界：不篡改服务端返回的资格标志与文本内容。
func normalizeMyAcknowledgment(result api.MyAcknowledgmentResult) api.MyAcknowledgmentResult {
	switch result.Visibility {
	case "hidden", "named", "anonymous":
	default:
		result.Visibility = "hidden"
	}
	return result
}
