package cocreator

// 文件职责：构造并校验社区用户治理请求参数。
// 使用：共创服务的账号治理绑定；边界：合法入参仍需服务器判定权限与目标保护。

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"DysonSphereBox/apiDefinition/community"
	"DysonSphereBox/core/request"
)

// GovernanceInput 职责：绑定目标路径与缓存失效范围；使用：用户治理请求；边界：目标 ID 必须为正整数。
func GovernanceInput(userID uint) (request.Input, error) {
	if userID == 0 {
		return request.Input{}, Invalid("请选择有效的社区用户。")
	}
	return request.Input{PathParams: community.GovernanceUserPath{UserID: userID}, Target: strconv.FormatUint(uint64(userID), 10)}, nil
}

// GovernanceReason 职责：校验并规范化治理理由；使用：论坛和用户治理写入；边界：去掉首尾空白后长度为二至二百个字符。
func GovernanceReason(raw string) (string, error) {
	reason := strings.TrimSpace(raw)
	if count := utf8.RuneCountInString(reason); !utf8.ValidString(reason) || count < 2 || count > 200 {
		return "", Invalid("请输入 2 至 200 个字符的治理理由。")
	}
	return reason, nil
}

// ValidMuteDuration 职责：检查秒数范围；使用：禁言绑定；边界：零表示永久，限时为十分钟至三百六十五天。
func ValidMuteDuration(seconds int64) bool {
	return seconds == 0 || seconds >= 600 && seconds <= 31536000
}
