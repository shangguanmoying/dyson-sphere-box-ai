// 临时复现工具：复刻“宇宙矩阵 60/min（无外供）”的大型蓝图生成，用于验证超时错误映射与预算调整。
// 使用：go run ./cmd/bigrepro [rate]；只读数据集、不写数据库、不修改任何用户文件。
package main

import (
	"context"
	"fmt"
	"os"
	"runtime/pprof"
	"sort"
	"strconv"
	"strings"
	"time"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build"
	"DysonSphereBox/helper/quant"
)

func main() {
	stopProfile := func() {}
	if profilePath := os.Getenv("BIGREPRO_CPUPROFILE"); profilePath != "" {
		if f, err := os.Create(profilePath); err == nil {
			_ = pprof.StartCPUProfile(f)
			stopProfile = func() { pprof.StopCPUProfile(); _ = f.Close() }
			defer stopProfile()
		}
	}
	rate := 60.0
	if len(os.Args) > 1 {
		if v, err := strconv.ParseFloat(os.Args[1], 64); err == nil {
			rate = v
		}
	}
	dataset, err := quant.LoadVanillaDataset("Vanilla")
	if err != nil {
		fmt.Println("load dataset:", err)
		os.Exit(1)
	}
	item, ok := dataset.ByName["宇宙矩阵"]
	if !ok {
		fmt.Println("宇宙矩阵 not found")
		os.Exit(1)
	}
	space := 1.0
	solveReq := quant.Request{
		Dataset:  "Vanilla",
		Targets:  []quant.Target{{ItemID: item.ID, RatePerMinute: rate, RateExact: strconv.FormatFloat(rate, 'g', -1, 64)}},
		Settings: quant.Settings{StackResearchLab: 3},
		Scheme:   quant.Scheme{CostWeight: quant.CostWeight{Space: &space}},
	}
	solveStart := time.Now()
	plan, err := quant.Solve(context.Background(), solveReq)
	if err != nil {
		fmt.Println("solve error:", err)
		os.Exit(1)
	}
	fmt.Printf("solved in %v: lines=%d machines=%d rawInputs=%d planId=%s\n", time.Since(solveStart).Round(time.Millisecond), len(plan.Productions), plan.MachineCount, len(plan.RawInputs), plan.PlanID)

	needPower := true
	genReq := build.Request{
		Plan:    plan,
		Mode:    1,
		Density: "standard",
		Setting: build.Setting{
			MaxMachineInALine: 15, BeltLv: 1, InserterLv: 1, MaxLays: 3, NeedPower: &needPower,
			MergeType: 2, StationInputPilerLevel: 1,
		},
		Name: fmt.Sprintf("宇宙矩阵 %.0f", rate),
		SurfaceLayout: &build.SurfaceLayout{
			Mode: "autoTropic", GridSegment: 200, ExpandAdjacent: true,
		},
	}
	started := time.Now()
	lastProgress := time.Time{}
	ctx := build.WithProgress(context.Background(), func(p build.Progress) {
		if p.Kind != "" && p.Kind != "phase" {
			return
		}
		if time.Since(lastProgress) < 2*time.Second {
			return
		}
		lastProgress = time.Now()
		fmt.Printf("[%6.1fs] %s\n", time.Since(started).Seconds(), p.Message)
	})
	result, err := build.Generate(ctx, genReq)
	if err != nil {
		fmt.Printf("generate FAILED after %v: %v\n", time.Since(started).Round(time.Second), err)
		if bpErr, ok := err.(*blueprint.Error); ok {
			fmt.Printf("code=%s message=%s\n", bpErr.Code, bpErr.Message)
		}
		stopProfile()
		os.Exit(2)
	}
	fmt.Printf("generate OK after %v: buildings=%d blueprintLen=%d\n", time.Since(started).Round(time.Millisecond), result.BuildingCount, len(result.Blueprint))
	if summary := result.LogisticsSummary; summary != nil {
		m := summary.Metrics
		fmt.Printf("metrics: area=%.1f aspect=%.3f shape=%.1f beltLen=%.1f belts=%d footprint=%.1f blank=%.3f internalBelt=%.1f crossLayer=%d lanes=%d inputs=%d\n",
			m.EnvelopeArea, m.EnvelopeAspectRatio, m.ShapeObjective, m.TotalBeltLengthMeters, m.BeltCount, m.FootprintArea, m.BlankRatio, m.InternalBeltLength, m.CrossLayerConnections, m.LaneCount, m.ExternalInputCount)
		fmt.Printf("candidates: budget=%d evaluated=%d rejected=%d diagnostics=%d\n", m.CandidateBudget, m.EvaluatedCandidates, m.RejectedCandidates, len(summary.SearchCandidates))
		for _, check := range summary.Checks {
			if strings.Contains(check.RuleID, "route") || strings.Contains(check.RuleID, "routing") {
				fmt.Printf("  check %s: %s\n", check.RuleID, check.Message)
			}
		}
		counts := map[string]int{}
		rejects := map[string]int{}
		for _, c := range summary.SearchCandidates {
			scope := c.Scope
			if !strings.Contains(scope, ".assemble") {
				scope = c.Stage
			}
			counts[scope+" "+c.Status]++
			if c.Status == "rejected" {
				reasons := c.Reason
				if len(reasons) > 80 {
					reasons = reasons[:80]
				}
				rejects[c.ErrorCode+" "+reasons]++
			}
		}
		keys := make([]string, 0, len(counts))
		for k := range counts {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Printf("  cand %s=%d\n", k, counts[k])
		}
		rkeys := make([]string, 0, len(rejects))
		for k := range rejects {
			rkeys = append(rkeys, k)
		}
		sort.Strings(rkeys)
		for i, k := range rkeys {
			if i >= 12 {
				fmt.Printf("  reject ... and %d more\n", len(rkeys)-i)
				break
			}
			fmt.Printf("  reject %s=%d\n", k, rejects[k])
		}
	}
}
