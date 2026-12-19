package build

// 文件职责：区分同一物品的配方消耗与喷涂供剂，保留规范输入总量和配置满负荷毛流两个口径。
// 使用：全部模式的真实输入端口、附件及机器分拣能力；边界：不把聚合需求重复分给两个角色，不修改量化计划。

import (
	"slices"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// productionInputRole 职责：标识同物品的实际消耗位置；使用：角色速率选择；边界：配方口进入机器，供剂口进入喷涂通道。
type productionInputRole uint8

// 输入角色常量职责：区分两种实际消耗位置；使用：端口份额及能力核验；边界：不改变规范总流量。
const (
	// recipeInputRole 职责：标识机器配方原料；使用：原料口与分拣器容量；边界：不含喷涂通道耗剂。
	recipeInputRole productionInputRole = iota
	// sprayInputRole 职责：标识喷涂通道供剂；使用：供剂口份额；边界：即使物品相同也不混入机器配方需求。
	sprayInputRole
)

// configuredRoleInputRate 职责：读取整线满负荷的配方或供剂份额。使用：机器与喷涂带能力。边界：角色分别核算。
func configuredRoleInputRate(p productionLine, recipe quant.Recipe, item int, role productionInputRole) (materialRate, error) {
	if p.facts == nil {
		return nil, machineMaterialFlowError(recipe.ID, "配置缺少产线事实")
	}
	switch role {
	case recipeInputRole:
		return p.facts.ConfiguredRecipeInputs[item], nil
	case sprayInputRole:
		if item == p.facts.SprayItemID {
			return p.facts.ConfiguredSprayInput, nil
		}
		return exact.Zero(), nil
	default:
		return nil, machineMaterialFlowError(recipe.ID, "未知输入用途")
	}
}

// productionRoleInputRate 职责：在总净输入中分配机器和供剂用途。使用：各模式配对。边界：同线回流优先供给本地，两个外部份额之和为净输入。
func productionRoleInputRate(p productionLine, recipe quant.Recipe, item int, role productionInputRole) (materialRate, error) {
	if p.facts == nil {
		return nil, machineMaterialFlowError(recipe.ID, "输入缺少产线事实")
	}
	net := p.netInputs[item]
	if !exact.IsPositive(net) {
		return exact.Zero(), nil
	}
	// 同品兼作配方原料和供剂时按权威物理用途拆分；纯旧图按同一比例分派其已匹配总额。
	if item != p.facts.SprayItemID {
		if role == recipeInputRole {
			return net, nil
		}
		if role == sprayInputRole {
			return exact.Zero(), nil
		}
		return nil, machineMaterialFlowError(recipe.ID, "未知输入用途")
	}
	raw := exact.Min(p.facts.ExpectedNetInputs[item], p.facts.ExpectedRecipeInputs[item])
	if !p.facts.StrictExact && !exact.Equal(net, p.facts.ExpectedNetInputs[item]) {
		if !exact.IsPositive(p.facts.ExpectedNetInputs[item]) {
			return nil, machineMaterialFlowError(recipe.ID, "旧计划供剂角色缺少可信份额")
		}
		raw = exact.Mul(net, exact.MustQuo(raw, p.facts.ExpectedNetInputs[item]))
	}
	switch role {
	case recipeInputRole:
		return raw, nil
	case sprayInputRole:
		return exact.Sub(net, raw), nil
	default:
		return nil, machineMaterialFlowError(recipe.ID, "未知输入用途")
	}
}

// hasRecipeInput 职责：按原型物品编号识别机器槽。使用：端口与供剂分流。边界：不从投影计量判零。
func hasRecipeInput(r quant.Recipe, item int) bool { return slices.Contains(r.Items, item) }
