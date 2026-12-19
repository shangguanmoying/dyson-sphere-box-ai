package build

// 文件职责：在多机共享长轨完成接线后，裁掉首个投料点之前或末个取料点之后多余的裸带。
// 只删除无臂、塔、标记或规范路径引用的自由端。中间故障和有附件的路径仍由公共规则拒绝。

func (b *builder) trimMallUnusedEnds(){
	keep:=make(map[*placed]bool)
	for _,r:=range b.transportRoutes{
		keep[r.start],keep[r.end],keep[r.boundary],keep[r.routingEntry],keep[r.priorityInput]=true,true,true,true,true
		for _,path:=range [][]*placed{r.path,r.filters,r.sharedPath}{
			for _,p:=range path{keep[p]=true}
		}
	}
	for _,s:=range b.stationLinks {
		keep[s.head],keep[s.belt]=true,true
		for _,p:=range s.path{keep[p]=true}
	}
	previous:=make(map[*placed][]*placed)
	for _,p:=range b.all{
		if !surfaceIsBelt(p.record.ItemID) {
			keep[p.input],keep[p.output]=true,true
			continue
		}
		if p.input!=nil || p.output!=nil && !surfaceIsBelt(p.output.record.ItemID) || len(p.record.Parameters)>0{keep[p]=true}
		if p.output!=nil{previous[p.output]=append(previous[p.output],p)}
	}
	// 只进入已有流量轨的纯前缀或纯后缀，一条互不相关、整体漏核销的带链不会被掩盖。
	drop:=make(map[*placed]bool)
	for _,p:=range b.all{
		if !surfaceIsBelt(p.record.ItemID)||!keep[p]{continue}
		var prefix []*placed
		for current:=p;len(previous[current])==1;{
			prev:=previous[current][0]
			if keep[prev]||drop[prev]||!surfaceIsBelt(prev.record.ItemID){break}
			prefix=append(prefix,prev)
			current=prev
			if len(previous[current])==0{
				for _,start:=range prefix{drop[start]=true}
				break
			}
		}
		var tail []*placed
		for q:=p.output;q!=nil && !keep[q] && !drop[q] && len(previous[q])==1 && surfaceIsBelt(q.record.ItemID);q=q.output{
			tail=append(tail,q)
			if q.output==nil{
				for _,end:=range tail{drop[end]=true}
				p.output=nil
				p.record.OutputToSlot=0
				break
			}
		}
	}
	if len(drop)==0{return}
	b.all=keepBranchEntities(b.all,drop)
	for _,l:=range b.machineLines {l.all=keepBranchEntities(l.all,drop)}
}
