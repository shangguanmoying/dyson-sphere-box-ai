package main

// 临时对比评测工具：对 planner-small-model 的验证集逐条调用内置离线规则解析 LocalPlan，
// 输出与模型预测同结构的 {desc, pred} JSONL，供 eval_rule.py 统一算分。不参与应用打包。

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"

	"DysonSphereBox/helper/ai"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: localeval <val.jsonl> <out.jsonl> [limit]")
		os.Exit(2)
	}
	in, err := os.Open(os.Args[1])
	if err != nil {
		panic(err)
	}
	defer in.Close()
	out, err := os.Create(os.Args[2])
	if err != nil {
		panic(err)
	}
	defer out.Close()
	limit := 200
	if len(os.Args) > 3 {
		fmt.Sscanf(os.Args[3], "%d", &limit)
	}
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	w := bufio.NewWriter(out)
	defer w.Flush()
	n := 0
	for sc.Scan() && n < limit {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var row struct {
			Desc string `json:"desc"`
		}
		if err := json.Unmarshal(line, &row); err != nil {
			continue
		}
		pred := map[string]any{"targets": []map[string]any{}, "supplies": []map[string]any{}}
		if res, err := ai.LocalPlan(ai.PlanRequest{Description: row.Desc}); err == nil && res != nil {
			targets := make([]map[string]any, 0, len(res.Suggestion.Targets))
			for _, t := range res.Suggestion.Targets {
				targets = append(targets, map[string]any{"itemName": t.Name, "ratePerMinute": t.RatePerMinute})
			}
			supplies := make([]map[string]any, 0, len(res.Suggestion.Supplies)+len(res.Suggestion.ExternalNames))
			for _, s := range res.Suggestion.Supplies {
				supplies = append(supplies, map[string]any{"itemName": s.Name, "ratePerMinute": s.RatePerMinute})
			}
			for _, name := range res.Suggestion.ExternalNames {
				supplies = append(supplies, map[string]any{"itemName": name, "ratePerMinute": 2000})
			}
			pred["targets"] = targets
			pred["supplies"] = supplies
			if res.Suggestion.Settings != nil {
				pred["settings"] = res.Suggestion.Settings
			}
		}
		rec := map[string]any{"desc": row.Desc, "pred": pred}
		b, _ := json.Marshal(rec)
		w.Write(b)
		w.WriteString("\n")
		n++
	}
	fmt.Printf("localeval done: %d\n", n)
}