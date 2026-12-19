package build

// 文件职责：复用已证实只读的原型和同一位置对的几何槽候选。每次仍按本组合实际占槽取首个合法槽对。

import (
	"math"
	"slices"
	"sync"

	"DysonSphereBox/utils/exact"
)

var machineDirectPrototypeCoordinates sync.Map // map[[2]int16]machineDirectPrototype

type machineDirectPosePair struct{ from, to machineDirectPose }

type machineDirectSlotChoice struct {
	link machineDirectLink
	cost float64
}

type machineDirectSlotMemo []map[machineDirectPosePair][]machineDirectSlotChoice

func newMachineDirectSlotMemo(count int) machineDirectSlotMemo {
	memo := make(machineDirectSlotMemo, count)
	for i := range memo {
		memo[i] = map[machineDirectPosePair][]machineDirectSlotChoice{}
	}
	return memo
}

// machineDirectSlotsForPair 保留同一原型、方位及坐标下全部可能槽对；实体级规则始终重新执行。
func machineDirectSlotsForPair(a, b machineDirectPose, fromSlots, toSlots []machineDirectSlot, level int, rate materialRate, minimum float64) []machineDirectSlotChoice {
	var choices []machineDirectSlotChoice
	for i, from := range fromSlots {
		for j, to := range toSlots {
			if from.dx*to.dx+from.dy*to.dy > -.92 {
				continue
			}
			first, last := a.port(from), b.port(to)
			dx, dy := last.x-first.x, last.y-first.y
			length := math.Hypot(dx, dy)
			if length < minimum || length > 3.77 || (dx*from.dx+dy*from.dy)/length < .925 ||
				-(dx*to.dx+dy*to.dy)/length < .925 {
				continue
			}
			reach := min(3, max(1, int(math.RoundToEven(length-.3))))
			if exact.Cmp(inserterCapacityPerMinute(level, reach), rate) < 0 {
				continue
			}
			skew := math.Abs(dx*from.dy - dy*from.dx)
			choices = append(choices, machineDirectSlotChoice{machineDirectLink{i, j, reach}, 3*skew + length})
		}
	}
	slices.SortStableFunc(choices, func(a, b machineDirectSlotChoice) int {
		if a.cost < b.cost {
			return -1
		}
		if a.cost > b.cost {
			return 1
		}
		return 0
	})
	return choices
}

// findMachineDirectSlot 使用本轮未占用的真实槽，保持原有排序和同分选择语义。
func findMachineDirectSlot(memo machineDirectSlotMemo, index int, pair machineDirectPosePair, fromSlots, toSlots []machineDirectSlot, level int, rate materialRate, minimum float64, usedFrom, usedTo uint16) (machineDirectLink, float64) {
	var choices []machineDirectSlotChoice
	if memo != nil {
		var found bool
		choices, found = memo[index][pair]
		if !found {
			choices = machineDirectSlotsForPair(pair.from, pair.to, fromSlots, toSlots, level, rate, minimum)
			memo[index][pair] = choices
		}
	} else {
		choices = machineDirectSlotsForPair(pair.from, pair.to, fromSlots, toSlots, level, rate, minimum)
	}
	for _, choice := range choices {
		link := choice.link
		if usedFrom&(1<<link.fromSlot) == 0 && usedTo&(1<<link.toSlot) == 0 {
			return link, choice.cost
		}
	}
	return machineDirectLink{}, 0
}
