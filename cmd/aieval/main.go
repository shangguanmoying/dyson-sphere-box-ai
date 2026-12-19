// 临时评测工具：不联网，用预置的“模型典型输出”跑通 AI 映射层 -> quant 求解器的端到端回放。
// 使用：go run ./cmd/aieval；验证名称别名命中、缺省 cap 供给、配方链自动推导、可选偏好落到 quant.Request。
package main

import (
	"context"
	"fmt"
	"strings"

	"DysonSphereBox/helper/ai"
	"DysonSphereBox/helper/quant"
)

type evalCase struct {
	name     string
	desc     string
	response string
}

const rawSupply = `{"itemName":"铁矿","ratePerMinute":2000},{"itemName":"铜矿","ratePerMinute":2000},{"itemName":"硅石","ratePerMinute":2000},{"itemName":"钛石","ratePerMinute":2000},{"itemName":"石矿","ratePerMinute":2000},{"itemName":"煤矿","ratePerMinute":2000},{"itemName":"原油","ratePerMinute":2000},{"itemName":"水","ratePerMinute":2000},{"itemName":"可燃冰","ratePerMinute":2000}`

var cases = []evalCase{
	{
		name:     "电磁矩阵-别名与简称",
		desc:     "帮我做个每分钟60个电磁矩阵的产线，铁矿石和铜矿靠外部供应",
		response: `{"targets":[{"itemName":"磁矩阵","ratePerMinute":60}],"supplies":[{"itemName":"铁矿石","ratePerMinute":300},{"itemName":"铜矿","ratePerMinute":200}],"rationale":"电磁矩阵产线"}`,
	},
	{
		name:     "处理器-中间件外供",
		desc:     "处理器 120/min，铁块铜块外面送过来",
		response: `{"targets":[{"itemName":"处理器","ratePerMinute":120}],"supplies":[{"itemName":"铁块","ratePerMinute":600},{"itemName":"铜块","ratePerMinute":600},{"itemName":"高纯硅块","ratePerMinute":600}],"rationale":"处理器产线"}`,
	},
	{
		name:     "高纯硅块-原矿外供",
		desc:     "高纯硅块 240/min，硅石外供",
		response: `{"targets":[{"itemName":"高纯硅块","ratePerMinute":240}],"supplies":[{"itemName":"硅石","ratePerMinute":1200}],"rationale":"高纯硅块产线"}`,
	},
	{
		name:     "钛合金-多项外供",
		desc:     "钛合金 60/min，钛块钢材硫酸外供",
		response: `{"targets":[{"itemName":"钛合金","ratePerMinute":60}],"supplies":[{"itemName":"钛块","ratePerMinute":600},{"itemName":"钢材","ratePerMinute":600},{"itemName":"硫酸","ratePerMinute":600}],"rationale":"钛合金产线"}`,
	},
	{
		name:     "空间翘曲器-高阶外供",
		desc:     "造 30/min 的空间翘曲器，引力透镜和量子芯片外供",
		response: `{"targets":[{"itemName":"空间翘曲器","ratePerMinute":30}],"supplies":[{"itemName":"引力透镜","ratePerMinute":200},{"itemName":"量子芯片","ratePerMinute":200}],"rationale":"翘曲器产线"}`,
	},
	{
		name:     "结构矩阵-外供钛晶石金刚石",
		desc:     "结构矩阵 30/min，钛晶石和金刚石外供",
		response: `{"targets":[{"itemName":"结构矩阵","ratePerMinute":30}],"supplies":[{"itemName":"钛晶石","ratePerMinute":300},{"itemName":"金刚石","ratePerMinute":300}],"rationale":"结构矩阵产线"}`,
	},
	{
		name:     "能量矩阵-三级加速喷涂+极速传送带",
		desc:     "能量矩阵 60/min，高能石墨和氢外供，升级到三级加速增产，用极速传送带和极速分拣器",
		response: `{"targets":[{"itemName":"能量矩阵","ratePerMinute":60}],"supplies":[{"itemName":"高能石墨","ratePerMinute":300},{"itemName":"氢","ratePerMinute":600}],"settings":{"proliferator":"speed","proliferatorPoints":4,"beltLv":3,"inserterLv":3},"rationale":"能量矩阵产线，三级加速"}`,
	},
	{
		name:     "太阳帆-不喷涂",
		desc:     "太阳帆 120/min，石墨烯和光子合并器外供，不用喷涂",
		response: `{"targets":[{"itemName":"太阳帆","ratePerMinute":120}],"supplies":[{"itemName":"石墨烯","ratePerMinute":600},{"itemName":"光子合并器","ratePerMinute":600}],"settings":{"proliferator":"none"},"rationale":"太阳帆产线"}`,
	},
	{
		name:     "氘核燃料棒-额外产出+密铺+堆叠5层",
		desc:     "氘核燃料棒 30/min，重氢和钛合金外供，密铺布局，研究站堆叠 5 层",
		response: `{"targets":[{"itemName":"氘核燃料棒","ratePerMinute":30}],"supplies":[{"itemName":"重氢","ratePerMinute":1200},{"itemName":"钛合金","ratePerMinute":600},{"itemName":"超级磁场环","ratePerMinute":600}],"settings":{"proliferator":"extra","proliferatorPoints":4,"stackLabs":5,"density":"dense"},"rationale":"氘棒产线"}`,
	},
	{
		name:     "引力矩阵-多目标",
		desc:     "引力矩阵 30/min，同时要 60/min 的粒子宽带，引力透镜外供",
		response: `{"targets":[{"itemName":"引力矩阵","ratePerMinute":30},{"itemName":"粒子宽带","ratePerMinute":60}],"supplies":[{"itemName":"引力透镜","ratePerMinute":300},{"itemName":"奇异物质","ratePerMinute":300}],"rationale":"双目标产线"}`,
	},
	{
		name:     "宇宙矩阵-全原矿外供",
		desc:     "宇宙矩阵 10/min，基础原矿都可以外供，用四级额外产出",
		response: `{"targets":[{"itemName":"宇宙矩阵","ratePerMinute":10}],"supplies":[` + rawSupply + `],"settings":{"proliferator":"extra","proliferatorPoints":4},"rationale":"宇宙矩阵全链"}`,
	},
	{
		name:     "氢燃料棒-不指定喷涂不覆盖",
		desc:     "液氢燃料棒 60/min，重氢和钛块外供",
		response: `{"targets":[{"itemName":"液氢燃料棒","ratePerMinute":60}],"supplies":[{"itemName":"重氢","ratePerMinute":1200},{"itemName":"钛块","ratePerMinute":600},{"itemName":"超级磁场环","ratePerMinute":600}],"rationale":"液氢燃料棒产线"}`,
	},
}

