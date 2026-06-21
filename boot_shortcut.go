package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const bootToWindowsDesktopURL = "https://github.com/Delil-A11yX/SteamOS-Boot-to-Windows-Shortcut/releases/download/V1.0/Boot_to_Windows.desktop"

type BootShortcutResult struct {
	OK          bool           `json:"ok"`
	DesktopPath string         `json:"desktopPath,omitempty"`
	Logs        []OperationLog `json:"logs"`
	Message     string         `json:"message,omitempty"`
}

func installBootToWindowsShortcut(ctx context.Context) (*BootShortcutResult, error) {
	result := &BootShortcutResult{}
	desktopDir, err := desktopDir()
	if err != nil {
		appendMessageLog(&result.Logs, "查找桌面", err.Error(), false)
		return result, nil
	}
	if err := os.MkdirAll(desktopDir, 0o755); err != nil {
		appendMessageLog(&result.Logs, "创建桌面目录", err.Error(), false)
		return result, nil
	}

	target := filepath.Join(desktopDir, "Boot_to_Windows.desktop")
	tmp, err := os.CreateTemp("", "boot-to-windows-*.desktop")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if err := downloadTo(ctx, bootToWindowsDesktopURL, tmp); err != nil {
		_ = tmp.Close()
		appendMessageLog(&result.Logs, "下载快捷方式", err.Error(), false)
		return result, nil
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	if err := os.Chmod(tmpPath, 0o755); err != nil {
		appendMessageLog(&result.Logs, "设置执行权限", err.Error(), false)
		return result, nil
	}
	if err := moveFile(tmpPath, target); err != nil {
		appendMessageLog(&result.Logs, "写入桌面", err.Error(), false)
		return result, nil
	}
	if err := os.Chmod(target, 0o755); err != nil {
		appendMessageLog(&result.Logs, "设置桌面文件权限", err.Error(), false)
		return result, nil
	}

	result.OK = true
	result.DesktopPath = target
	result.Message = "Boot to Windows 快捷方式已下载安装到桌面。"
	appendMessageLog(&result.Logs, "下载快捷方式", bootToWindowsDesktopURL, true)
	appendMessageLog(&result.Logs, "保存到桌面", target, true)
	return result, nil
}

func downloadTo(ctx context.Context, sourceURL string, dst io.Writer) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "on-the-go/"+version)
	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("下载失败 %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	written, err := io.Copy(dst, resp.Body)
	if err != nil {
		return err
	}
	if written == 0 {
		return fmt.Errorf("下载文件为空")
	}
	return nil
}

func desktopDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(home, "Desktop"), nil
	}
	if dir := parseXDGDesktopDir(home); dir != "" {
		return dir, nil
	}
	return filepath.Join(home, "Desktop"), nil
}

func parseXDGDesktopDir(home string) string {
	path := filepath.Join(home, ".config", "user-dirs.dirs")
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "XDG_DESKTOP_DIR=") {
			continue
		}
		value := strings.TrimPrefix(line, "XDG_DESKTOP_DIR=")
		value = strings.Trim(value, `"`)
		value = strings.ReplaceAll(value, "$HOME", home)
		if value != "" {
			return filepath.Clean(value)
		}
	}
	return ""
}

func moveFile(src string, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Remove(src)
}
