package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

type RepairRequest struct {
	Label         string `json:"label"`
	RootPath      string `json:"rootPath"`
	AdminPassword string `json:"adminPassword"`
}

type RepairResult struct {
	OK               bool           `json:"ok"`
	Label            string         `json:"label"`
	RootPath         string         `json:"rootPath"`
	Disk             *DiskInfo      `json:"disk,omitempty"`
	MountPoint       string         `json:"mountPoint"`
	PolicyPath       string         `json:"policyPath"`
	FstabPath        string         `json:"fstabPath"`
	SteamInstruction string         `json:"steamInstruction"`
	Logs             []OperationLog `json:"logs"`
}

var allowActiveAuthAdminKeep = regexp.MustCompile(`(?m)(<allow_active>\s*)auth_admin_keep(\s*</allow_active>)`)

func runDiskRepair(ctx context.Context, req RepairRequest) (*RepairResult, error) {
	label := strings.TrimSpace(req.Label)
	if label == "" {
		label = "Game"
	}
	rootPath, err := normalizeRootPath(req.RootPath)
	if err != nil {
		return nil, err
	}

	result := &RepairResult{
		Label:      label,
		RootPath:   rootPath,
		MountPoint: mountPointForLabel(label),
		PolicyPath: rootJoin(rootPath, "usr/share/polkit-1/actions/org.freedesktop.UDisks2.policy"),
		FstabPath:  rootJoin(rootPath, "etc/fstab"),
		SteamInstruction: fmt.Sprintf(
			"打开 Steam，将 %s 添加到存储空间，并设置为默认驱动器。",
			mountPointForLabel(label),
		),
	}

	if runtime.GOOS != "linux" {
		appendMessageLog(&result.Logs, "运行环境", "掉盘修复只能在 Linux/SteamOS 上执行。", false)
		return result, nil
	}
	if strings.ContainsAny(label, "/\x00") {
		appendMessageLog(&result.Logs, "盘符名称", "盘符名称不能包含路径分隔符。", false)
		return result, nil
	}

	disks, err := listBlockDevices(ctx)
	if err != nil {
		appendMessageLog(&result.Logs, "查找磁盘", err.Error(), false)
		return result, nil
	}
	disk, ok := findDiskByLabel(disks, label)
	if !ok {
		appendMessageLog(&result.Logs, "查找磁盘", fmt.Sprintf("没有找到盘符名称为 %q 的分区。", label), false)
		return result, nil
	}
	result.Disk = &disk
	if strings.TrimSpace(disk.UUID) == "" {
		appendMessageLog(&result.Logs, "查找 UUID", fmt.Sprintf("%s 没有 UUID，无法写入 fstab。", disk.Path), false)
		return result, nil
	}
	appendMessageLog(&result.Logs, "查找磁盘", fmt.Sprintf("找到 %s，UUID=%s，文件系统=%s。", disk.Path, disk.UUID, disk.FSType), true)

	readonlyResult, readonlyErr := runPrivilegedCommand(ctx, req.AdminPassword, "steamos-readonly", "disable")
	appendCommandLog(&result.Logs, "关闭 SteamOS 只读模式", readonlyResult, readonlyErr == nil)
	if readonlyErr != nil {
		appendMessageLog(&result.Logs, "只读模式提示", "如果系统已经处于可写状态，这一步的错误可以忽略；后续写文件会继续验证权限。", true)
	}

	if ok := repairPolicyFile(ctx, req.AdminPassword, result.PolicyPath, &result.Logs); !ok {
		return result, nil
	}
	if ok := repairFstab(ctx, req.AdminPassword, result.FstabPath, disk.UUID, result.MountPoint, &result.Logs); !ok {
		return result, nil
	}

	mkdirPath := rootJoin(rootPath, strings.TrimPrefix(result.MountPoint, "/"))
	mkdirResult, mkdirErr := runPrivilegedCommand(ctx, req.AdminPassword, "mkdir", "-p", mkdirPath)
	appendCommandLog(&result.Logs, "创建挂载目录", mkdirResult, mkdirErr == nil)
	if mkdirErr != nil {
		appendMessageLog(&result.Logs, "创建挂载目录失败", mkdirErr.Error(), false)
		return result, nil
	}

	result.OK = true
	appendMessageLog(&result.Logs, "Steam 存储空间", result.SteamInstruction, true)
	return result, nil
}

func repairPolicyFile(ctx context.Context, password string, path string, logs *[]OperationLog) bool {
	content, err := readFileMaybePrivileged(ctx, password, path)
	if err != nil {
		appendMessageLog(logs, "读取 polkit 文件", err.Error(), false)
		return false
	}
	updated, replacements := updatePolicyContent(string(content))
	if replacements == 0 {
		appendMessageLog(logs, "修改 polkit 文件", "没有找到 auth_admin_keep，可能已经修复。", true)
		return true
	}
	if err := backupAndWritePrivileged(ctx, password, path, []byte(updated), logs); err != nil {
		appendMessageLog(logs, "写入 polkit 文件", err.Error(), false)
		return false
	}
	appendMessageLog(logs, "修改 polkit 文件", fmt.Sprintf("已替换 %d 处 allow_active。", replacements), true)
	return true
}