func main() {
	checkLocalPlans()
	passed, failed := 0, 0
	for _, tc := range cases {
		res, err := ai.ParseAndMap(tc.response, ai.PlanRequest{Description: tc.desc})
		if err != nil {
			failed++
			fmt.Printf("[FAIL] %s | 映射失败: %v\n", tc.name, err)
			continue
		}
		req, ok := res.Request.(quant.Request)
		if !ok {
			failed++
			fmt.Printf("[FAIL] %s | Request 类型异常\n", tc.name)
			continue
		}
		solved, sErr := quant.Solve(context.Background(), req)
		if sErr != nil {
			failed++
			fmt.Printf("[FAIL] %s | 求解失败: %v | warnings=%v\n", tc.name, sErr, res.Warnings)
			continue
		}
		// 检查偏好是否落到请求与求解结果。
		notes := []string{}
		if res.Suggestion.Settings != nil {
			s := res.Suggestion.Settings
			notes = append(notes, fmt.Sprintf("settings=%+v", *s))
		}
		if req.Settings.StackResearchLab > 0 {
			notes = append(notes, fmt.Sprintf("stack=%.0f", req.Settings.StackResearchLab))
		}
		sprayed := 0
		for _, p := range solved.Productions {
			if p.ProliferatorMode != 0 {
				sprayed++
			}
		}
		if sprayed > 0 {
			notes = append(notes, fmt.Sprintf("喷涂产线=%d/%d", sprayed, len(solved.Productions)))
		}
		passed++
		rawNames := []string{}
		for _, r := range solved.RawInputs {
			rawNames = append(rawNames, fmt.Sprintf("%s %.0f", r.Name, r.RatePerMinute))
		}
		fmt.Printf("[PASS] %s | 目标=%s | 台数=%d | 原料={%s} | warnings=%v | %s\n",
			tc.name, strings.Join(res.MatchedTargets, ","), solved.MachineCount, strings.Join(rawNames, "；"), res.Warnings, strings.Join(notes, " "))
	}
	fmt.Printf("\n合计: %d 通过 / %d 失败\n", passed, failed)
}

