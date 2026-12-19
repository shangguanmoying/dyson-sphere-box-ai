# 戴森球盒子 · AI 蓝图规划器改造说明（B 路线：源码二次开发）

## 〇、当前形态（第 15 轮起：纯本地轻量小模型推理 + 更快更规整的蓝图生成器）

**已彻底移除网络大模型 API 功能**（删除 OpenAI 兼容客户端、接口地址 / API 密钥 / 模型名配置、设置弹窗与保存接口）；现在**不需要联网、不需要 API 密钥、不需要任何账号**，双击 exe 即用。

- **内置模型**：自训指令解析小模型 `Qwen3-0.6B-dyson` 轻量版（v11），词表由 151936 裁剪到 9834（只保留戴森球语料与常用中英文字符），再量化为 `GGUF Q5_K_M`（304.6MiB / 319,442,880 字节，较第 14 轮 Q4_K_M 378.4MiB 缩小 19.5%）；与裁剪后的 `llama.cpp` CPU 运行时（`llama-cli.exe` + 8 个 DLL，约 22.7MB）一起用 `go:embed` 内嵌进 `DysonSphereBox-AI.exe`（单文件约 486.5MiB，较第 14 轮缩小约 73.7MiB）。
- **推理方式**：纯 CPU、离线；上下文 2048、线程数 min(CPU核数, 12)（第 14 轮为 8）、贪心解码（`--temp 0`、无思考模式）；本机 39 条硬集平均 1.44s / p95 2.00s（旧 1.68s / 2.32s），固定单条复测旧约 2.2s → 新约 1.7s；低配电脑无需独显。
- **首次使用**：自动把内嵌运行时与模型释放到 `%LOCALAPPDATA%\DysonSphereBox\local_ai`（带版本标记 `qwen3-0.6b-dyson-pruned-v11-q5km-llama-b2` 与文件大小校验，版本变更自动覆盖旧缓存，之后不重复释放）；也支持环境变量 `DSBOX_LOCAL_AI_DIR` 指向外部目录调试。
- **兜底链路**：本地小模型不可用或输出无法映射时，自动回退内置规则解析 `LocalPlan`，并在警告与步骤中说明；两条路径最终都经 `OptimizePlanOutputs` 上下游副产物优化。
- **过程可观测**：继续保留「执行过程（步骤对话）」：解析需求 → 本地小模型推理（显示模型名、纯 CPU/不联网、约输入/输出 token 估算与耗时）→ 物品名匹配与校验 → 生成求解请求 → 上下游预检 → 回填 → 求解器推导配方链 → 生成蓝图；结果区显示总用时、token 估算与引擎名 `Qwen3-0.6B-dyson`。
- **时间单位关键词兜底（第 16 轮）**：`helper/ai/units.go` 在映射前按用户描述数字附近的关键词换算速率：“每秒 / 秒钟 / 秒产 / /秒 / /s / 10s” ×60，“每小时 / 小时 / /h / 时产 / 10h” ÷60，“每分钟 / /min” 不变；只换算原始数字与模型速率相等的条目（不重复换算已换算值，默认 2000 cap 外供哨兵不换算），并在 warnings 中说明。实测“每秒产出10个 能量矩阵” → 600/分钟。
- **精度验证**：裁剪 Q5_K_M 在 39 条人工硬验证集（32 条规划 + 7 条 OOD）上 **39/39（100%）**，规划 32/32、OOD 7/7、幻觉物品 0；回归 `val_v2` 前 200 **100%**、`val_v1` 前 200 **98.5%**（v9 为 99.5%）。裁剪版 Q4_K_M 为 38/39（一条“增产用三级，多产”误判 speed），因此最终采用 Q5_K_M。
- **蓝图生成器（第 15 轮）**：`factory.yaml` 将 `largePlanParallel` 4→8、`improve-production-packing.parallel` 3→6、`compare-short-belts.parallel` 2→4，候选与预算不变；`input.yaml` 将 `packingWireWeight` 2→3，让装箱阶段更偏向短线、规整的布局。实测 `bigrepro 10` 4.65s→3.68s（-20.9%）、`bigrepro 30` 19.10s→11.70s（-38.7%）、`bigrepro 60` 约 3m05s→1m58.5s；`30/min` 方案建筑 15193→13535、传送带 13833→12173、带长 18516→16852.6m、长宽比 1.451→1.207、空白率 0.289→0.255、跨层连接 1074→929（外接矩形面积 13066→13462，+3.0%，换来更方正、更紧凑、更少线的布局）。

