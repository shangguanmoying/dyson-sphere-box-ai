package build

// 文件职责：按实际分拣器连接收紧标准机器行的空轨。
// 使用：通用模板装好实际设备和臂后、标记和接驳附件生成前。
// 边界：保留进料首端和出货切向，所有槽位和实体运力由原核验检查。

import "slices"

// trimMachineTrackEnds 职责：按真实抓取和放货锚点裁除公共模板的空段。
// 使用：仍使用正向轨道的机器行；边界：进料首段为喷涂和外部接驳保留，出货在裁剪后由公共流程反转。
func (b *builder) trimMachineTrackEnds(l *line, start int) {
	anchors := make(map[*placed]bool)
	for _, entity := range b.all[start:] {
		if entity.record.ItemID >= 2011 && entity.record.ItemID <= 2014 {
			anchors[entity.input] = true
			anchors[entity.output] = true
		}
	}
	removed := make(map[*placed]bool)
	trim := func(track []*placed, output bool) []*placed {
		first, last := len(track), -1
		for i, node := range track {
			if anchors[node] {
				first, last = min(first, i), i
			}
		}
		if last < 0 {
			return track
		}
		if output {
			// 分拣器抓取点外保留一个接线节点，使带头仍有已知切向。
			first = max(0, first-1)
		} else {
			first = 0
			last = min(len(track)-1, max(1, last))
		}
		for _, node := range track[:first] {
			removed[node] = true
		}
		for _, node := range track[last+1:] {
			removed[node] = true
		}
		track[last].output = nil
		track[last].record.OutputToSlot = 0
		return track[first : last+1]
	}
	for i, track := range l.inputs {
		l.inputs[i] = trim(track, false)
	}
	for i, track := range l.outputs {
		l.outputs[i] = trim(track, true)
	}
	l.output = l.outputs[0]
	b.all = append(b.all[:start], slices.DeleteFunc(b.all[start:], func(entity *placed) bool { return removed[entity] })...)
}
