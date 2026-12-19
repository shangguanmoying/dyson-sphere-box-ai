package build

// 文件职责：在工厂布线前，以实际物料端点的距离选择制造块的半周朝向。
// 已有跨块实体连接的块及物流塔保持原位。每次调整都重新检查真实端口净空及全厂包络。

import (
	"context"
	"math"
	"slices"
	"sort"
)

type hubOrientKey struct{}

type hubFacing struct {
	index int
	gain float64
	wires []denseSpatialWire
}

// hubWireMedian 给出当前姿态的两轴线长最优平移。两轴加权中位数只用于提议位置，碰撞与边界另查。
func hubWireMedian(wires []denseSpatialWire)(float64,float64) {
	type point struct {delta, weight float64}
	axes:=[2][]point{}
	total:=0.
	for _,wire:=range wires {
		p,q:=wire.moving.a,wire.fixed.a
		w:=wire.weight;if w<=0{w=1}
		total+=w
		axes[0]=append(axes[0],point{q.x-p.x,w})
		axes[1]=append(axes[1],point{q.y-p.y,w})
	}
	var median [2]float64
	for i,a:=range axes {
		sort.SliceStable(a,func(i,j int)bool{return a[i].delta<a[j].delta})
		sum:=0.
		for _,p:=range a {sum+=p.weight;if sum*2>=total {median[i]=math.Round(p.delta);break}}
	}
	return median[0],median[1]
}

func (b *builder) orientHubRows(ctx context.Context,units []denseSpatialUnit)error{
	if len(units)<3 || len(units)>256{return nil}
	owner:=make(map[*placed]int,len(b.all))
	locked:=make([]bool,len(units))
	neighbors:=make(map[*placed]bool,len(b.all))
	for i,unit:=range units {
		hasMachine:=false
		for _,p:=range unit.entities{
			owner[p]=i;neighbors[p]=true
			hasMachine=hasMachine||p.record.RecipeID>0
			locked[i]=locked[i]||surfaceIsStation(p.record.ItemID)
		}
		locked[i]=locked[i]||!hasMachine||unit.bent
	}
	if len(owner)!=len(b.all){return nil}
	for _,p:=range b.all{
		for _,other:=range []*placed{p.input,p.output}{
			if other==nil{continue}
			i,j:=owner[p],owner[other]
			if i!=j{locked[i],locked[j]=true,true}
		}
	}
	var choices []hubFacing
	for i,unit:=range units{
		if locked[i]{continue}
		for _,p:=range unit.entities {delete(neighbors,p)}
		wires:=b.denseSpatialUnitWires(unit,neighbors)
		for _,p:=range unit.entities {neighbors[p]=true}
		gain:=denseSpatialWireCost(wires,0,0)
		if gain>2{choices=append(choices,hubFacing{i,gain,wires})}
	}
	if len(choices)==0{return nil}
	sort.SliceStable(choices,func(i,j int)bool{return choices[i].gain>choices[j].gain})
	contours:=make([]packingContour,len(units))
	turns:=make([]int,len(units))
	for i,unit:=range units{
		if unit.row!=nil {turns[i]=unit.row.quarterTurns}
		shape,err:=b.denseSpatialContour(ctx,unit,turns[i])
		if err!=nil{return err}
		contours[i]=shape
	}
	globalLow,globalHigh:=bounds(b.all)
	area:=func(lo,hi vector)float64{return (math.Ceil(hi.x)-math.Floor(lo.x)+1)*(math.Ceil(hi.y)-math.Floor(lo.y)+1)}
	for _,choice:=range choices[:min(len(choices),18)]{
		if ctx.Err()!=nil{return ctx.Err()}
		i:=choice.index;unit:=units[i]
		probe:=&builder{all:unit.entities}
		prior:=probe.rememberNeighborPlacement([]denseSpatialUnit{unit})
		field:=&packingIndex{cells:make(map[[3]int][]int)}
		outLow,outHigh:=vector{x:math.Inf(1),y:math.Inf(1)},vector{x:math.Inf(-1),y:math.Inf(-1)}
		for j,other:=range contours{
			if j==i{continue}
			field.register(other,0,0)
			lo,hi:=bounds(units[j].entities)
			outLow.x,outLow.y=min(outLow.x,lo.x),min(outLow.y,lo.y)
			outHigh.x,outHigh.y=max(outHigh.x,hi.x),max(outHigh.y,hi.y)
		}
		first,last:=bounds(unit.entities)
		oldWire:=denseSpatialWireCost(choice.wires,0,0)
		winner,oldArea:=0.,area(globalLow,globalHigh)
		var bestShift vector
		bestTurn:=0
		for _,turn:=range []int{0,2}{
			prior.restore(probe)
			if turn!=0 {
				rotatePlacedQuarter(unit.entities,turn)
				shift(unit.entities,math.Round(first.x+last.x),math.Round(first.y+last.y),0)
			}
			lo,hi:=bounds(unit.entities)
			shape,err:=b.denseSpatialContour(ctx,unit,(turns[i]+turn)%4)
			if err!=nil{prior.restore(probe);return err}
			x,y:=hubWireMedian(choice.wires)
			for _,dx:=range hubShiftOptions(x){for _,dy:=range hubShiftOptions(y){
				a:=vector{x:min(outLow.x,lo.x+dx),y:min(outLow.y,lo.y+dy)}
				c:=vector{x:max(outHigh.x,hi.x+dx),y:max(outHigh.y,hi.y+dy)}
				if math.Floor(a.x)<math.Floor(globalLow.x)||math.Floor(a.y)<math.Floor(globalLow.y) ||
					math.Ceil(c.x)>math.Ceil(globalHigh.x)||math.Ceil(c.y)>math.Ceil(globalHigh.y){continue}
				w:=denseSpatialWireCost(choice.wires,dx,dy)
				if w>oldWire{continue}
				score:=(oldArea-area(a,c))+(oldWire-w)*b.policy.shape.PackingWireWeight
				if score>winner && field.fits(ctx,shape,dx,dy){
					winner,bestShift,bestTurn=score,vector{x:dx,y:dy},turn
				}
			}}
		}
		prior.restore(probe)
		if winner<=0{continue}
		if bestTurn!=0{
			rotatePlacedQuarter(unit.entities,bestTurn)
			bestShift.x+=math.Round(first.x+last.x);bestShift.y+=math.Round(first.y+last.y)
		}
		shift(unit.entities,bestShift.x,bestShift.y,0)
		turns[i]=(turns[i]+bestTurn)%4
		for _,row:=range unit.transportRows(){row.quarterTurns=(row.quarterTurns+bestTurn)%4}
		shape,err:=b.denseSpatialContour(ctx,unit,turns[i])
		if err!=nil {prior.restore(probe);return err}
		contours[i]=shape
		globalLow,globalHigh=bounds(b.all)
	}
	return ctx.Err()
}

func hubShiftOptions(to float64)[]float64{
	distance:=math.Abs(to)
	steps:=[]float64{0}
	for _,n:=range []float64{1,2,4,8,math.Round(distance/2),distance} {
		n=math.Copysign(n,to)
		if math.Abs(n)<=distance && !slices.Contains(steps,n){steps=append(steps,n)}
	}
	return steps
}
