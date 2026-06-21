package main

import (
	"fmt"
	"strings"
)

const appName = "on-the-go"

func canonicalVersion(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "v0.0.0"
	}
	lower := strings.ToLower(value)
	if strings.HasPrefix(lower, "version") {
		value = strings.TrimSpace(value[len("version"):])
	}
	if strings.HasPrefix(value, "v") || strings.HasPrefix(value, "V") {
		return "v" + strings.TrimSpace(value[1:])
	}
	return "v" + value
}

func versionForFilename(value string) string {
	return strings.TrimPrefix(canonicalVersion(value), "v")
}

func releaseAssetName(version string, goos string, goarch string) string {
	return fmt.Sprintf("%s-v%s-%s-%s", appName, versionForFilename(version), goos, goarch)
}
