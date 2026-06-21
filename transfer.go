package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

const maxTransferTextBytes = 64 * 1024

type TransferState struct {
	mu        sync.RWMutex
	Content   string
	Seq       int64
	UpdatedAt time.Time
}

type TransferTextRequest struct {
	Content string `json:"content"`
}

type TransferTextResponse struct {
	Content   string `json:"content"`
	Seq       int64  `json:"seq"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	Changed   bool   `json:"changed"`
}

func (s *TransferState) set(content string) TransferTextResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Content = content
	s.Seq++
	s.UpdatedAt = time.Now()
	return s.snapshotLocked(true)
}

func (s *TransferState) snapshot(since int64) TransferTextResponse {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshotLocked(s.Seq > since)
}

func (s *TransferState) snapshotLocked(changed bool) TransferTextResponse {
	resp := TransferTextResponse{
		Content: s.Content,
		Seq:     s.Seq,
		Changed: changed,
	}
	if !s.UpdatedAt.IsZero() {
		resp.UpdatedAt = s.UpdatedAt.Format(time.RFC3339)
	}
	return resp
}

func (a *app) handleTransferInfo(w http.ResponseWriter, r *http.Request) {
	primary := ""
	if len(a.transferURLs) > 0 {
		primary = a.transferURLs[0]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"primaryUrl": primary,
		"urls":       a.transferURLs,
		"qrUrl":      "/api/transfer/qr",
	})
}

func (a *app) handleTransferGetText(w http.ResponseWriter, r *http.Request) {
	since, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("since")), 10, 64)
	writeJSON(w, http.StatusOK, a.transfer.snapshot(since))
}

func (a *app) handleTransferSetText(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	var req TransferTextRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTransferTextBytes))
	if err := decoder.Decode(&req); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	if len([]byte(req.Content)) > maxTransferTextBytes {
		writeAPIError(w, http.StatusRequestEntityTooLarge, fmt.Errorf("文字内容不能超过 64KB"))
		return
	}
	writeJSON(w, http.StatusOK, a.transfer.set(req.Content))
}

func (a *app) handleTransferQR(w http.ResponseWriter, r *http.Request) {
	target := strings.TrimSpace(r.URL.Query().Get("url"))
	if target == "" && len(a.transferURLs) > 0 {
		target = a.transferURLs[0]
	}
	if target == "" {
		writeAPIError(w, http.StatusInternalServerError, fmt.Errorf("没有可用于二维码的访问地址"))
		return
	}
	png, err := qrcode.Encode(target, qrcode.Medium, 256)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(png)
}
