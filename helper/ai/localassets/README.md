# localassets（本地 AI 模型与运行时，不提交到 Git）

本目录存放 `go:embed` 内嵌的本地推理运行时与模型，文件体积较大（约 327MiB），**不提交到 Git 仓库**：

- `llama-cli.exe` 与 8 个依赖 DLL（裁剪版 llama.cpp CPU 运行时，约 22.7MB）
- `model.gguf`：`Qwen3-0.6B-dyson` 轻量版（词表裁剪到 9834，GGUF Q5_K_M，319,442,880 字节）

## 获取方式

从项目的 GitHub/Gitee Releases 下载对应版本的模型压缩包，解压到本目录；或直接使用发布页提供的
`DysonSphereBox-AI.exe`（已内嵌上述文件，可以直接运行）。

## 本地开发

如果只需要编译界面/非 AI 部分，可先删除 `helper/ai/smallmodel.go` 中的 `//go:embed localassets`
相关引用或在本地放入任意占位文件；完整构建请把运行时与 `model.gguf` 放到本目录后再执行 `wails build`。