// checkLocalPlans 职责：验证不依赖外部模型的本地中文解析与“上下游副产物自动交付”；使用：离线回归。
func checkLocalPlans() {
	type localCase struct {
		name        string
		desc        string
		wantTarget  map[string]float64
		wantExt     []string
		wantSupply  map[string]float64
		wantDeliver bool
		check       func(*ai.PlanResult) string
	}
	all := []localCase{
		{
			name:       "本地-电磁矩阵60+铁矿铜矿外供(别名/不限量)",
			desc:       "电磁矩阵 60/分钟，铁矿石和铜矿外供",
			wantTarget: map[string]float64{"电磁矩阵": 60},
			wantExt:    []string{"铁矿", "铜矿"},
		},
		{
			name:       "本地-每分钟N个句式+外供无产量",
			desc:       "帮我做个每分钟60个电磁矩阵的产线，铁矿石和铜矿靠外部供应",
			wantTarget: map[string]float64{"电磁矩阵": 60},
			wantExt:    []string{"铁矿", "铜矿"},
		},
		{
			name:        "本地-能量矩阵60仅目标→精炼油自动交付",
			desc:        "能量矩阵 60/min",
			wantTarget:  map[string]float64{"能量矩阵": 60},
			wantDeliver: true,
		},
		{
			name:       "本地-三级加速+极速传送带分拣器",
			desc:       "能量矩阵 60/min，高能石墨和氢外供，三级加速增产，用极速传送带和极速分拣器",
			wantTarget: map[string]float64{"能量矩阵": 60},
			wantExt:    []string{"高能石墨", "氢"},
			check: func(res *ai.PlanResult) string {
				s := res.Suggestion.Settings
				if s == nil || s.Proliferator != "speed" || s.ProliferatorPoints != 4 || s.BeltLv != 3 || s.InserterLv != 3 {
					return fmt.Sprintf("偏好不符: %+v", s)
				}
				return ""
			},
		},
		{
			name:       "本地-太阳帆不喷涂",
			desc:       "太阳帆 120/min，石墨烯和光子合并器外供，不用喷涂",
			wantTarget: map[string]float64{"太阳帆": 120},
			wantExt:    []string{"石墨烯", "光子合并器"},
			check: func(res *ai.PlanResult) string {
				if res.Suggestion.Settings == nil || res.Suggestion.Settings.Proliferator != "none" {
					return fmt.Sprintf("偏好不符: %+v", res.Suggestion.Settings)
				}
				return ""
			},
		},
		{
			name:       "本地-氘核燃料棒密铺+堆叠5层",
			desc:       "氘核燃料棒 30/min，重氢和钛合金外供，密铺布局，研究站堆叠 5 层",
			wantTarget: map[string]float64{"氘核燃料棒": 30},
			wantExt:    []string{"重氢", "钛合金"},
			check: func(res *ai.PlanResult) string {
				s := res.Suggestion.Settings
				if s == nil || s.Density != "dense" || s.StackLabs != 5 {
					return fmt.Sprintf("偏好不符: %+v", s)
				}
				return ""
			},
		},
		{
			name:       "本地-双目标",
			desc:       "引力矩阵 30/min，同时要 60/min 的粒子宽带，引力透镜外供",
			wantTarget: map[string]float64{"引力矩阵": 30, "粒子宽带": 60},
			wantExt:    []string{"引力透镜"},
		},
		{
			name:       "本地-串并联外供",
			desc:       "处理器 120/min，铁块铜块外面送过来",
			wantTarget: map[string]float64{"处理器": 120},
			wantExt:    []string{"铁块", "铜块"},
		},
		{
			name:       "本地-产量外供(带数字)",
			desc:       "太阳帆 120/min，石墨烯 600/min 和光子合并器 300/min 外供",
			wantTarget: map[string]float64{"太阳帆": 120},
			wantSupply: map[string]float64{"石墨烯": 600, "光子合并器": 300},
		},
		{
			name:       "本地-液氢燃料棒不覆盖喷涂",
			desc:       "液氢燃料棒 60/min，重氢和钛块外供",
			wantTarget: map[string]float64{"液氢燃料棒": 60},
			wantExt:    []string{"重氢", "钛块"},
			check: func(res *ai.PlanResult) string {
				if res.Suggestion.Settings != nil {
					return fmt.Sprintf("不应输出偏好: %+v", res.Suggestion.Settings)
				}
				return ""
			},
		},
	}

	passed, failed := 0, 0
	fail := func(name, reason string) {
		failed++
		fmt.Printf("[FAIL] %s | %s\n", name, reason)
	}
	for _, tc := range all {
		res, err := ai.LocalPlan(ai.PlanRequest{Description: tc.desc})
		if err != nil {
			fail(tc.name, "本地解析失败: "+err.Error())
			continue
		}
		ai.OptimizePlanOutputs(res)
		req, ok := res.Request.(quant.Request)
		if !ok {
			fail(tc.name, "Request 类型异常")
			continue
		}
		// 目标校验
		gotTargets := map[string]float64{}
		for _, t := range res.Suggestion.Targets {
			gotTargets[t.Name] = t.RatePerMinute
		}
		bad := ""
		for name, rate := range tc.wantTarget {
			if got, ok := gotTargets[name]; !ok || got < rate-0.01 || got > rate+0.01 {
				bad = fmt.Sprintf("目标不符: want %s=%.2f got=%v", name, rate, gotTargets)
				break
			}
		}
		if bad == "" && len(gotTargets) != len(tc.wantTarget) {
			bad = fmt.Sprintf("目标数量不符: want %d got=%v", len(tc.wantTarget), gotTargets)
		}
		// 外供校验
		if bad == "" {
			extSet := map[string]bool{}
			for _, n := range res.Suggestion.ExternalNames {
				extSet[n] = true
			}
			for _, n := range tc.wantExt {
				if !extSet[n] {
					bad = fmt.Sprintf("外供缺少 %s（got=%v）", n, res.Suggestion.ExternalNames)
					break
				}
			}
		}
		if bad == "" {
			gotSupplies := map[string]float64{}
			for _, s := range res.Suggestion.Supplies {
				gotSupplies[s.Name] = s.RatePerMinute
			}
			for name, rate := range tc.wantSupply {
				if got, ok := gotSupplies[name]; !ok || got < rate-0.01 || got > rate+0.01 {
					bad = fmt.Sprintf("外供产量不符: want %s=%.2f got=%v", name, rate, gotSupplies)
					break
				}
			}
		}
		if bad == "" && tc.wantDeliver && len(res.Suggestion.DeliverItemIDs) == 0 {
			bad = "未检测到持续过剩副产物（期望自动设为交付目标）"
		}
		if bad == "" && tc.check != nil {
			bad = tc.check(res)
		}
		if bad == "" {
			if _, sErr := quant.Solve(context.Background(), req); sErr != nil {
				bad = "求解失败: " + sErr.Error()
			}
		}
		if bad != "" {
			fail(tc.name, bad)
			continue
		}
		passed++
		ext := "-"
		if len(res.Suggestion.ExternalNames) > 0 {
			ext = strings.Join(res.Suggestion.ExternalNames, ",")
		}
		supplyNotes := []string{}
		for _, s := range res.Suggestion.Supplies {
			supplyNotes = append(supplyNotes, fmt.Sprintf("%s %.0f", s.Name, s.RatePerMinute))
		}
		settingsNote := "-"
		if res.Suggestion.Settings != nil {
			settingsNote = fmt.Sprintf("%+v", *res.Suggestion.Settings)
		}
		deliverNote := "-"
		if len(res.Suggestion.DeliverItemIDs) > 0 {
			deliverNote = fmt.Sprintf("%v", res.Suggestion.DeliverItemIDs)
		}
		fmt.Printf("[PASS] %s | 目标=%s | 不限量外供=%s | 定量外供=[%s] | 交付优化=%s | 步骤=%d | 偏好=%s\n",
			tc.name, strings.Join(res.MatchedTargets, ","), ext, strings.Join(supplyNotes, "；"), deliverNote, len(res.Steps), settingsNote)
	}
	fmt.Printf("本地解析合计: %d 通过 / %d 失败\n\n", passed, failed)
}
