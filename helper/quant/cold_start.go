package quant

// 文件职责：基于正运行量产线的毛输入做不动点可达性分析，识别需要冷启动预填引子的自循环与跨产线闭环；使用：Solve 收尾告警；边界：只生成运行提示，不把启动引子计入每分钟 RawInputs 或改变守恒账。

import (
	"fmt"
	"sort"
	"strings"
)

// coldStartWarnings 职责：基于毛输入可达性与未启动子图的源强连通分量分析，识别真正需要冷启动预填引子的闭环与自循环产线；使用：Solve 末尾；边界：不把仅因上游闭环阻塞的纯下游消费产线及其等待原料误报为必备启动引子。
// 逻辑流：1. 由正数 RawInputs 跑毛输入不动点点亮可直接启动的产线 => 2. 若仍有未启动产线，在未启动子图上做 Tarjan SCC 分解，仅提取无上游未启动依赖的源闭环 SCC 及其内部循环物品作为必备引子 => 3. 注入该轮引子后重跑不动点，避免把下游产物（如裂解产出的石墨）误列为启动引子 => 4. 输出稳定中文告警。
func coldStartWarnings(d *Dataset, facts []*recipeFact, rawInputs []ItemRate) []string {
	if len(facts) == 0 {
		return nil
	}
	available := make(map[int]bool, len(rawInputs))
	for _, r := range rawInputs {
		if r.RatePerMinute > 0 || (r.Exact != nil && r.Exact.Numerator != "0") {
			available[r.ItemID] = true
		}
	}
	started := make([]bool, len(facts))
	runFixpoint := func() {
		for {
			progressed := false
			for i, f := range facts {
				if started[i] {
					continue
				}
				ready := true
				for itemID := range f.grossInputs {
					if !available[itemID] {
						ready = false
						break
					}
				}
				if ready {
					started[i] = true
					progressed = true
					for itemID := range f.grossOutputs {
						available[itemID] = true
					}
				}
			}
			if !progressed {
				break
			}
		}
	}

	runFixpoint()
	warnings := []string{}

	// 辅助：在给定额外引子集合下，检查某个源强连通分量内的全部产线能否经毛输入不动点全部启动。
	canStartComponent := func(comp []int, extraSeeds []int) bool {
		simAvail := make(map[int]bool, len(available)+len(extraSeeds))
		for id, ok := range available {
			if ok {
				simAvail[id] = true
			}
		}
		for _, id := range extraSeeds {
			simAvail[id] = true
		}
		simStarted := make(map[int]bool, len(comp))
		for {
			progressed := false
			for _, u := range comp {
				if simStarted[u] {
					continue
				}
				ready := true
				for itemID := range facts[u].grossInputs {
					if !simAvail[itemID] {
						ready = false
						break
					}
				}
				if ready {
					simStarted[u] = true
					progressed = true
					for itemID := range facts[u].grossOutputs {
						simAvail[itemID] = true
					}
				}
			}
			if !progressed {
				break
			}
		}
		return len(simStarted) == len(comp)
	}

	// 逐层剥离未启动子图的源强连通分量：每次按源闭环分别区分「联合必备引子」与「可替代单引子（任选其一）」，再重跑全局不动点。
	for {
		unstarted := []int{}
		for i := range facts {
			if !started[i] {
				unstarted = append(unstarted, i)
			}
		}
		if len(unstarted) == 0 {
			break
		}

		// 在未启动产线上建立缺失毛输入依赖边：若产线 u 产出产线 v 尚缺失的毛输入物品，则存在 u -> v。
		adj := make(map[int][]int, len(unstarted))
		for _, u := range unstarted {
			for _, v := range unstarted {
				linked := false
				for itemID := range facts[v].grossInputs {
					if !available[itemID] && facts[u].grossOutputs[itemID] != nil {
						linked = true
						break
					}
				}
				if linked {
					adj[u] = append(adj[u], v)
				}
			}
		}

		// Tarjan SCC 分解未启动子图。
		indexMap := map[int]int{}
		lowMap := map[int]int{}
		onStack := map[int]bool{}
		stack := []int{}
		nextIdx := 1
		sccs := [][]int{}
		var strongConnect func(v int)
		strongConnect = func(v int) {
			indexMap[v] = nextIdx
			lowMap[v] = nextIdx
			nextIdx++
			stack = append(stack, v)
			onStack[v] = true
			for _, w := range adj[v] {
				if indexMap[w] == 0 {
					strongConnect(w)
					if lowMap[w] < lowMap[v] {
						lowMap[v] = lowMap[w]
					}
				} else if onStack[w] && indexMap[w] < lowMap[v] {
					lowMap[v] = indexMap[w]
				}
			}
			if lowMap[v] == indexMap[v] {
				comp := []int{}
				for {
					w := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					onStack[w] = false
					comp = append(comp, w)
					if w == v {
						break
					}
				}
				sort.Ints(comp)
				sccs = append(sccs, comp)
			}
		}
		for _, u := range unstarted {
			if indexMap[u] == 0 {
				strongConnect(u)
			}
		}

		compOf := make(map[int]int, len(unstarted))
		for ci, comp := range sccs {
			for _, u := range comp {
				compOf[u] = ci
			}
		}
		hasIncoming := make([]bool, len(sccs))
		for _, u := range unstarted {
			cu := compOf[u]
			for _, v := range adj[u] {
				cv := compOf[v]
				if cu != cv {
					hasIncoming[cv] = true
				}
			}
		}

		// 收集本轮所有无上游未启动依赖的源 SCC，并按最小产线序号稳定排序。
		sourceComps := [][]int{}
		for ci, comp := range sccs {
			if !hasIncoming[ci] {
				sourceComps = append(sourceComps, comp)
			}
		}
		sort.Slice(sourceComps, func(i, j int) bool { return sourceComps[i][0] < sourceComps[j][0] })

		seededAny := false
		for _, comp := range sourceComps {
			compOutputs := map[int]bool{}
			compMissingInputs := map[int]bool{}
			for _, u := range comp {
				for itemID := range facts[u].grossOutputs {
					compOutputs[itemID] = true
				}
				for itemID := range facts[u].grossInputs {
					if !available[itemID] {
						compMissingInputs[itemID] = true
					}
				}
			}
			// 先取源闭环内部既消耗又产出的缺失循环物料作为候选引子；若异常无重叠则回退到全部缺失毛输入。
			candidates := []int{}
			for itemID := range compMissingInputs {
				if compOutputs[itemID] {
					candidates = append(candidates, itemID)
				}
			}
			if len(candidates) == 0 {
				for itemID := range compMissingInputs {
					candidates = append(candidates, itemID)
				}
			}
			sort.Ints(candidates)
			if len(candidates) == 0 {
				continue
			}

			// 区分「单件可替代引子（任选其一即可拉起整个闭环）」与「联合必备引子」。
			singleStarters := []int{}
			for _, id := range candidates {
				if canStartComponent(comp, []int{id}) {
					singleStarters = append(singleStarters, id)
				}
			}

			lineNames := make([]string, 0, len(comp))
			for _, u := range comp {
				lineNames = append(lineNames, facts[u].recipe.Name)
			}
			allNames := make([]string, 0, len(candidates))
			for _, id := range candidates {
				allNames = append(allNames, d.ByID[id].Name)
			}

			if len(singleStarters) >= 2 {
				altNames := make([]string, 0, len(singleStarters))
				for _, id := range singleStarters {
					altNames = append(altNames, d.ByID[id].Name)
				}
				warnings = append(warnings, fmt.Sprintf("闭环或自循环产线（%s）稳态无需额外净进口 %s，但建厂冷启动需一次性预填少量 %s（任选其一即可）作为引子（启动引子不计入每分钟外部输入）", strings.Join(lineNames, "、"), strings.Join(allNames, "、"), strings.Join(altNames, " 或 ")))
			} else {
				required := append([]int(nil), candidates...)
				if len(singleStarters) == 1 {
					required = []int{singleStarters[0]}
				} else {
					// 贪心剔除对启动整个分量非必需的冗余候选，保留最小必备集。
					pruned := []int{}
					for i := 0; i < len(required); i++ {
						without := append(append([]int(nil), pruned...), required[i+1:]...)
						if !canStartComponent(comp, without) {
							pruned = append(pruned, required[i])
						}
					}
					if len(pruned) > 0 {
						required = pruned
					}
				}
				reqNames := make([]string, 0, len(required))
				for _, id := range required {
					reqNames = append(reqNames, d.ByID[id].Name)
				}
				warnings = append(warnings, fmt.Sprintf("闭环或自循环产线（%s）稳态无需额外净进口 %s，但建厂冷启动需一次性预填少量 %s 作为引子（启动引子不计入每分钟外部输入）", strings.Join(lineNames, "、"), strings.Join(reqNames, "、"), strings.Join(reqNames, "、")))
			}

			for _, id := range candidates {
				available[id] = true
				seededAny = true
			}
		}
		if !seededAny {
			break
		}
		runFixpoint()
	}

	if len(warnings) == 0 {
		return nil
	}
	return warnings
}
