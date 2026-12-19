package forum

// 文件职责：处理论坛成长中心和头衔样式表的读取、佩戴请求载荷和响应切片规范化。
// 使用：由论坛 Wails 服务在展示头衔、加载成长中心或更新佩戴状态时调用。
// 边界：复用统一请求、鉴权和缓存策略，头衔解锁条件由服务端判定。

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	api "DysonSphereBox/apiDefinition/forum"
	"DysonSphereBox/core/request"
)

// QueryMyTitles 读取当前账号的完整头衔与成长中心。
// 职责：向论坛读取策略绑定当前会话与强制刷新选项。
// 使用：ForumService.MyTitles 在进入或刷新成长中心时调用。
// 边界：Force 跳过进程内快照，旧服务端的 HTTP 404 按统一规则映射为 unsupported。
func QueryMyTitles(ctx context.Context, input api.SessionRequest) (api.MyTitleCenter, error) {
	return DoJSON[api.MyTitleCenter](ctx, api.MyTitlesAPI, request.Input{SessionKey: input.SessionKey, Force: input.Force, SnapshotOnly: input.SnapshotOnly})
}

// QueryTitleStylesheet 读取服务端编译的头衔自定义样式表及内容版本。
// 职责：将会话与强制刷新选项传给样式表查询策略。
// 使用：ForumService.TitleStylesheet 在论坛界面加载或刷新头衔样式时调用。
// 边界：统一请求层处理鉴权和缓存，将旧服务端的 HTTP 404 映射为 unsupported。
// 逻辑流：1. 核验会话 => 2. 读取快照或按刷新选项请求服务端 => 3. 返回样式表或统一论坛错误。
func QueryTitleStylesheet(ctx context.Context, input api.SessionRequest) (api.TitleStylesheet, error) {
	return DoJSON[api.TitleStylesheet](ctx, api.TitleStylesheetAPI, request.Input{SessionKey: input.SessionKey, Force: input.Force, SnapshotOnly: input.SnapshotOnly})
}

// EquipMyTitle 提交当前账号的头衔佩戴选择。
// 职责：校验头衔编码并发送只含 titleCode 的 JSON 请求。
// 使用：ForumService.EquipMyTitle 在用户选择佩戴或恢复自动模式时调用。
// 边界：空编码恢复自动模式，远端负责校验是否已获得该头衔。
// 逻辑流：1. 归一化并校验编码，非法时直接返回 => 2. 提交 PUT => 3. 统一请求层在成功后失效论坛视图并返回成长中心。
func EquipMyTitle(ctx context.Context, sessionKey string, titleCode string) (api.MyTitleCenter, error) {
	code, err := NormalizeTitleCode(titleCode)
	if err != nil {
		return api.MyTitleCenter{}, err
	}
	return DoJSON[api.MyTitleCenter](ctx, api.EquipMyTitleAPI, request.Input{
		SessionKey: sessionKey,
		Payload:    map[string]string{"titleCode": code},
	})
}

// NormalizeTitleCode 去掉头衔编码的首尾空白并检查基础格式。
// 职责：统一 Wails 入口与远端请求辅助层的编码校验。
// 使用：佩戴操作在接收用户入参及发送请求前调用。
// 边界：允许空串，非空时最多 64 个有效字符，拒绝内部空白和不可见字符。
func NormalizeTitleCode(titleCode string) (string, error) {
	code := strings.TrimSpace(titleCode)
	if utf8.RuneCountInString(code) > 64 {
		return "", InvalidInput("头衔编码不能超过 64 个字符")
	}
	if !utf8.ValidString(code) || strings.ContainsFunc(code, func(character rune) bool {
		return !unicode.IsGraphic(character) || unicode.IsSpace(character)
	}) {
		return "", InvalidInput("头衔编码包含无效字符")
	}
	return code, nil
}

// NormalizeMyTitleCenter 为成长中心的空列表提供一致的返回值。
// 职责：将缺省或空值的经验规则与头衔目录转换为空切片。
// 使用：读取与切换佩戴成功后，在 Wails 返回前调用。
// 边界：保留服务端返回的非空列表和其他字段。
func NormalizeMyTitleCenter(center api.MyTitleCenter) api.MyTitleCenter {
	if center.ExpRules == nil {
		center.ExpRules = []api.ExpRuleItem{}
	}
	if center.Items == nil {
		center.Items = []api.MyTitleItem{}
	}
	return center
}
