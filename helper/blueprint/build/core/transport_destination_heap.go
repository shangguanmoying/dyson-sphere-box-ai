package build

// 文件职责：以固定的路线代价、节点数下界、已走代价和插入顺序维护多目的地搜索堆。
// 同一条目在队列中只占一个位置。上下调整只搬动沿途节点并同步其索引。

func (q *transportDestinationQueue) pushDestination(node *transportPathNode) {
	at:=len(q.transportPathQueue)
	q.transportPathQueue=append(q.transportPathQueue,node)
	q.riseDestination(at,node)
}

func (q *transportDestinationQueue) popDestination() *transportPathNode {
	nodes:=q.transportPathQueue
	first:=nodes[0]
	last:=len(nodes)-1
	tail:=nodes[last]
	nodes[last]=nil
	q.transportPathQueue=nodes[:last]
	if last>0 {q.sinkDestination(0,tail)}
	first.index=-1
	return first
}

func (q *transportDestinationQueue) fixDestination(at int) {
	node:=q.transportPathQueue[at]
	if at>0 && destinationBefore(node,q.transportPathQueue[(at-1)/2]) {
		q.riseDestination(at,node)
	}else{
		q.sinkDestination(at,node)
	}
}

func (q *transportDestinationQueue) riseDestination(at int,node *transportPathNode) {
	nodes:=q.transportPathQueue
	for at>0 {
		parent:=(at-1)/2
		if !destinationBefore(node,nodes[parent]) {break}
		nodes[at]=nodes[parent]
		nodes[at].index=at
		at=parent
	}
	nodes[at],node.index=node,at
}

func (q *transportDestinationQueue) sinkDestination(at int,node *transportPathNode) {
	nodes:=q.transportPathQueue
	for at<len(nodes)/2 {
		child:=2*at+1
		if child+1<len(nodes) && destinationBefore(nodes[child+1],nodes[child]) {child++}
		if !destinationBefore(nodes[child],node){break}
		nodes[at]=nodes[child]
		nodes[at].index=at
		at=child
	}
	nodes[at],node.index=node,at
}
