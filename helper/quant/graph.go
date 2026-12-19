package quant

// 文件职责：归一化量化设置并提取活跃配方图的循环关键物品；使用：Solve 入口校验与兼容元数据生成；边界：拒绝改变原版设备能力的非 1 喷涂倍率，不修改只读数据集。

import (
	"math"
	"reflect"
)

// NormalizeSettings 返回与求解器一致的量化设置；方案分享用它比较输入增量，不改写原请求。
func NormalizeSettings(s Settings) (Settings, error) { return normalizeSettings(s) }

// normalizeSettings 职责：补齐参考默认值并校验原版倍率边界；使用：构图与能力复核前；边界：显式无效值或非 1 的 AccRate/IncRate 直接报错，不更改系统配置。
func normalizeSettings(s Settings) (Settings, error) {
	if s.AccRate != 0 && s.AccRate != 1 {
		return s, qerror("Q_E_BAD_REQUEST", "当前仅支持原版加速倍率（AccRate 为 0 或 1），以确保与设备能力核验一致")
	}
	if s.IncRate != 0 && s.IncRate != 1 {
		return s, qerror("Q_E_BAD_REQUEST", "当前仅支持原版增产倍率（IncRate 为 0 或 1），以确保与设备能力核验一致")
	}
	defaults := Settings{MiningSpeedOil: 3, MiningSpeedHydrogen: 1, MiningSpeedDeuterium: .05, MiningSpeedGasHydrate: .8, CoveredVeinsSmall: 8, CoveredVeinsLarge: 16, MiningEfficiencyLarge: 3, MiningSpeedMultiple: 1, EnemyDropMultiple: 1, IcarusManufacturingSpeed: 1, FractionatingSpeed: 30, StackResearchLab: 15, AccRate: 1, IncRate: 1}
	value := reflect.ValueOf(&s).Elem()
	def := reflect.ValueOf(defaults)
	for i := 0; i < value.NumField(); i++ {
		if value.Field(i).Kind() == reflect.Float64 {
			n := value.Field(i).Float()
			if n == 0 {
				value.Field(i).SetFloat(def.Field(i).Float())
			} else if n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
				return s, qerror("Q_E_BAD_REQUEST", "量化倍率必须为有限正数")
			}
		}
	}
	if s.FixedNum == nil {
		v := 2
		s.FixedNum = &v
	}
	if *s.FixedNum < 0 || *s.FixedNum > 8 {
		return s, qerror("Q_E_BAD_REQUEST", "小数位需为 0 到 8")
	}
	if s.ProliferateItself == nil {
		v := false
		s.ProliferateItself = &v
	}
	return s, nil
}

// detectCycleKeyItems 职责：在活跃制造配方子图中按剥离启发式识别循环关键物品 ID；使用：Solve 填充兼容字段 Result.KeyItems；边界：不驱动 LP 求解，仅用于诊断元数据。
func detectCycleKeyItems(d *Dataset, facts []*recipeFact) []int {
	if len(facts) == 0 {
		return []int{}
	}
	// 以物品 ID 构建有向依赖图：产线净输入 -> 产线净输出。
	inEdges := map[int]map[int]bool{}
	outEdges := map[int]map[int]bool{}
	active := map[int]bool{}
	for _, f := range facts {
		ins, outs := []int{}, []int{}
		for id, v := range f.net {
			if v.Sign() < 0 {
				ins = append(ins, id)
				active[id] = true
			} else if v.Sign() > 0 {
				outs = append(outs, id)
				active[id] = true
			}
		}
		for _, inID := range ins {
			for _, outID := range outs {
				if inID == outID {
					continue
				}
				if outEdges[inID] == nil {
					outEdges[inID] = map[int]bool{}
				}
				if inEdges[outID] == nil {
					inEdges[outID] = map[int]bool{}
				}
				outEdges[inID][outID] = true
				inEdges[outID][inID] = true
			}
		}
	}
	order := make([]int, 0, len(active))
	for _, name := range d.Order {
		id := d.ByName[name].ID
		if active[id] {
			order = append(order, id)
		}
	}
	alive := make(map[int]bool, len(order))
	for _, id := range order {
		alive[id] = true
	}
	remove := func(id int) {
		delete(alive, id)
		for src := range inEdges[id] {
			delete(outEdges[src], id)
		}
		for dst := range outEdges[id] {
			delete(inEdges[dst], id)
		}
		delete(inEdges, id)
		delete(outEdges, id)
	}
	keys := []int{}
	for len(alive) > 0 {
		peeled := false
		for _, id := range order {
			if !alive[id] {
				continue
			}
			if len(inEdges[id]) == 0 || len(outEdges[id]) == 0 {
				remove(id)
				peeled = true
			}
		}
		if peeled {
			continue
		}
		best, bestDeg := 0, -1
		for _, id := range order {
			if !alive[id] {
				continue
			}
			deg := len(inEdges[id]) + len(outEdges[id])
			if deg > bestDeg {
				best, bestDeg = id, deg
			}
		}
		if bestDeg < 0 {
			break
		}
		keys = append(keys, best)
		remove(best)
	}
	return keys
}
