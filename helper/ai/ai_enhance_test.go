package ai

import (
	"strings"
	"testing"

	"DysonSphereBox/helper/quant"
)

func TestCommunityAliasesResolve(t *testing.T) {
	ds, err := quant.LoadVanillaDataset("Vanilla")
	if err != nil {
		t.Fatalf("load dataset: %v", err)
	}
	cases := map[string]string{
		"蓝糖": "电磁矩阵", "红糖": "能量矩阵", "黄糖": "结构矩阵", "紫糖": "信息矩阵", "绿糖": "引力矩阵", "白糖": "宇宙矩阵",
		"蓝棒": "液氢燃料棒", "绿棒": "氘核燃料棒", "黑棒": "反物质燃料棒",
		"卡晶": "卡西米尔晶体", "位面": "位面过滤器", "量子": "量子芯片", "超磁环": "超级磁场环", "小火箭": "小型运载火箭",
	}
	for alias, want := range cases {
		item, _ := searchItem(ds, alias)
		if item.Name != want {
			t.Errorf("alias %s => %q, want %q", alias, item.Name, want)
		}
	}
}

func TestOODPlanReturnsClearError(t *testing.T) {
	_, err := ParseAndMap(`{"targets":[],"rationale":"不是产线规划需求"}`, PlanRequest{Description: "戴森球计划怎么存档？"})
	if err == nil || !strings.Contains(err.Error(), "不是产线规划需求") {
		t.Fatalf("want clear non-planning error, got %v", err)
	}
}

func TestPromptMentionsAntiHallucinationAndAliasMapping(t *testing.T) {
	for _, want := range []string{"蓝糖→电磁矩阵", "黑棒→反物质燃料棒", "2000", "不是产线规划需求"} {
		if !strings.Contains(SystemPrompt, want) {
			t.Errorf("SystemPrompt missing %q", want)
		}
	}
}