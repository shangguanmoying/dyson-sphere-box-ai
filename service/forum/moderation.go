package forum

// 文件职责：桥接论坛快捷版务操作。
// 使用：帖子详情与回复治理组件；边界：服务器判定授权、目标状态和操作审计。

import (
	api "DysonSphereBox/apiDefinition/forum"
	helper "DysonSphereBox/helper/forum"
)

// SetPostFeatured 职责：设置帖子精华状态；使用：快捷设精动作；边界：返回服务器确认的执行结果。
func (service *ForumService) SetPostFeatured(postID uint, featured bool) error {
	input, err := helper.FeaturedInput(postID, featured)
	if err != nil {
		return err
	}
	_, err = helper.DoJSON[struct{}](service.callerContext(), api.SetPostFeaturedAPI, input)
	if err == nil {
		helper.RecordAction("feature", "设置帖子精华状态", "", map[string]interface{}{"postId": postID, "featured": featured})
	}
	return err
}

// HideTarget 职责：隐藏指定公开内容；使用：帖子或回复治理；边界：操作者理由直接提交服务端，不写进本地日志。
func (service *ForumService) HideTarget(targetType string, targetID uint, reason string) error {
	input, err := helper.HideTargetInput(targetType, targetID, reason)
	if err != nil {
		return err
	}
	_, err = helper.DoJSON[struct{}](service.callerContext(), api.HideTargetAPI, input)
	if err == nil {
		helper.RecordAction("hide", "隐藏论坛内容", "", map[string]interface{}{"targetType": targetType, "targetId": targetID})
	}
	return err
}

// WithdrawReplyByModerator 职责：提交版务撤回；使用：有权限的回复治理；边界：服务端负责子回复与通知的级联处理。
func (service *ForumService) WithdrawReplyByModerator(postID uint, replyID uint, reason string) error {
	input, err := helper.ModeratorWithdrawInput(postID, replyID, reason)
	if err != nil {
		return err
	}
	_, err = helper.DoJSON[struct{}](service.callerContext(), api.WithdrawReplyByModeratorAPI, input)
	if err == nil {
		helper.RecordAction("moderatorWithdraw", "版务撤回回复", "", map[string]interface{}{"postId": postID, "replyId": replyID})
	}
	return err
}
