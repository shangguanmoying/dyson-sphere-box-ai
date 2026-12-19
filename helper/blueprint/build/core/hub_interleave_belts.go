package build

// 文件职责：在完整长带无法重接时定位局部折返；
// 使用：既有独占自由段优化；边界：保留原硬锚点、物料和共用带。

import (
	"sort"
)

// hubTurnWindows 职责：按实际米制弦长对自由带内嵌窗口排位；
// 使用：整段、半段改接失败后的有限重试；边界：调用方仍验证节点存活、真实坡度和实体碰撞。
func hubTurnWindows(index *denseRoutePortIndex, run hubFreeRun) []hubFreeRun {
	type window struct {
		hubFreeRun
		begin, end int
		score      float64
	}
	length := make([]float64, len(run.nodes))
	for i := 1; i < len(run.nodes); i++ {
		a, c := transportShortcutNodeWorld(index, run.nodes[i-1]), transportShortcutNodeWorld(index, run.nodes[i])
		length[i] = length[i-1] + transportShortcutLength(a, c)
	}
	var options []window
	for start := 0; start+9 < len(run.nodes); start += 3 {
		for _, span := range []int{9, 13, 19, 27, 38} {
			end := start + span
			if end >= len(run.nodes) || start == 0 && end == len(run.nodes)-1 {
				continue
			}
			a, c := transportShortcutNodeWorld(index, run.nodes[start]), transportShortcutNodeWorld(index, run.nodes[end])
			chord := transportShortcutLength(a, c)
			path := length[end] - length[start]
			if path-chord < 1 || chord > float64(span-1)*denseRouteMaximumSpan {
				continue
			}
			options = append(options, window{
				hubFreeRun: hubFreeRun{route: run.route, nodes: run.nodes[start : end+1], length: path, excess: path - chord},
				begin:      start, end: end, score: path - chord + (float64(span)-chord/denseRouteMaximumSpan)*.25,
			})
		}
	}
	sort.SliceStable(options, func(i, j int) bool { return options[i].score > options[j].score })
	var windows []hubFreeRun
	var chosen []window
	for _, option := range options {
		distinct := true
		for _, previous := range chosen {
			if min(previous.end, option.end)-max(previous.begin, option.begin) >
				min(previous.end-previous.begin, option.end-option.begin)*3/4 {
				distinct = false
				break
			}
		}
		if distinct {
			windows = append(windows, option.hubFreeRun)
			chosen = append(chosen, option)
			if len(windows) == 3 {
				break
			}
		}
	}
	return windows
}
