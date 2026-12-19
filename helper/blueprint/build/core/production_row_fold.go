package build

// 文件职责：把两排喷涂工序的同料端放在同一侧，在真实带头之间折返。两排刚体均经过端口净空检查，
// 出发、返程和转弯带段继续通过普通模式的独立带碰撞规则。

import (
	"context"
	"math"
)

func (b *builder) tryFoldedProductionJoin(ctx context.Context, a,c denseSpatialUnit,route *transportRoute,previous *placed)(denseSpatialUnit,bool,error){
	if previous==nil || route.start==nil || route.end==nil || route.start.output!=nil || route.end.output==nil ||
		route.start.a.z!=route.end.a.z || route.from==nil || route.to==nil || route.from.count<2 || route.to.count<2 ||
		len(route.path)==0 || route.path[len(route.path)-1]!=route.start {return a,false,nil}
	dir,ok:=consumptionHeading(previous.a,route.start.a)
	in,valid:=consumptionHeading(route.end.a,route.end.output.a)
	if !ok||!valid{return a,false,nil}
	turn:=0
	for turn<4 && denseRotateVector(in,turn)!=(vector{x:-dir.x,y:-dir.y}){turn++}
	if turn==4{return a,false,nil}
	local:=&builder{all:c.entities}
	original:=local.rememberNeighborPlacement([]denseSpatialUnit{c})
	rotatePlacedQuarter(c.entities,turn)
	normal:=local.rememberNeighborPlacement([]denseSpatialUnit{c})
	rollback:=func(err error)(denseSpatialUnit,bool,error){original.restore(local);return a,false,err}
	first,err:=b.denseSpatialContour(ctx,a,0);if err!=nil{return rollback(err)}
	second,err:=b.denseSpatialContour(ctx,c,turn);if err!=nil{return rollback(err)}
	pack:=&packingIndex{cells:map[[3]int][]int{}}
	pack.register(first,0,0)
	al,ah:=bounds(a.entities);cl,ch:=bounds(c.entities)
	type displacement struct{dx,dy,reach float64}
	var positions [2]displacement
	start,end:=route.start.a,route.end.a
	if dir.x!=0 {
		positions=[2]displacement{{start.x-end.x,math.Ceil(ah.y-cl.y)+1,0},{start.x-end.x,math.Floor(al.y-ch.y)-1,0}}
	}else{
		positions=[2]displacement{{math.Ceil(ah.x-cl.x)+1,start.y-end.y,0},{math.Floor(al.x-ch.x)-1,start.y-end.y,0}}
	}
	for i,p:=range positions {positions[i].reach=math.Abs(start.x-end.x-p.dx)+math.Abs(start.y-end.y-p.dy)}
	if positions[0].reach>positions[1].reach {positions[0],positions[1]=positions[1],positions[0]}
	for _,p:=range positions{
		if ctx.Err()!=nil{return rollback(ctx.Err())}
		if p.reach<1 || p.reach>14 || math.Abs(p.reach-math.Round(p.reach))>1e-6 ||
			math.Abs(p.dx-math.Round(p.dx))>1e-6||math.Abs(p.dy-math.Round(p.dy))>1e-6||!pack.fits(ctx,second,p.dx,p.dy){continue}
		shift(c.entities,p.dx,p.dy,0)
		nodes:=append(append([]*placed(nil),a.entities...),c.entities...)
		probe:=&builder{all:nodes,policy:b.policy,models:b.models,setting:b.setting,generationCtx:ctx}
		index,err:=probe.newDenseRoutePortIndex(ctx);if err!=nil{return rollback(err)}
		env:=transportEnvironment{densePorts:index}
		for distance:=1;distance<=3;distance++ {
			firstBend:=vector{x:start.x+float64(distance)*dir.x,y:start.y+float64(distance)*dir.y,z:start.z}
			lastBend:=vector{x:route.end.a.x+float64(distance)*dir.x,y:route.end.a.y+float64(distance)*dir.y,z:start.z}
			path:=manhattan(start,firstBend,true)
			path=append(path,manhattan(firstBend,lastBend,false)[1:]...)
			path=append(path,manhattan(lastBend,route.end.a,true)[1:]...)
			if env.densePathClear(path,route.start,route.end){
				return b.commitJoinedRows(a,c,route,turn,nodes,path),true,nil
			}
		}
		normal.restore(local)
	}
	return rollback(nil)
}
