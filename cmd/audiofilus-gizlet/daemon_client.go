package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type daemonRequest struct {
	Cmd  string   `json:"cmd"`
	Args []string `json:"args,omitempty"`
}

type daemonResponse struct {
	OK    bool            `json:"ok"`
	Error string          `json:"error,omitempty"`
	Data  json.RawMessage `json:"data,omitempty"`
}

type trackInfo struct {
	Path   string `json:"path"`
	Title  string `json:"title"`
	Artist string `json:"artist"`
	Album  string `json:"album"`
}

type daemonStatus struct {
	State        string    `json:"state"`
	Track        trackInfo `json:"track"`
	Position     float64   `json:"position"`
	Duration     float64   `json:"duration"`
	Index        int       `json:"index"`
	Count        int       `json:"count"`
	Volume       float64   `json:"volume"`
	QueueVersion int       `json:"queue_version"`
	Cover        string    `json:"cover,omitempty"`
}

type daemonClient struct {
	socket string
}

func (c *daemonClient) call(cmd string, args ...string) (daemonResponse, error) {
	conn, err := net.DialTimeout("unix", c.socket, 1500*time.Millisecond)
	if err != nil {
		return daemonResponse{}, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if err := json.NewEncoder(conn).Encode(daemonRequest{Cmd: cmd, Args: args}); err != nil {
		return daemonResponse{}, err
	}
	var resp daemonResponse
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		return daemonResponse{}, err
	}
	if !resp.OK {
		return resp, errors.New(resp.Error)
	}
	return resp, nil
}

func (c *daemonClient) status() (daemonStatus, error) {
	resp, err := c.call("status")
	if err != nil {
		return daemonStatus{}, err
	}
	var st daemonStatus
	if err := json.Unmarshal(resp.Data, &st); err != nil {
		return daemonStatus{}, err
	}
	return st, nil
}

func (c *daemonClient) queue() ([]string, error) {
	resp, err := c.call("queue")
	if err != nil {
		return nil, err
	}
	var items []string
	if err := json.Unmarshal(resp.Data, &items); err != nil {
		return nil, err
	}
	return items, nil
}

const maxArtBytes = 2 * 1024 * 1024

var folderCoverNames = []string{
	"cover.jpg", "cover.jpeg", "cover.png",
	"folder.jpg", "folder.jpeg", "folder.png",
	"front.jpg", "front.jpeg", "front.png",
	"Cover.jpg", "Cover.png", "Folder.jpg", "Folder.png",
}

// resolveCoverArt returns an absolute path to a readable PNG or JPEG cover of
// at most 2 MiB for Gizlet OS Now Playing, or "" when none is available.
func resolveCoverArt(st daemonStatus) string {
	if isValidArtFile(st.Cover) {
		return st.Cover
	}
	p := st.Track.Path
	if p == "" || strings.Contains(p, "://") {
		return ""
	}
	// Strip Audiofilus CUE (#t=...) or multi-track GME (#song=...) suffixes.
	if base, _, ok := strings.Cut(p, "#"); ok {
		p = base
	}
	dir := filepath.Dir(p)
	for _, name := range folderCoverNames {
		cand := filepath.Join(dir, name)
		if isValidArtFile(cand) {
			return cand
		}
	}
	return ""
}

func isValidArtFile(path string) bool {
	if path == "" || !filepath.IsAbs(path) {
		return false
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() <= 8 || info.Size() > maxArtBytes {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var hdr [8]byte
	if _, err := f.Read(hdr[:]); err != nil {
		return false
	}
	isPNG := hdr[0] == 0x89 && hdr[1] == 'P' && hdr[2] == 'N' && hdr[3] == 'G'
	isJPEG := hdr[0] == 0xFF && hdr[1] == 0xD8 && hdr[2] == 0xFF
	return isPNG || isJPEG
}

func formatTrackLabel(rawPath string) string {
	if rawPath == "" {
		return ""
	}
	p := rawPath
	if strings.Contains(p, "://") {
		if i := strings.LastIndex(p, "/"); i >= 0 && i+1 < len(p) {
			return p[i+1:]
		}
		return p
	}
	base := filepath.Base(p)
	if idx := strings.Index(base, "#"); idx > 0 {
		suffix := base[idx+1:]
		name := strings.TrimSuffix(base[:idx], filepath.Ext(base[:idx]))
		return fmt.Sprintf("%s (%s)", name, suffix)
	}
	return strings.TrimSuffix(base, filepath.Ext(base))
}