## 一、目标

最初目标是在原开源工作台基础上接入 OpenAI 兼容大模型（DeepSeek / OpenAI / 通义等均可），让用户用自然语言描述产物和产量，AI 给出配方链建议，再由本机已有的量化求解器与蓝图生成器复核、出图；**第 14 轮起已改为上面第〇节的纯本地小模型方案**（以下三～七节保留为历史演进记录）。

**关键原则**：大模型只做"目标 / 配方链 / 原料"决策；物料平衡、机器台数、布局、蓝图编码全部沿用原软件的确定性算法，AI 不直接生成可放置蓝图。

## 二、链路架构

```
用户自然语言（"电磁矩阵 60/min，铁矿铜矿外供"）
        │
   前端 AI 面板（ai-planner-panel.vue）
        │  ai.Plan(PlanRequest)
        ▼
  service/ai（Wails 绑定，无 GetSettings/SaveSettings）
        │  本地主路径：helper/ai.CompleteLocal
        ▼
  内嵌 llama.cpp（llama-cli.exe）+ GGUF Q5_K_M 轻量小模型（Qwen3-0.6B-dyson，词表 9834）
        │  输出结构化 JSON（不联网、无 API 密钥）
        ▼
  helper/ai 映射层：用内置数据集校验物品名，未命中即丢弃并记入 warnings
        │  生成 quant.Request + 回填建议 suggestion（失败回退 LocalPlan 规则解析）
        ▼
  前端回填工作区（applyAiPlan）→ 现有 quant.Solve 防抖求解 → 现有蓝图生成器
```

## 三、改动清单

### 第 14 轮：删除网络 API、接入本地小模型
| 文件 | 变更 |
|---|---|
| `helper/ai/client.go` / `config.go` | **已删除**：OpenAI 兼容 HTTP 客户端、BaseURL/APIKey/Model/Enabled 配置与密钥读写 |
| `helper/ai/smallmodel.go` | **新增**：内嵌资源释放（`%LOCALAPPDATA%\DysonSphereBox\local_ai`）、调用 `llama-cli.exe` 本地 CPU 推理、JSON 提取、token 估算 |
| `helper/ai/proc_windows.go` / `proc_other.go` | **新增**：Windows 下隐藏子进程控制台窗口（跨平台编译兼容） |
| `helper/ai/localassets/` | **新增**：内嵌 `llama-cli.exe`、8 个依赖 DLL、`model.gguf`（Q4_K_M，约 378MB） |
| `service/ai/ai.go` | 删除 `GetSettings` / `SaveSettings`；`Plan` 主路径改为 `planWithLocalModel`（`engine: small_model`、模型 `Qwen3-0.6B-dyson`），失败回退 `LocalPlan` |
| `frontend/.../ai.ts` | 删除 `getAiSettings` / `saveAiSettings` / `AiSettings`，只保留 `planWithAi` |
| `frontend/.../ai-planner-panel.vue` | 删除右上角设置按钮、API 设置弹窗与密钥文案；改为纯本地推理说明；步骤/结果区展示本地小模型名、耗时与 token 估算 |
| `cmd/aieval/main.go` | 删除依赖已删客户端的 `checkUsageParsing`，保留 12 条端到端回放 |

