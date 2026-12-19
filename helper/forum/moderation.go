package forum

// 文件职责：构造论坛快捷治理的入参与缓存失效目标。
// 使用：ForumService 治理动作；边界：真实操作权限与目标保护由服务器确定。

import (
	"strconv"

	api "DysonSphereBox/apiDefinition/forum"
	"DysonSphereBox/core/request"
	"DysonSphereBox/helper/cocreator"
)

// FeaturedInput 职责：组装精华路径与正文；使用：设精和取消设精；边界：帖子 ID 必须有效。
func FeaturedInput(postID uint, featured bool) (request.Input, error) {
	if postID == 0 {
		return request.Input{}, InvalidInput("请选择有效的帖子。")
	}
	return request.Input{
		PathParams: api.ReplyPathParams{PostID: postID},
		Payload:    api.SetPostFeaturedRequest{Featured: featured},
		Target:     strconv.FormatUint(uint64(postID), 10),
	}, nil
}

// HideTargetInput 职责：校验隐藏目标和理由；使用：快捷隐藏；边界：目标只接受帖子或回复。
func HideTargetInput(targetType string, targetID uint, reason string) (request.Input, error) {
	if targetID == 0 || (targetType != "post" && targetType != "reply") {
		return request.Input{}, InvalidInput("请选择有效的帖子或回复。")
	}
	reason, err := cocreator.GovernanceReason(reason)
	if err != nil {
		return request.Input{}, InvalidInput("请输入 2 至 200 个字符的治理理由。")
	}
	return request.Input{Payload: api.HideTargetRequest{TargetType: targetType, TargetID: targetID, Reason: reason}}, nil
}

// ModeratorWithdrawInput 职责：校验版务撤回参数；使用：撤回对话动作；边界：正文须携带帖子和回复 ID。
func ModeratorWithdrawInput(postID, replyID uint, reason string) (request.Input, error) {
	if postID == 0 || replyID == 0 {
		return request.Input{}, InvalidInput("请选择有效的帖子和回复。")
	}
	reason, err := cocreator.GovernanceReason(reason)
	if err != nil {
		return request.Input{}, InvalidInput("请输入 2 至 200 个字符的治理理由。")
	}
	return request.Input{
		Payload: api.WithdrawReplyByModeratorRequest{PostID: postID, ReplyID: replyID, Reason: reason},
		Target:  strconv.FormatUint(uint64(postID), 10),
	}, nil
}
