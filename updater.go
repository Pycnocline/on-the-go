package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var errNoLatestRelease = errors.New("no latest release")

type githubRelease struct {
	TagName string        `json:"tag_name"`
	HTMLURL string        `json:"html_url"`
	Assets  []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type UpdateCheckResult struct {
	OK              bool         `json:"ok"`
	Configured      bool         `json:"configured"`
	CurrentVersion  string       `json:"currentVersion"`
	LatestVersion   string       `json:"latestVersion,omitempty"`
	UpdateAvailable bool         `json:"updateAvailable"`
	ReleaseURL      string       `json:"releaseUrl,omitempty"`
	Asset           *githubAsset `json:"asset,omitempty"`
	Message         string       `json:"message"`
}

type UpdateInstallResult struct {
	OK      bool              `json:"ok"`
	Check   UpdateCheckResult `json:"check"`
	Logs    []OperationLog    `json:"logs"`
	Message string            `json:"message"`
}

func checkForUpdate(ctx context.Context, cfg Config) (UpdateCheckResult, error) {
	result := UpdateCheckResult{
		CurrentVersion: version,
		Configured:     cfg.RepoOwner != "" && cfg.RepoName != "",
	}
	if !result.Configured {
		result.Message = "GitHub 仓库还没有配置；项目上传后填写 owner/repo 即可启用更新。"
		return result, nil
	}

	release, err := fetchLatestRelease(ctx, cfg)
	if err != nil {
		if errors.Is(err, errNoLatestRelease) {
			result.OK = true
			result.Message = "仓库已配置，但还没有可用 Release。发布首个 Release 后即可更新。"
			return result, nil
		}
		return result, err
	}
	result.OK = true
	result.LatestVersion = release.TagName
	result.ReleaseURL = release.HTMLURL
	result.UpdateAvailable = updateAvailable(release.TagName, version)
	if asset, ok := selectReleaseAssetFor(release.Assets, release.TagName, runtime.GOOS, runtime.GOARCH); ok {
		result.Asset = &asset
	} else {
		result.Message = "找到 Release，但没有匹配当前平台的单文件二进制资产。"
		return result, nil
	}
	if result.UpdateAvailable {
		result.Message = "发现可用更新。"
	} else {
		result.Message = "当前已经是最新版本。"
	}
	return result, nil
}

func installLatestUpdate(ctx context.Context, cfg Config, password string) (*UpdateInstallResult, error) {
	result := &UpdateInstallResult{}
	check, err := checkForUpdate(ctx, cfg)
	result.Check = check
	if err != nil {
		return result, err
	}
	if !check.OK || !check.UpdateAvailable {
		result.Message = check.Message
		return result, nil
	}
	if check.Asset == nil {
		result.Message = "没有可安装的更新资产。"
		return result, nil
	}

	tmp, err := os.CreateTemp("", "on-the-go-update-*")
	if err != nil {
		return result, err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if err := downloadAsset(ctx, check.Asset.BrowserDownloadURL, tmp); err != nil {
		_ = tmp.Close()
		return result, err
	}
	if err := tmp.Close(); err != nil {
		return result, err
	}
	if err := os.Chmod(tmpPath, 0o755); err != nil {
		return result, err
	}
	appendMessageLog(&result.Logs, "下载更新", fmt.Sprintf("已下载 %s (%d bytes)。", check.Asset.Name, check.Asset.Size), true)

	exePath, err := currentExecutablePath()
	if err != nil {
		return result, err
	}
	if err := replaceExecutableDirect(tmpPath, exePath); err == nil {
		appendMessageLog(&result.Logs, "替换程序", exePath, true)
		result.OK = true
		result.Message = "更新已安装，重新启动 on-the-go 后生效。"
		return result, nil
	} else {
		appendMessageLog(&result.Logs, "直接替换失败", err.Error(), false)
	}

	if ok := replaceExecutablePrivileged(ctx, password, tmpPath, exePath, &result.Logs); !ok {
		result.Message = "更新下载完成，但替换当前程序失败。"
		return result, nil
	}
	result.OK = true
	result.Message = "更新已安装，重新启动 on-the-go 后生效。"
	return result, nil
}

func fetchLatestRelease(ctx context.Context, cfg Config) (githubRelease, error) {
	owner := url.PathEscape(strings.TrimSpace(cfg.RepoOwner))
	repo := url.PathEscape(strings.TrimSpace(cfg.RepoName))
	reqURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/latest", owner, repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return githubRelease{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "on-the-go/"+version)
	if token := strings.TrimSpace(os.Getenv("ON_THE_GO_GITHUB_TOKEN")); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	} else if token := strings.TrimSpace(os.Getenv("GITHUB_TOKEN")); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return githubRelease{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return githubRelease{}, errNoLatestRelease
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return githubRelease{}, fmt.Errorf("GitHub API 返回 %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	var release githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return githubRelease{}, err
	}
	return release, nil
}

func downloadAsset(ctx context.Context, assetURL string, dst io.Writer) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "on-the-go/"+version)
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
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

func currentExecutablePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		return resolved, nil
	}
	return exe, nil
}