### 第 15 轮（当前）：模型轻量化 + 提速、蓝图生成器并行与线长优化
| 文件 | 变更 |
|---|---|
| `planner-small-model/prune_vocab.py` | **新增**：词表裁剪（151936→9834），保留语料字符、CJK 常用单字、特殊 token 并补齐 BPE 合并祖先；同步切片嵌入权重 |
| `planner-small-model/model/Qwen3-0.6B-dyson-pruned`、`-pruned-v11` | 裁剪底模 + `data_v11`（v8+v9+新模板生成 2407 条，共 4465 条）LoRA 恢复微调并合并，硬集 39/39 |
| `planner-small-model/model/…-Q5_K_M.gguf` | 采用量化：319,442,880 字节（304.6MiB），硬集 39/39；同目录保留 Q4_K_M/Q4_K_S/Q5_K_S/Q6_K 候选与 f16 |
| `planner-small-model/eval_gguf_hard.py` | **新增**：用与客户端一致的 llama-cli 参数评测 GGUF 准确率、单条耗时与体积 |
| `llama_build/.../conversion/base.py` | 预分词器白名单支持 `DYSON_BPE_PRE` 环境变量覆盖（裁剪词表用 `qwen2` 转换） |
| `helper/ai/localassets/model.gguf` | 替换为裁剪 Q5_K_M；内嵌资源合计 343,247,808 字节 |
| `helper/ai/smallmodel.go` | 版本标记→`…pruned-v11-q5km-llama-b2`；显示名更新为轻量版；线程上限 8→12 |
| `frontend/.../ai-planner-panel.vue` | 文案更新为“轻量版 / 约 305MB / 词表裁剪 + Q5_K_M” |
| `helper/blueprint/build/generator/schemes/factory.yaml` | 并行度 `largePlanParallel` 4→8、`improve-production-packing.parallel` 3→6、`compare-short-belts.parallel` 2→4 |
| `helper/blueprint/build/generator/schemes/input.yaml` | `packingWireWeight` 2→3（优先更短、更规整的线） |
| `helper/blueprint/build/generator/README.md` | 同步 `packingWireWeight` 默认值与实测说明 |
| `cmd/bigrepro/main.go` | 增加 CPU profile 环境变量与 `metrics:` 质量指标输出 |

### 历史新增后端（Go，第 1~13 轮）
| 文件 | 职责 |
|---|---|
| `helper/ai/plan.go` | AI 请求 / 结果 / 回填建议的数据契约 |
| `helper/ai/mapper.go` | 提示词构造（外部大模型时代）、模型 JSON 解析、物品名数据集命中校验、映射为 `quant.Request` |
| `helper/ai/match.go` | 本地物品名检索：规范化 + 精确 + 别名同义词 + 双向包含逐级降级匹配；不联网、不靠模型记忆物品名 |
| `helper/ai/local.go` | 纯规则本地中文解析 `LocalPlan`（现作为小模型兜底） |
| `helper/ai/optimize.go` | 上下游副产物自动转交付 |
| `service/ai/ai.go` | Wails 服务：`Plan` / `PlanAndSolve`（历史曾有 `GetSettings` / `SaveSettings`，第 14 轮已删） |
| `service/ai/enter.go` | 服务组注册器 |
| `cmd/aieval/main.go` | 开发用端到端回放评测：预置 12 条典型需求的模型输出，跑 mapper → quant.Solve，验证别名命中、配方链推导与偏好落位 |

### 修改后端
- `service/enter.go`：导入并注册 `ai.ServiceGroup`。

### 新增前端
| 文件 | 职责 |
|---|---|
| `frontend/src/components/dysonSphere/factory/ai-planner-panel.vue` | AI 规划面板：需求描述框、偏好、设置弹窗、结果展示与回填按钮 |
| `frontend/src/pages/services/dysonSphere/ai.ts` | 前端服务封装与类型 |
| `frontend/wailsjs/go/ai/AIService.js` | Wails 运行时桥接（手写副本，重新生成会覆盖） |
| `frontend/wailsjs/go/ai/AIService.d.ts` | 桥接类型声明（手写副本） |

### 修改前端
- `frontend/src/composables/dysonSphere/useQuantWorkspace.ts`：新增 `applyAiPlan` 回填方法与 `AiPlanSuggestion` 类型。
- `frontend/src/pages/dysonSphere/blueprint-generator.vue`：顶栏新增「AI 规划」按钮与右侧抽屉面板。

## 四、已完成的验证

