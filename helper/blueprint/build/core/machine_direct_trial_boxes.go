package build

// 文件职责：在一次追加端口的局部搜索中复用固定前缀的分拣器运动盒。只有新添的一根臂重新由真实槽位、
// 高度、朝向和跨度生成运动盒；每个选项都要与整个已放前缀执行相同冲突检查。

import (
	"context"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/placement"
)

type machineDirectTrialBoxes struct {
	ready bool
	base []placement.OwnedBox
}

func (t *machineDirectTrialBoxes) validate(ctx context.Context,plane *surfaceEncoding,records []blueprint.Building,fixed int)error{
	if !plane.planar || fixed<0 || fixed>=len(records){return plane.validateInserterGeometry(ctx,records)}
	last:=records[len(records)-1]
	isArm:=func(r blueprint.Building)bool{return r.ItemID>=2011 && r.ItemID<=2014}
	if !isArm(last) || last.InputObjIdx<0 || last.OutputObjIdx<0 || int(last.InputObjIdx)>=len(records)-1 || int(last.OutputObjIdx)>=len(records)-1{
		return plane.validateInserterGeometry(ctx,records)
	}
	for _,node:=range records[fixed:len(records)-1]{if isArm(node){return plane.validateInserterGeometry(ctx,records)}}
	a,c:=records[last.InputObjIdx],records[last.OutputObjIdx]
	if a.Index!=last.InputObjIdx || c.Index!=last.OutputObjIdx || isArm(a)||isArm(c){return plane.validateInserterGeometry(ctx,records)}
	if !t.ready {
		boxes,err:=plane.surfaceInserterBoxes(ctx,records[:fixed])
		if err!=nil{return plane.validateInserterGeometry(ctx,records)}
		t.base,t.ready=boxes,true
	}
	// 世界位置已在同一平面、同一候选上下文下映射。只取本臂及其实际两端，索引继续使用成品记录号。
	triplet:=[3]blueprint.Building{a,c,last}
	added,err:=plane.surfaceInserterBoxes(ctx,triplet[:])
	if err!=nil{return err}
	return checkInserterBoxConflicts(ctx,append(t.base,added...))
}
