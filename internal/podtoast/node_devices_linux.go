//go:build linux

package podtoast

import (
	"bytes"
	"context"
	"net/http"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

// NodeDeviceMetrics samples outside the workload file server. It exposes only
// cached metrics and does not provide process, filesystem or execution APIs.
func NodeDeviceMetrics(ctx context.Context, enableNVIDIA bool) http.Handler {
	var state struct {
		sync.RWMutex
		body []byte
		at   time.Time
	}
	path := ""
	if enableNVIDIA {
		if p, err := exec.LookPath("nvidia-smi"); err == nil && filepath.IsAbs(p) {
			path = p
		}
	}
	go func() {
		collector := &deviceCollector{}
		ticker := time.NewTicker(HistoryInterval)
		defer ticker.Stop()
		for ctx.Err() == nil {
			request, cancel := context.WithTimeout(ctx, 4*time.Second)
			usage := append([]DeviceUsage(nil), collector.sample(request, "/proc", 0)...)
			if path != "" {
				usage = mergeNVIDIAUsage(usage, sampleNVIDIA(request, path))
			}
			cancel()
			var body bytes.Buffer
			writeDeviceUsage(&body, usage)
			state.Lock()
			state.body, state.at = body.Bytes(), time.Now()
			state.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/metrics" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		state.RLock()
		body, at := state.body, state.at
		state.RUnlock()
		if time.Since(at) > 3*HistoryInterval {
			http.Error(w, "device metrics not available", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(body)
	})
}

func mergeNVIDIAUsage(fdinfo, nvml []DeviceUsage) []DeviceUsage {
	type key struct {
		device string
		memory bool
	}
	seen := map[key]bool{}
	for _, v := range fdinfo {
		if v.Driver == "nvidia" && (v.MemoryBytes != nil || v.Ratio >= 0) {
			seen[key{v.Device, v.MemoryBytes != nil}] = true
		}
	}
	for _, v := range nvml {
		if v.ContainerID != "" || !seen[key{v.Device, v.MemoryBytes != nil}] {
			fdinfo = append(fdinfo, v)
		}
	}
	return fdinfo
}