| 验证项 | 结果 |
|---|---|
| 后端 `go vet ./helper/ai/... ./service/ai/...` | 通过 |
| 后端 `go build ./...` | 通过（退出码 0） |
| 前端 `npm run typecheck`（vue-tsc） | 通过 |
| 前端 `npm run build`（Vite 生产构建） | 通过 |
| 端到端回放 `cmd/aieval`（12 条典型需求，mapper → quant.Solve） | 12 通过 / 0 失败，0 警告 |
| token 用量解析（本地假服务端：prompt 321 / completion 87 / total 408） | 通过，模型名与耗时正常回传 |

## 五、使用方式（打包后）

1. 打开「量化与蓝图」页，顶栏点「AI 规划」。
2. 右上角设置里填：
   - 接口地址：例如 `https://api.deepseek.com/v1`
   - 模型名：例如 `deepseek-chat`
   - API 密钥：你的 `sk-...`
   - 勾选启用。
3. 输入需求（如"电磁矩阵 60/min，铁矿铜矿外供"），点「生成规划建议」。
4. 核对目标 / 外供清单，点「回填到工作区」，由本机求解器自动计算并生成蓝图。

## 六、打包步骤（需要联网 + 完整工具链）

### 前置工具链
- Go 1.25+（本机已装 1.27.5）
- Node 18+ / npm（前端依赖已安装）
- Wails CLI：`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.0`

> 国内网络无需翻墙：`GOPROXY=https://goproxy.cn,direct`，`GOSUMDB=sum.golang.google.cn`。

### 开发 / 打包
```powershell
# 后端校验
go vet ./...
go build ./...

# 前端校验与构建
cd frontend
npm install
npm run typecheck
npm run build

# 桌面应用打包（Wails CLI 就绪后）
wails generate module
wails build
```
打包产物在 `build/bin/`。

### 本次实际产物
- 可执行文件：`D:\dsq-mod\DysonSphereBox-AI.exe`（159.2 MB，单文件，Windows x64）
- SHA256：`783F16F4C5A8F5C66C27FFB11C60B5F48147F24C0D697D6445F715D3C5D41ECC`
- 已实测：正常起窗、数据库与 AI 配置分组落地、后端蓝图链路无报错。
- 注意：程序为单实例锁，重复启动不会再开第二个窗口；运行中关闭旧实例后再启动新包。

