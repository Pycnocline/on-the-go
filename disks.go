package main

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime"
)

type DiskInfo struct {
	Name       string     `json:"name"`
	Label      string     `json:"label"`
	UUID       string     `json:"uuid"`
	FSType     string     `json:"fstype"`
	Mountpoint string     `json:"mountpoint"`
	Path       string     `json:"path"`
	Children   []DiskInfo `json:"children,omitempty"`
}

type lsblkResponse struct {
	BlockDevices []DiskInfo `json:"blockdevices"`
}

func listBlockDevices(ctx context.Context) ([]DiskInfo, error) {
	if runtime.GOOS != "linux" {
		return nil, fmt.Errorf("磁盘枚举只能在 Linux/SteamOS 上执行")
	}
	result, err := runCommand(ctx, "lsblk", "-J", "-o", "NAME,LABEL,UUID,FSTYPE,MOUNTPOINT,PATH")
	if err != nil {
		return nil, err
	}
	var parsed lsblkResponse
	if err := json.Unmarshal([]byte(result.Stdout), &parsed); err != nil {
		return nil, err
	}
	return parsed.BlockDevices, nil
}

func findDiskByLabel(disks []DiskInfo, label string) (DiskInfo, bool) {
	for _, disk := range disks {
		if disk.Label == label {
			return disk, true
		}
		if match, ok := findDiskByLabel(disk.Children, label); ok {
			return match, true
		}
	}
	return DiskInfo{}, false
}
