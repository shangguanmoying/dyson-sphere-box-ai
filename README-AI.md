# 戴森球盒子 AI 版（二次开发分支）

基于 DysonSphereBox 源码（MIT License，Copyright (c) 2026 DarkSKL）的二次开发分支。
本分支保留原项目求解器、布局、供电与蓝图编码核心，仅新增 / 优化以下部分：

## 新增与改动

1. **纯本地中文 AI 规划器**
   - `helper/ai/smallmodel.go`：内嵌 `llama-cli.exe` + GGUF 小模型，纯 CPU、不联网、无 API 密钥；首次使用释放到 `%LOCALAPPDATA%\DysonSphereBox\local_ai`。
   - `helper/ai/units.go`：时间单位关键词兜底换算（每秒 ×60、每小时 ÷60，避免“每秒产出10个”被当成 10/分钟）。
   - `service/ai/ai.go`：本地小模型主路径，失败回退内置规则解析 `LocalPlan`。
   - `frontend/src/components/dysonSphere/factory/ai-planner-panel.vue`：AI 规划面板（步骤、耗时、token 估算）。
   - 模型：`Qwen3-0.6B` 微调 → 词表裁剪 151936→9834 → GGUF Q5_K_M（约 305MB）；硬验证集 39/39。
   - 模型与 `llama-cli` 运行时体积较大，放在 Release 资产中，不提交到 Git；本地构建前请放到 `helper/ai/localassets/`，说明见该目录 `README.md`。
2. **蓝图生成器优化**
   - `helper/blueprint/build/generator/schemes/factory.yaml`：提高候选并行度（`largePlanParallel` 4→8 等）。
   - `helper/blueprint/build/generator/schemes/input.yaml`：`packingWireWeight` 2→3，布局更短更规整。
   - `cmd/bigrepro/main.go`：性能剖析与质量指标输出。

## 文档

- [`docs-ai/AI蓝图规划器改造说明.md`](docs-ai/AI蓝图规划器改造说明.md)
- [`docs-ai/改动记录.md`](docs-ai/改动记录.md)
- [`docs-ai/评测报告.md`](docs-ai/评测报告.md)

## 许可

原项目为 MIT License，详见根目录 `LICENSE`；本分支保留原作者版权声明。发布时请同时保留原项目许可证与署名。