### 本轮形态：图鉴浮层移除成就分类
- 蓝图规划不需要成就，浮层仅保留生产相关分类：物品 112、建筑 64、科技 200、战斗（黑雾标签）107、资源 22、配方 496；顶部搜索跨名称/英文名匹配，分类标签切换。
- 实体条目复用图鉴精灵图标；选中条目以「图标 + 单独词」标签展示，不带顿号，可单独移除；提交 AI 时标签词与自由描述合并进需求文本。
- 图鉴数据走前端离线 catalog；后端系统提示词保持精简，不下发长物品清单。
- **修复**：浮层物品网格原先截断只显示前 72 条，导致排在第 99–105 位的七种矩阵（电磁/能量/结构/信息/引力/宇宙/黑雾矩阵）看不到；已移除条数上限，全部条目在浮层内滚动浏览。
- **布局调整**：图鉴选中条目的「图标+词」标签从描述框外移到描述框内部顶部，标签与文本框同处一个圆角容器，标签在框内换行排列，可单独移除。
- **内联词条混排**：需求描述框改为可编辑内容区，图鉴词条作为句内彩色词插入光标位置，与普通文字在同一段文本流里混排（可在句子中间任意位置继续打字）；提交时抽取纯文本把词条名拼回连贯句子，避免 AI 把物品名说错。词条带图标、可单独 × 移除。
- **AI 面板右侧常驻**：AI 蓝图规划不再是点击弹出的抽屉，而是页面右侧 300px 常驻竖栏，进入量化与蓝图页即显示；工具栏「AI 规划」按钮改为切换展开/收起（展开态高亮），收起后画布自动占满宽度。纯求解模式与调试时间流模式均已适配。
- **词条矩形 UI**：内联词条为小号彩色圆角胶囊（与正文同行等高，图标 14px、无投影），左侧小图标格显示物品模型；按分类配色：物品蓝、建筑灰紫、科技紫、资源绿、配方橙、战斗红。词条样式走全局样式块（动态插入元素不带组件 scoped 属性）。
- **空值白屏修复**：AI 方案返回时若目标/外供/警告字段缺失，Wails 模型转换会回传 null，模板直接读 `.length` 会抛 `Cannot read properties of null` 触发异常边界白屏；前端已用计算属性兜底为空数组，后端 mapper 也把空切片初始化为空数组，从源头避免序列化成 null。
- **接口超时放宽**：HTTP 客户端与 service 上下文超时由 60/70 秒提高到 120 秒；超时错误单独识别并给出中文提示（模型繁忙或接口较慢），避免裸报 `context deadline exceeded`。
- **AI 全自动接管蓝图**：点击「生成蓝图」后，AI 出方案即自动回填工作区，并强制开启实时模式与蓝图联动，由现有求解器自动平衡物料、台数并生成蓝图，无需再手动点「回填到工作区」；提示词升级为让 AI 自主决策配方链与外供原料，仅布局/坐标/传送带等级仍由算法处理。
- **本地名称检索接管物品命中**：新增 `helper/ai/match.go`，物品名不再只做精确全等，而是按「精确 → 规范化全等 → 别名/同义词 → 双向包含」逐级降级匹配，覆盖原矿、加工件、电子件、七种矩阵的常见口语简称与旧译名；模型用别名/简称也能落到真实物品 ID，未命中才进 warnings。
- **配方链由后端求解器接管（不靠模型记忆）**：是否需要上游原料、原矿还是中间件，由现有 quant 求解器沿内置配方图自动反推整条上游链，AI 只负责自然语言理解与目标/外供决策，不背配方事实；因此不做本地自训小模型——数据集仅 177 物品/240 配方，配方关系是确定性查表/图遍历，模型记忆既不可靠也无训练样本。
- **AI 可选偏好接入求解器/布局**：模型输出可选 `settings` 字段（仅用户明确提到时输出）：`proliferator`（none 不喷涂 / speed 加速 / extra 额外产出）与 `proliferatorPoints`（1/2/4 点）、`beltLv`/`inserterLv`（1 普通 / 2 高速 / 3 极速）、`stackLabs`（研究站堆叠 1~15 层）、`density`（standard 标准 / dense 密铺）。后端逐项校验、越界自动夹紧并写入 warnings，同时写进 quant.Request 的 Settings 与 SchemeForRecipe；前端 `applyAiPlan` 回填到 `layout.beltLv`/`inserterLv`/`maxLays`、`density` 与喷涂模式（复用全局喷涂逻辑）。未提到的字段保持工作区当前值不变；面板结果区展示「偏好设置（已应用）」。提示词占位示例同步更新为「三级加速增产、极速传送带、密铺」。
- **配方选择权收回求解器**：系统提示词明确 AI 不输出配方、配方选择、中间产物与台数，只给目标/外供；mapper 不再写入 `ItemRecipeChoices`，求解器按内置配方表与成本权重自动推导整条链与最优配方。
- **外供缺省改为上限（cap）**：AI 的 supplies 未写 mode 时缺省 cap（按需取用、最多不超过该速率），避免模型把原矿速率估多导致「定量吃满」无解；只有用户明确说"吃满/全部用完"时才用 exact。未知 mode 自动按 cap 并记 warning。
- **端到端回放评测**：新增 `cmd/aieval`（不联网的 Go 小工具，预置 12 条典型需求的模型输出：别名/简称命中、中间件外供、多项外供、三级加速喷涂、不喷涂、额外产出+密铺+堆叠、多目标、全原矿外供等），跑 mapper → quant.Solve 全链路。实测 12/12 通过、0 警告：别名全部命中、配方链由求解器自动铺全、喷涂/堆叠/密度偏好正确落到请求与产线（如能量矩阵加速 10/10 条产线、太阳帆不喷涂 0 条）。另内置本地假服务端校验 Chat Completions 的 usage/model/耗时解析。
- **执行过程（步骤对话）+ token 用量 + 用时**：后端 `client.Complete` 改为返回 `Completion`（内容、实际模型名、`usage` 的 prompt/completion/total tokens、调用耗时），`service/ai.Plan` 汇总模型调用耗时、名称映射耗时与总耗时写入 `PlanResult`（`usage`/`elapsedMs`/`model`/`steps`），并把流程记录为步骤：解析需求 → 调用模型（含输入/输出 token、耗时）→ 物品名匹配与校验（目标/外供/警告数、耗时）→ 生成求解请求（偏好摘要）。前端 AI 面板新增「执行过程」时间线，继续追加本地步骤：回填工作区（写入的目标/外供/偏好）→ 求解器推导配方链（实时转圈，完成后显示产线数/设备台数/原料种数）→ 生成蓝图（实时进度文本，完成后显示建筑数），异常步骤标红；请求进行中显示「模型正在理解需求并生成方案… 已用时 x.x s」的实时计时；结果区展示「总用时 · 消耗 tokens（输入/输出）· 模型名」。接口未返回 usage 时显示「接口未返回 token 用量」。
- **上下游产出优化（副产物自动转交付）**：新增 `helper/ai/optimize.go` 的 `OptimizePlanOutputs`，在映射出 `quant.Request` 后先用本机求解器预检一次；若发现「持续过剩副产物」（如能量矩阵 60/min 仅给目标时，等离子精炼产氢会副产精炼油 240/min 持续过剩、界面红字阻塞产线），自动把这些本地正净产物追加进 `DeliverItemIDs` 重新求解并将结果回写 `Request` / `Suggestion.DeliverItemIDs`，前端 `applyAiPlan` 同步写入工作区交付目标（`pruneDeliverItemIds` 兜底裁剪）；步骤时间线追加「上下游产出预检 / 优化」并说明自动交付了哪些副产物、多少速率。外供物品与不可本地生产的物品不参与优化。
- **内置离线规则解析（免外部 AI API，即开即用）**：新增 `helper/ai/local.go` 的 `LocalPlan`，完全在本机用内置数据集 + 别名表 + 中文规则解析需求，不消耗 token、不联网：最长匹配扫描物品名/别名；按标点分句，连接词（和/与/、/跟/及/还有/以及/+/空格）相邻物品合并为一组；组后/组前关键词判定外供（外供/外购/外部供/供给/供应/提供/送过来/输入/靠外/直接给/采购…）与目标（生产/产出/制造/目标/造/做/产线/搓/合成/需要/想要…，缺省目标）；数字识别产量（`60/min`、`每分钟60个`、`/小时`、`/秒` 自动换算每分钟；排除 级/点/层/台/条/倍/组/% 等非产量数字），按最近距离归属物品；外供未写数量走不限量外部供给（`ExternalNames` → 工作区“外部供给”标记）；目标未写产量按 60/min 并给 warning；偏好关键词识别不喷涂/加速/额外产出、点数（N点、Mk.I/II/III、一/二/三级）、传送带与分拣器等级（极速/高速/普通、三级/二级/一级、蓝/绿/黄带）、密铺/标准布局、研究站堆叠层数；传送带/分拣器仅在无产量/目标语境时作为偏好词过滤，避免误当物品。解析结果复用 `sanitizePlanSettings` + `applyQuantSettings` 生成与在线路径同契约的 `PlanResult`（`engine: "local"`、`model: "内置离线规则解析"`、步骤与耗时齐全）。
- **自动分流与降级**：`service/ai.Plan` 改为已启用且填了密钥才调用模型；未配置时直接走本地解析；模型调用失败（网络/超时/鉴权/映射失败）时自动降级到本地解析，并在警告与步骤中标注「AI 接口调用失败，已改用本地离线解析：…」；两条路径最终都经过上下游产出优化。前端面板不再要求配置密钥才能点「生成蓝图」，未配置时提示「当前使用内置离线解析，即开即用、不消耗 token」，步骤与结果区显示「本地离线解析 · 不消耗 token / 引擎 本地离线解析」。
- **本机回归**：`cmd/bigrepro` 实测「宇宙矩阵 60/min（无外供）」求解 40 条产线 / 718 台设备、纯 CLI 生成成功（34137 个建筑）；已据此放宽大厂预算，见下条。
- **大方案生成前先询问用户（第 11 轮）**：AI 面板触发的流程中，求解结果达到 ≥600 台设备时不再直接开始生成，而是暂停并弹出「方案规模较大，先确认怎么生成」选择框：① 前面已有成品——勾选台数最多的中间产物（显示名称与台数）设为外部供给，不再计算其上游后重新求解生成；② 分星球/分厂——把某个中间产物作为唯一目标先单独生成独立蓝图，保存后再回来把同一项设为外供生成主计划；③ 降低产量——一键降到一半或四分之一；④ 仍然一次性完整生成。可点「暂不生成」关闭，面板保留提示条和「打开生成方式选项」入口；步骤时间线显示等待选择状态。每次重新生成或重新回填会重新评估规模。改动文件：`useQuantWorkspace.ts`（新增 `autoGenerateHold` 闸门与 `setAutoGenerateHold`/`resumeAutoGenerate`）、`ai-planner-panel.vue`（弹窗与选项处理、台数汇总、等待步骤与提示条）。
- **大厂蓝图生成超时修复（第 10 轮）**：
  - 现象：718 台设备的宇宙矩阵计划生成时报 `GEN_E_WORKFLOW` + 英文 `candidate local optimization deadline`，且 AI 面板步骤误显示上次的「完成：128 个建筑」。
  - 修复 1（错误映射）：`generator/run.go` `projectError` 增加 `workflow.IsCandidateDeadline(err)` 判断，错误链含候选局部超时的统一返回 `GEN_E_TIMEOUT`，由 `generation_feedback.go` 转成中文提示与可操作建议（降低产量 / 指定外供中间原料 / 拆小产线），不再暴露内部英文码。
  - 修复 2（放宽大厂预算）：`schemes/factory.yaml` 执行预算改为 `baseSeconds 300 / machinesPerBand 512 / extraSecondsPerBand 90 / maxSeconds 900`（718 台设备总预算由 240s → 390s），候选组时限 `improve-production-packing 12s→30s`、`packing-fallback 18s→40s`、`compare-short-belts 30s→60s`；`common.yaml` 单带尝试 `45s→75s`；`distributor.yaml` 恢复面 `25s→45s`；`station.yaml` 精修 `15s→30s`。方案 YAML 为 `go:embed` 内嵌，已重新编译生效。
  - 修复 3（步骤状态）：`ai-planner-panel.vue` `workspaceSteps` 在本次生成失败时优先显示红色错误步骤，不再用旧结果误报完成。
  - 验证：新预算下复现工具成功生成（3m05s / 34137 建筑）；`go build ./...`、`go vet`、`npm run typecheck`、`npm run build`、`wails build` 全部通过。
  - 完整历史与本轮改动见 `D:\dsq-mod\改动记录.md`（以后每次改动都追加到该文件）。（含「每分钟N个」句式、别名外供、定量外供、多目标、偏好识别、不覆盖喷涂、能量矩阵仅目标→副产物自动交付、串并联外供等）全部通过；原有 12 条模型回放 + token 解析 12/12 通过。

## 七、当前边界与后续可扩展项

- **数据集**：映射层默认用原版 `Vanilla` 数据集；若后续要支持模组配方，需在 mapper 中按数据集键加载对应数据集。
- **模型约束**：提示词要求只输出内置数据集存在的物品；未命中条目进入 warnings，不会伪造物品 ID。
- **已接入偏好**：喷涂模式与点数、传送带/分拣器等级、研究站堆叠、布局密度（标准/密铺）可由 AI 从描述中提取并回填；缺省不覆盖工作区当前值。
- **未接入**：AI 直接锁定配方台数、设备类型偏好、平面布局的每线机器数/方块宽度/合并方式、物流塔类开关；这些仍由用户在工作区手动选择。
- **隐私（第 14 轮更新）**：已移除全部网络 API 与密钥配置，不保存、不上传任何密钥与用户描述；推理全在本机完成。模型与运行时释放到 `%LOCALAPPDATA%\DysonSphereBox\local_ai`，不写入安装目录。