func replaceExecutableDirect(src string, exePath string) error {
	newPath := exePath + ".new"
	backupPath := exePath + ".bak"
	if err := copyFile(src, newPath, 0o755); err != nil {
		return err
	}
	if err := os.Chmod(newPath, 0o755); err != nil {
		_ = os.Remove(newPath)
		return err
	}
	_ = os.Remove(backupPath)
	if err := os.Rename(exePath, backupPath); err != nil {
		_ = os.Remove(newPath)
		return err
	}
	if err := os.Rename(newPath, exePath); err != nil {
		_ = os.Rename(backupPath, exePath)
		_ = os.Remove(newPath)
		return err
	}
	_ = os.Remove(backupPath)
	return nil
}

func replaceExecutablePrivileged(ctx context.Context, password string, src string, exePath string, logs *[]OperationLog) bool {
	newPath := exePath + ".new"
	backupPath := exePath + ".bak"
	steps := []struct {
		title string
		name  string
		args  []string
	}{
		{"复制更新文件", "cp", []string{src, newPath}},
		{"设置执行权限", "chmod", []string{"0755", newPath}},
		{"清理旧备份", "rm", []string{"-f", backupPath}},
		{"备份当前程序", "mv", []string{exePath, backupPath}},
		{"启用新程序", "mv", []string{newPath, exePath}},
		{"移除更新备份", "rm", []string{"-f", backupPath}},
	}
	for _, step := range steps {
		result, err := runPrivilegedCommand(ctx, password, step.name, step.args...)
		appendCommandLog(logs, step.title, result, err == nil)
		if err != nil {
			return false
		}
	}
	return true
}

func copyFile(src string, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func updateAvailable(latest string, current string) bool {
	latest = strings.TrimSpace(latest)
	current = strings.TrimSpace(current)
	if latest == "" {
		return false
	}
	if current == "" || current == "dev" {
		return true
	}
	return compareVersions(latest, current) > 0
}

func compareVersions(a string, b string) int {
	as := versionSegments(a)
	bs := versionSegments(b)
	maxLen := len(as)
	if len(bs) > maxLen {
		maxLen = len(bs)
	}
	for i := 0; i < maxLen; i++ {
		av, bv := 0, 0
		if i < len(as) {
			av = as[i]
		}
		if i < len(bs) {
			bv = bs[i]
		}
		if av > bv {
			return 1
		}
		if av < bv {
			return -1
		}
	}
	return strings.Compare(normalizeVersion(a), normalizeVersion(b))
}

func versionSegments(value string) []int {
	value = normalizeVersion(value)
	parts := strings.FieldsFunc(value, func(r rune) bool {
		return r == '.' || r == '-' || r == '_' || r == '+'
	})
	out := make([]int, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			break
		}
		out = append(out, n)
	}
	return out
}

func normalizeVersion(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	value = strings.TrimPrefix(value, "version")
	value = strings.TrimPrefix(value, "v")
	return strings.TrimSpace(value)
}

func selectReleaseAssetFor(assets []githubAsset, version string, goos string, goarch string) (githubAsset, bool) {
	bestScore := -1
	var best githubAsset
	for _, asset := range assets {
		score := releaseAssetScore(asset.Name, version, goos, goarch)
		if score > bestScore {
			bestScore = score
			best = asset
		}
	}
	return best, bestScore >= 0
}

func releaseAssetScore(name string, version string, goos string, goarch string) int {
	lower := strings.ToLower(name)
	if strings.Contains(lower, "checksum") || strings.Contains(lower, ".sha") ||
		strings.HasSuffix(lower, ".sig") || strings.HasSuffix(lower, ".asc") ||
		strings.HasSuffix(lower, ".txt") || strings.HasSuffix(lower, ".zip") ||
		strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz") {
		return -1
	}
	if !containsAny(lower, platformAliases(goos)...) || !containsAny(lower, archAliases(goarch)...) {
		return -1
	}
	score := 20
	expected := strings.ToLower(releaseAssetName(version, goos, goarch))
	legacyExpected := strings.ToLower(fmt.Sprintf("%s-%s-%s-%s", appName, versionForFilename(version), goos, goarch))
	switch lower {
	case expected:
		score += 100
	case legacyExpected:
		score += 80
	default:
		if strings.Contains(lower, appName) {
			score += 10
		}
	}
	if strings.HasSuffix(lower, ".bin") || !strings.Contains(filepath.Base(lower), ".") {
		score += 5
	}
	return score
}

func platformAliases(goos string) []string {
	switch goos {
	case "linux":
		return []string{"linux", "steamos", "steamdeck", "steam-deck"}
	default:
		return []string{goos}
	}
}

func archAliases(goarch string) []string {
	switch goarch {
	case "amd64":
		return []string{"amd64", "x86_64", "x64"}
	case "arm64":
		return []string{"arm64", "aarch64"}
	default:
		return []string{goarch}
	}
}

func containsAny(value string, candidates ...string) bool {
	for _, candidate := range candidates {
		if candidate != "" && strings.Contains(value, candidate) {
			return true
		}
	}
	return false
}
