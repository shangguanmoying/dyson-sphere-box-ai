import {Plan} from '../../../../wailsjs/go/ai/AIService'
import {ai} from '../../../../wailsjs/go/models'

// 职责：AI 蓝图规划前端封装；使用：量化与蓝图页 AI 面板。
// 边界：只桥接后端绑定，不在前端做配方计算；AI 建议需经内置数据集命中后回填。后端为纯本地小模型推理，无需任何网络配置。

export type AiPlanRequest = {description: string; targets?: ai.PlanTarget[]; externalSupplies?: ai.PlanSupply[]; note?: string}
export type AiTarget = ai.PlanTarget
export type AiSupply = ai.PlanSupply
export type AiPlanResult = ai.PlanResult

const ready = (): void => {
  const bridge = window as Window & {go?: {ai?: {AIService?: unknown}}}
  if (!bridge.go?.ai?.AIService) throw new Error('请在戴森球盒子桌面应用中使用 AI 规划；单独打开网页没有本机服务。')
}

export const planWithAi = async (request: AiPlanRequest): Promise<AiPlanResult> => {
  ready()
  return Plan(request instanceof ai.PlanRequest ? request : new ai.PlanRequest(request))
}