func repairFstab(ctx context.Context, password string, path string, uuid string, mountPoint string, logs *[]OperationLog) bool {
	content, err := readFileMaybePrivileged(ctx, password, path)
	if err != nil {
		appendMessageLog(logs, "读取 fstab", err.Error(), false)
		return false
	}
	updated, changed := updateFstabContent(string(content), uuid, mountPoint, "ntfs")
	if !changed {
		appendMessageLog(logs, "修改 fstab", "目标挂载项已存在，无需重复添加。", true)
		return true
	}
	if err := backupAndWritePrivileged(ctx, password, path, []byte(updated), logs); err != nil {
		appendMessageLog(logs, "写入 fstab", err.Error(), false)
		return false
	}
	appendMessageLog(logs, "修改 fstab", "已写入 NTFS 自动挂载项。", true)
	return true
}

func updatePolicyContent(content string) (string, int) {
	matches := allowActiveAuthAdminKeep.FindAllStringIndex(content, -1)
	if len(matches) == 0 {
		return content, 0
	}
	return allowActiveAuthAdminKeep.ReplaceAllString(content, `${1}yes${2}`), len(matches)
}

func updateFstabContent(content string, uuid string, mountPoint string, fsType string) (string, bool) {
	uuid = strings.TrimSpace(uuid)
	fsType = strings.TrimSpace(fsType)
	if fsType == "" {
		fsType = "ntfs"
	}
	desired := fstabLine(uuid, mountPoint, fsType)
	escapedMount := escapeFstabField(mountPoint)
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines)+1)
	replaced := false
	changed := false

	for i, line := range lines {
		if i == len(lines)-1 && line == "" {
			continue
		}
		if isMatchingFstabLine(line, uuid, escapedMount) {
			if !replaced {
				out = append(out, desired)
				replaced = true
				if line != desired {
					changed = true
				}
			} else {
				changed = true
			}
			continue
		}
		out = append(out, line)
	}

	if !replaced {
		out = append(out, desired)
		changed = true
	}
	updated := strings.Join(out, "\n") + "\n"
	if updated != content {
		changed = true
	}
	return updated, changed
}

func isMatchingFstabLine(line string, uuid string, escapedMount string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return false
	}
	fields := strings.Fields(trimmed)
	if len(fields) < 2 {
		return false
	}
	return fields[0] == "UUID="+uuid || fields[1] == escapedMount
}

func fstabLine(uuid string, mountPoint string, fsType string) string {
	return fmt.Sprintf("UUID=%s %s %s defaults,nofail 0 0", uuid, escapeFstabField(mountPoint), fsType)
}

func escapeFstabField(value string) string {
	replacer := strings.NewReplacer(
		`\`, `\134`,
		" ", `\040`,
		"\t", `\011`,
		"\n", `\012`,
	)
	return replacer.Replace(value)
}

func mountPointForLabel(label string) string {
	return filepath.Join("/run/media/deck", label)
}

func normalizeRootPath(root string) (string, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		root = "/"
	}
	if strings.ContainsRune(root, 0) {
		return "", fmt.Errorf("根路径包含无效字符")
	}
	if !filepath.IsAbs(root) {
		abs, err := filepath.Abs(root)
		if err != nil {
			return "", err
		}
		root = abs
	}
	return filepath.Clean(root), nil
}

func rootJoin(root string, rel string) string {
	rel = filepath.FromSlash(strings.TrimPrefix(rel, "/"))
	if root == string(filepath.Separator) {
		return string(filepath.Separator) + rel
	}
	return filepath.Join(root, rel)
}

func readFileMaybePrivileged(ctx context.Context, password string, path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		return data, nil
	}
	result, sudoErr := runPrivilegedCommand(ctx, password, "cat", path)
	if sudoErr != nil {
		return nil, fmt.Errorf("读取 %s 失败: %w", path, sudoErr)
	}
	return []byte(result.Stdout), nil
}

func backupAndWritePrivileged(ctx context.Context, password string, path string, content []byte, logs *[]OperationLog) error {
	backupPath := fmt.Sprintf("%s.on-the-go.%s.bak", path, time.Now().Format("20060102150405"))
	backupResult, backupErr := runPrivilegedCommand(ctx, password, "cp", "-a", path, backupPath)
	appendCommandLog(logs, "备份文件", backupResult, backupErr == nil)
	if backupErr != nil {
		return backupErr
	}

	tmp, err := os.CreateTemp("", "on-the-go-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	defer os.Remove(tmpPath)

	writeResult, writeErr := runPrivilegedCommand(ctx, password, "cp", tmpPath, path)
	appendCommandLog(logs, "写入文件", writeResult, writeErr == nil)
	return writeErr
}
