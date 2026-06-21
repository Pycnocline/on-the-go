package main

type PrivilegedRequest struct {
	AdminPassword string `json:"adminPassword"`
}

type OperationLog struct {
	Title   string `json:"title"`
	Command string `json:"command,omitempty"`
	Output  string `json:"output,omitempty"`
	OK      bool   `json:"ok"`
}
