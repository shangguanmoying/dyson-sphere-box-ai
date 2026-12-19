package system

// 文件职责：声明盒子在各托管平台上的仓库定位信息。
// 使用：更新器和星纪读取同一份清单，前端构建脚本读取原始 JSON。
// 边界：并发查询时，清单顺序用于同版本或同提交且其余比较条件相同时的平局裁决。

import (
	_ "embed"
	"encoding/json"
)

const (
	// RepositoryGitee 标识 Gitee 仓库；职责：选择 Gitee 适配器；使用：平台分发；边界：与清单 ID 一致。
	RepositoryGitee = "gitee"
	// RepositoryGitHub 标识 GitHub 仓库；职责：选择 GitHub 适配器；使用：平台分发；边界：与清单 ID 一致。
	RepositoryGitHub = "github"
)

// RepositoryChannel 是一个发布与历史来源；职责：定位仓库；使用：两种工作流共用；边界：分支只用于历史查询。
type RepositoryChannel struct {
	// ID 职责：标识平台；使用：选择适配器；边界：与已注册的平台标识匹配。
	ID string `json:"id"`
	// Owner 职责：定位仓库命名空间；使用：仓库 API 路径；边界：保留平台原始大小写。
	Owner string `json:"owner"`
	// Repo 职责：定位仓库名；使用：仓库 API 路径；边界：保留平台原始大小写。
	Repo string `json:"repo"`
	// Branch 职责：定位主分支；使用：星纪提交查询；边界：不指定 Release 标签。
	Branch string `json:"branch"`
}

// repositoryChannelsJSON 职责：内嵌仓库清单；使用：RepositoryChannels 解码；边界：正式版无需读取外部配置文件。
//
//go:embed repository-channels.json
var repositoryChannelsJSON []byte

// RepositoryChannels 返回仓库清单；职责：解码共用配置；使用：并发查询与平局排序；边界：解析失败交由调用方处理。
func RepositoryChannels() ([]RepositoryChannel, error) {
	var channels []RepositoryChannel
	err := json.Unmarshal(repositoryChannelsJSON, &channels)
	return channels, err
}
