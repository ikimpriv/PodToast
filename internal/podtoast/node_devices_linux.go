//go:build linux

package podtoast

import (
	"bytes"
	"context"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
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
				usage = append(usage, sampleNVIDIA(request, path)...)
			}
			cancel()
			usage = preferNVIDIA(usage)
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

func preferNVIDIA(values []DeviceUsage) []DeviceUsage {
	nvml := false
	for _, v := range values {
		nvml = nvml || v.Driver == "nvidia" && v.Engine == "gpu"
	}
	if !nvml {
		return values
	}
	out := values[:0]
	for _, v := range values {
		// NVML uses UUIDs while DRM uses PCI IDs. Don't show a duplicate
		// estimate for the same NVIDIA hardware alongside the NVML view.
		if v.Driver != "nvidia" || strings.HasPrefix(v.Device, "GPU-") {
			out = append(out, v)
		}
	}
	return out
}
