<div align="center">

# 🪐 戴森球盒子 · AI 版

**DysonSphereBox-AI —— 把「一句话」变成能直接用的戴森球蓝图**

[![Platform](https://img.shields.io/badge/Platform-Windows%2010%2F11-0078D4?logo=windows&logoColor=white)](https://github.com/shangguanmoying/dyson-sphere-box-ai)
[![Go](https://img.shields.io/badge/Go-1.25-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Wails](https://img.shields.io/badge/GUI-Wails%20v2-E34F26)](https://wails.io/)
[![Vue](https://img.shields.io/badge/Frontend-Vue%203-42B883?logo=vuedotjs&logoColor=white)](https://vuejs.org/)
[![AI](https://img.shields.io/badge/AI-Qwen3--0.6B%20%C2%B7%20%E7%BA%AF%E6%9C%AC%E5%9C%B0-8A2BE2)](https://github.com/shangguanmoying/dyson-sphere-box-ai)
[![License](https://img.shields.io/badge/License-MIT-2EA44F)](LICENSE)

</div>

---

## 📖 这是什么？

**戴森球盒子 AI 版** 是基于开源项目 [DysonSphereBox](https://gitee.com/Dark-Skl/dyson-sphere-box)（作者 DarkSKL，MIT License）的二次开发分支。

它保留了原项目的求解器、产线布局、供电与蓝图编码核心，并在此基础上加入了一块**完全本地运行的中文 AI 规划器**，同时对**蓝图生成器**做了性能与布局质量优化。

> 不联网、不要 API Key、不把蓝图想法传到云端 —— 输入「每分钟 120 个能量矩阵」，本地模型直接把它变成产线目标，再交给原项目的求解器生成蓝图。

---

## ✨ 核心亮点

### 🧠 纯本地中文 AI 规划器

- **一句话规划**：输入自然语言，例如  
  `紫矩阵 1200/分钟 + 卡晶 3600 直接买进 + 三级加速`  
  自动解析出目标物品、速率、外供与增产策略。
- **完全离线**：内嵌 `Qwen3-0.6B` 指令微调小模型 + `llama-cli.exe` 运行时，纯 CPU 推理，无网络请求、无 API Key。
- **为本任务轻量化**：词表由 151,936 裁剪至 9,834，再量化为 GGUF `Q5_K_M`，模型体积约 **305 MB**；加载后通过线程自适应控制提速。
- **可靠优先**：本地小模型失败时自动回退内置规则解析；硬验证集 **39 / 39** 通过，单条平均约 **1.4 秒**。
- **中文时间单位兜底**：支持「每秒 / 每小时 / 每分钟 / /s / /min / 10s」，例如「每秒产出 10 个 能量矩阵」→ **600 / 分钟**，并在界面显示换算提示。

### ⚡ 蓝图生成器优化

- **更高并行度**：候选搜索并行度提升（`largePlanParallel 4→8`、装箱改进 `3→6`、短带比较 `2→4`），不改变搜索预算与结果正确性。
- **滚动补位**：候选数超过并发槽时，快速失败者立刻让位给后续候选，慢候选不再阻塞整波。
- **更短更规整的布局**：`packingWireWeight 2→3`，装箱阶段优先选择线更短、更紧凑的方案。

实测（`cmd/bigrepro`，宇宙矩阵，标准模式）：

| 指标 | 10 / 分钟（旧 → 新） | 30 / 分钟（旧 → 新） |
|---|---|---|
| 生成耗时 | 4.65s → **3.68s（-20.9%）** | 19.10s → **11.70s（-38.7%）** |
| 建筑数 | 4854 → **4800** | 15193 → **13535（-10.9%）** |
| 传送带数 | 4373 → **4316** | 13833 → **12173（-12.0%）** |
| 总传送带长度 | 6064.2m → **5991.5m** | 18516.0m → **16852.6m（-9.0%）** |
| 长宽比 | 1.146 → 1.146 | 1.451 → **1.207（更方正）** |
| 空白率 | 0.245 → 0.249 | 0.289 → **0.255（更紧凑）** |
| 跨层连接 | 469 → **460** | 1074 → **929（-13.5%）** |

- `60 / 分钟` 超大型蓝图：约 **3 分 05 秒 → 1 分 58.5 秒（约 -36%）**，34137 个建筑成功出图。
- 验证：`go test ./helper/blueprint/...`、`go vet ./helper/ai ./service/ai ./cmd/aieval ./helper/blueprint/...`、`go run ./cmd/aieval`（12/12）、`npm run typecheck`、`wails build` 全部通过。

### 🧩 其余能力（继承自上游）

- 游戏目录与 BepInEx 检测、Thunderstore 模组市场与依赖安装
- 本地模组 / 蓝图 / 存档资源库与游戏目录同步
- Nebula 无头服务器开服、日志与流量监控
- 离线游戏图鉴、量化产线计算
- Three.js 戴森球首页、日夜主题、新手引导

---

## 🆚 和原版 DysonSphereBox 的区别

> 原版 DysonSphereBox **本身没有任何 AI 模块**：量化与蓝图页面是纯手动配置——自己选目标物品、产量、配方、设备、喷涂、外部供应等参数，再交给求解器计算并生成蓝图。本分支在原版基础上**新增了 AI 自然语言规划入口**，并优化了蓝图生成器；其余功能（模组市场、资源库、开服、图鉴、联机大厅、自动更新等）均继承自原版。

| 对比项 | 原版 DysonSphereBox | 这个 AI 版 |
|---|---|---|
| AI 自然语言规划 | **没有**，全部手动配置参数 | **全新增加**：输入中文短句，本地 `Qwen3-0.6B` 小模型解析为量化目标 |
| 使用方式 | 手动选择目标、速率、配方、设备、喷涂、外供等 | 保留原手动面板，同时多一个 AI 面板；解析结果可继续手动修改 |
| AI 联网 / 费用 | 不涉及 | 纯本地 CPU 推理，不联网、无 API Key、无 token 费用 |
| 时间单位 | 需用户自己换算成每分钟 | 增加中文单位兜底：「每秒 10 个」→ 600/分钟，并在界面提示 |
| 蓝图生成器 | 原始并行度与调度 | 提高并行度 + 候选滚动补位 + 调整线长权重，实测 10/min 快约 21%、30/min 快约 39%、60/min 约 3 分 05 秒 → 1 分 58 秒 |
| 蓝图布局 | 原始布局 | 30/min 实测建筑数 15193→13535、传送带 13833→12173、总带长 -9.0%、长宽比更方正；外接矩形面积略增约 3% |
| 程序体积 | 约 150MB 级（本机桌面版 156.8MB） | 约 **486.6MB**，内嵌约 305MB 模型与 llama 运行时 |
| 其他模块 | 模组市场、资源库、开服、图鉴、联机大厅、自动更新等 | 全部继承自原版，未重写这些模块 |

### ✅ 这个 AI 版的优点

- **多了一个「一句话生成方案」的入口**：不会算产线、不知道参数怎么填时，说一句中文即可得到目标方案，再进入原版量化求解与蓝图生成流程。
- **完全离线、零额外成本**：不需要配置 API Key，不上传需求描述，断网也能用。
- **不破坏原版手动能力**：AI 只是新增入口，原版量化面板、配方/设备/喷涂/外供设置都保留，解析不准可以手动改。
- **蓝图生成更快、布局更紧凑**：并行调度与线长权重优化，10 / 30 / 60 每分钟三档都有实测提速。
- **有规则兜底**：本地模型不可用或输出无法映射时，自动回退内置规则解析，避免流程卡死。

### ⚠️ 这个 AI 版的缺点

- **AI 模块是全新的**：原版量化与求解经过多版本迭代，AI 解析是本次新增，覆盖面主要靠训练语料与规则兜底；硬验证集 39/39 不代表任意说法都准确。
- **0.6B 小模型理解力有限**：适合中文短句、多目标、常见简称；很长很绕的句子、错别字、冷门物品或复杂约束可能解析偏，需要手动检查或改回手动面板。
- **程序明显更大**：486.6MB，比原版大三百多 MB；首次使用 AI 需把模型释放到本地缓存，会等待几秒。
- **更吃 CPU / 内存**：纯 CPU 推理，低配电脑在规划那几秒可能卡顿；原版没有这部分开销。
- **蓝图优化是调参与调度优化，不是重写求解器**：60/min 超大型蓝图仍需约 2 分钟，个别场景外接矩形面积略增。
- **没有云端大模型兜底**：网络 API 已移除，本地小模型理解不了时只能靠规则回退或手动配置。
- **与上游版本分叉**：原版后续更新时，AI 模块和蓝图参数改动需要手动合并，维护成本高于直接使用原版。
- **仅支持 Windows 桌面**；生成的蓝图仍需进入游戏验证实际摆放、碰撞和物流接驳。

---

## 📦 下载与体验

- **Releases**：在 GitHub 仓库的 [Releases](../../releases) 页面下载打包好的 `DysonSphereBox-AI.exe`。
- 程序为绿色便携版，双击即可运行。
- AI 模型与 `llama-cli` 运行时内嵌在发布版 exe 中，**首次使用 AI 规划时会自动释放到本地缓存目录**，无需手动安装。
- 仓库不包含 305MB 的模型文件；源码构建前请查看 [`helper/ai/localassets/README.md`](helper/ai/localassets/README.md)。

---

## 🚀 本地构建

前置：Windows 10/11、Go 1.25、Node.js、[Wails v2](https://wails.io/)、Python（仅重新训练模型时需要）。

```powershell
git clone https://github.com/shangguanmoying/dyson-sphere-box-ai.git
cd dyson-sphere-box-ai

# 1. 把本地 AI 模型与 llama-cli 运行时放到 helper/ai/localassets/
#    详见 helper/ai/localassets/README.md

# 2. 构建
wails build
```

---

## 📁 目录速览

```text
├─ helper/ai/                 # 本地 AI 规划器（小模型调用、单位换算、映射）
├─ helper/blueprint/          # 蓝图求解、布局与编码核心
│  └─ build/generator/schemes # 并行度与装箱权重等生成参数
├─ service/ai/                # AI 服务：本地主路径 + 规则回退
├─ frontend/                  # Vue 3 界面（含 AI 规划面板）
├─ cmd/                       # 辅助命令（bigrepro / aieval 等）
├─ docs-ai/                   # 改造说明、改动记录、评测报告
├─ README-AI.md               # AI 版简明说明
└─ README-上游原版.md          # 原项目完整 README
```

---

## 📚 文档

- [AI 蓝图规划器改造说明](docs-ai/AI蓝图规划器改造说明.md)
- [改动记录](docs-ai/改动记录.md)
- [模型评测报告](docs-ai/评测报告.md)
- [上游原版 README](README-上游原版.md)

---

## ⚖️ 致谢与许可

- 原项目 **DysonSphereBox** 作者：**DarkSKL**  
  原仓库：<https://gitee.com/Dark-Skl/dyson-sphere-box>
- 本项目基于原项目源码二次开发，遵循 **MIT License**，保留原作者版权声明，详见 [LICENSE](LICENSE)。
- 发布或再分发时请同时保留原项目许可证与署名。

<div align="center">

**如果这个项目对你有帮助，欢迎点一个 ⭐ Star 支持一下～**

</div>