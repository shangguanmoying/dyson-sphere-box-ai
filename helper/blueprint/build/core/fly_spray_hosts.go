package build

// 文件职责：在配送机排尚未投影前记录供剂带引用。
// 使用：真实机排与供剂带都已装配。边界：仅登记单排已知剂路，最终证明仍要求原版剂槽物理采样与物料可达性。

func rememberFlyDoseHosts(rows []*transportRow) error {
	if len(rows) != 1 {
		return nil
	}
	l := rows[0].line
	if l == nil || len(l.coaters) == 0 || l.coaterInput == nil {
		return nil
	}
	belts := indexFinalCoaterBelts(l.all)
	for _, coater := range l.coaters {
		host, err := assembledCoaterDoseHost(coater, belts)
		if err != nil {
			return err
		}
		if host != nil {
			// 这里仍是装配坐标。球面重定位会缩放同一对节点的经向距离，终检比较实体身份。
			coater.nativeAlignedDoseHost = host
		}
	}
	return nil
}
