package ai

import "testing"

func TestNormalizePlanRateUnits(t *testing.T) {
	cases := []struct {
		name string
		desc string
		in   float64
		want float64
	}{
		{"每秒产出前置", "每秒产出10个 能量矩阵", 10, 600},
		{"每秒后置", "能量矩阵每秒10个", 10, 600},
		{"每秒斜杠", "能量矩阵 10个/秒", 10, 600},
		{"每秒英文单位", "能量矩阵 10s", 10, 600},
		{"每分钟不变", "能量矩阵每分钟10个", 10, 10},
		{"每秒已换算不重复", "每秒产出10个 能量矩阵", 600, 600},
		{"每小时换算", "每小时产出600个 能量矩阵", 600, 10},
		{"每秒小数", "每秒产出1.5个 能量矩阵", 1.5, 90},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := aiPlan{Targets: []PlanTarget{{ItemName: "能量矩阵", RatePerMinute: tc.in}}}
			normalizePlanRateUnits(tc.desc, &plan)
			if plan.Targets[0].RatePerMinute != tc.want {
				t.Fatalf("desc=%q in=%v got=%v want=%v", tc.desc, tc.in, plan.Targets[0].RatePerMinute, tc.want)
			}
		})
	}
}

func TestNormalizePlanRateUnitsKeepsExplicitSupply(t *testing.T) {
	plan := aiPlan{
		Targets:  []PlanTarget{{ItemName: "能量矩阵", RatePerMinute: 10}},
		Supplies: []PlanSupply{{ItemName: "卡西米尔晶体", RatePerMinute: 3600}},
	}
	normalizePlanRateUnits("每秒产出10个能量矩阵，另外卡晶3600直接买进来", &plan)
	if plan.Targets[0].RatePerMinute != 600 {
		t.Fatalf("target got=%v want=600", plan.Targets[0].RatePerMinute)
	}
	if plan.Supplies[0].RatePerMinute != 3600 {
		t.Fatalf("supply should stay 3600, got=%v", plan.Supplies[0].RatePerMinute)
	}
}

func TestNormalizePlanRateUnitsKeepsDefaultCapSupply(t *testing.T) {
	plan := aiPlan{
		Targets:  []PlanTarget{{ItemName: "能量矩阵", RatePerMinute: 10}},
		Supplies: []PlanSupply{{ItemName: "卡西米尔晶体", RatePerMinute: 2000, Mode: "cap"}},
	}
	normalizePlanRateUnits("每秒产出10个能量矩阵，卡晶外供", &plan)
	if plan.Supplies[0].RatePerMinute != 2000 {
		t.Fatalf("default cap supply should stay 2000, got=%v", plan.Supplies[0].RatePerMinute)
	}
}

func TestParseAndMapPerSecondKeyword(t *testing.T) {
	content := `{"targets":[{"itemName":"能量矩阵","ratePerMinute":10}],"rationale":"生产能量矩阵 10/min"}`
	result, err := ParseAndMap(content, PlanRequest{Description: "每秒产出10个 能量矩阵"})
	if err != nil {
		t.Fatalf("ParseAndMap err=%v", err)
	}
	if len(result.Suggestion.Targets) != 1 || result.Suggestion.Targets[0].RatePerMinute != 600 {
		t.Fatalf("suggestion=%+v want rate 600", result.Suggestion.Targets)
	}
	if len(result.Warnings) == 0 {
		t.Fatalf("expected conversion warning")
	}
}