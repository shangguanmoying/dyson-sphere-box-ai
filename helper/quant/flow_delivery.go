package quant

// 文件职责：按潜在闭环、其它内耗和出口配对勾选物品的净流；使用：规范图守恒校验后；边界：供需量由量化给定，外供仅作边界来源。

import (
	"context"
	"fmt"
	"sort"
)

// 分级职责：定义净流图消费端分级；使用：匹配和边元数据；边界：毛流机器回流由物理层处理，非分级边用零值。
const (
	// flowCoreTier 职责：标识可由同组本地生产支持的内耗；使用：最先保留闭环供给；边界：缺额可由其它来源补给。
	flowCoreTier = 1
	// flowInternalTier 职责：标识其它生产消耗；使用：核心需求之后配对；边界：始终先于出口。
	flowInternalTier = 2
	// flowExportTier 职责：标识目标或剩余端；使用：消耗本地及补给剩余；边界：目标端先于剩余端。
	flowExportTier = 3
)

// deliveryCompetition 职责：定位确有本地净产出且同时存在内耗和出口的显式勾选物品；使用：决定是否计算潜在关系；边界：普通原料、单一级别及旧意图走原配对。
func deliveryCompetition(selected []int, offers, needs map[int][]flowEndpoint, nodes map[string]FlowNode) map[int]bool {
	competing := make(map[int]bool, len(selected))
	for _, itemID := range selected {
		local, internal, export := false, false, false
		for _, offer := range offers[itemID] {
			local = local || nodes[offer.node].Kind == "production"
		}
		for _, need := range needs[itemID] {
			switch nodes[need.node].Kind {
			case "production":
				internal = true
			case "target-sink", "leftover-sink":
				export = true
			}
		}
		if local && internal && export {
			competing[itemID] = true
		}
	}
	return competing
}

// potentialFlowTopology 职责：从活跃产线的正净端口生成生产→物品→生产的潜在连接；使用：配对前推断闭环与缩并图距离；边界：边界供给和出口均不入图，不生成物品的供需全连接。
func potentialFlowTopology(ctx context.Context, items []int, offers, needs map[int][]flowEndpoint, nodes map[string]FlowNode) (flowTopology, error) {
	adj := map[string][]string{}
	ids := make([]string, 0, len(nodes)+len(items))
	for id, node := range nodes {
		if node.Kind == "production" {
			ids = append(ids, id)
		}
	}
	for _, itemID := range items {
		if err := ctx.Err(); err != nil {
			return flowTopology{}, err
		}
		itemNode := fmt.Sprintf("item:%d", itemID)
		ids = append(ids, itemNode)
		for _, offer := range offers[itemID] {
			if nodes[offer.node].Kind == "production" {
				adj[offer.node] = append(adj[offer.node], itemNode)
			}
		}
		for _, need := range needs[itemID] {
			if nodes[need.node].Kind == "production" {
				adj[itemNode] = append(adj[itemNode], need.node)
			}
		}
	}
	sort.Strings(ids)
	return analyzeFlowTopology(ctx, ids, adj)
}

// pairDeliveryFlow 职责：以稳定层级与生产语义顺序给消费端编号并分配供给；使用：同物品有厂内及出口竞争时；边界：所有端点的余额来自同一份有理数账。
// 逻辑流：1. 按潜在 SCC 找出核心消费端 => 2. 为各组保留同组本地产出 => 3. 按消费顺位分配其它本地来源、补给及出口。
func pairDeliveryFlow(graph *FlowGraph, itemID int, offers, needs []flowEndpoint, nodes map[string]FlowNode, topology flowTopology, sourcePriority func(flowEndpoint) int) {
	level := func(endpoint flowEndpoint) int {
		return topology.level[topology.member[endpoint.node]]
	}
	// 对同优先级的本地来源，选离消费端拓扑层级更近的上游来源。
	sort.SliceStable(offers, func(i, j int) bool {
		a, b := sourcePriority(offers[i]), sourcePriority(offers[j])
		if a != b {
			return a < b
		}
		return nodes[offers[i].node].Kind == "production" && level(offers[i]) > level(offers[j])
	})
	localByGroup := map[int][]flowEndpoint{}
	for _, offer := range offers {
		if nodes[offer.node].Kind == "production" {
			group := topology.member[offer.node]
			localByGroup[group] = append(localByGroup[group], offer)
		}
	}
	for i := range needs {
		group := topology.member[needs[i].node]
		switch {
		case nodes[needs[i].node].Kind != "production":
			needs[i].tier = flowExportTier
		case len(localByGroup[group]) > 0:
			needs[i].tier = flowCoreTier
		default:
			needs[i].tier = flowInternalTier
		}
	}
	sort.SliceStable(needs, func(i, j int) bool {
		if needs[i].tier != needs[j].tier {
			return needs[i].tier < needs[j].tier
		}
		return needs[i].tier != flowExportTier && level(needs[i]) < level(needs[j])
	})
	for i := range needs {
		needs[i].order = i + 1
		if needs[i].tier == flowCoreTier {
			group := topology.member[needs[i].node]
			localByGroup[group] = pairFlowEndpoints(graph, itemID, localByGroup[group], needs[i:i+1], nodes)
		}
	}
	pairFlowEndpoints(graph, itemID, offers, needs, nodes)
}

// pairFlowEndpoints 职责：沿调用方给定顺序分配精确供需并产生规范边；使用：旧配对、组内保留和分级补配共用；边界：原地扣减共享余额，返回尚可用于下次配对的供给尾部。
func pairFlowEndpoints(graph *FlowGraph, itemID int, offers, needs []flowEndpoint, nodes map[string]FlowNode) []flowEndpoint {
	oi, ni := 0, 0
	for oi < len(offers) && ni < len(needs) {
		offer, need := offers[oi], needs[ni]
		rate := ratMin(offer.rate, need.rate)
		if rate.Sign() > 0 {
			kind := "internal"
			switch {
			case nodes[offer.node].Kind != "production":
				kind = "external-input"
			case nodes[need.node].Kind == "target-sink":
				kind = "target-output"
			case nodes[need.node].Kind == "leftover-sink":
				kind = "leftover"
			}
			graph.Edges = append(graph.Edges, FlowEdge{
				ID:               fmt.Sprintf("flow:%d:%s>%s", itemID, offer.node, need.node),
				ItemID:           itemID,
				SourceNodeID:     offer.node,
				TargetNodeID:     need.node,
				RatePerMinute:    ratFloat64(rate),
				Exact:            exactFromRat(rate),
				FlowKind:         kind,
				ConsumptionTier:  need.tier,
				ConsumptionOrder: need.order,
			})
			offer.rate.Sub(offer.rate, rate)
			need.rate.Sub(need.rate, rate)
		}
		if offer.rate.Sign() == 0 {
			oi++
		}
		if need.rate.Sign() == 0 {
			ni++
		}
	}
	return offers[oi:]
}
