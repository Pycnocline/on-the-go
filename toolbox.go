package main

import (
	"context"
	"runtime"
)

const toolboxCommand = "curl -sL https://gitee.com/soforeve/plugin_patch/raw/master/install | sh -"

type ToolboxResult struct {
	OK     bool           `json:"ok"`
	Action string         `json:"action"`
	Logs   []OperationLog `json:"logs"`
}

func runToolboxCommand(ctx context.Context, action string) (*ToolboxResult, error) {
	result := &ToolboxResult{Action: action}
	if runtime.GOOS != "linux" {
		appendMessageLog(&result.Logs, "运行环境", "SteamOS 工具箱操作只能在 Linux/SteamOS 上执行。", false)
		return result, nil
	}

	title := "安装 SteamOS 工具箱"
	if action == "uninstall" {
		title = "卸载 SteamOS 工具箱"
	}
	appendMessageLog(&result.Logs, title, "使用当前用户执行安装脚本。", true)
	cmdResult, err := runCommand(ctx, "sh", "-c", toolboxCommand)
	appendCommandLog(&result.Logs, title, cmdResult, err == nil)
	if err != nil {
		appendMessageLog(&result.Logs, title+"失败", err.Error(), false)
		return result, nil
	}
	result.OK = true
	return result, nil
}
