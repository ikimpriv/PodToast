//go:build linux

package podtoast

import (
	"context"
	"encoding/csv"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type nvidiaDevice struct {
	id     string
	ratio  float64
	memory *uint64
}

func parseNVIDIADevices(text string) map[string]nvidiaDevice {
	out := map[string]nvidiaDevice{}
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord = 5
	for {
		row, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || len(out) >= 64 {
			break
		}
		index, id := strings.TrimSpace(row[0]), strings.TrimSpace(row[1])
		if _, err := strconv.ParseUint(index, 10, 16); err != nil || !strings.HasPrefix(id, "GPU-") || len(id) > 80 {
			continue
		}
		if address := CanonicalPCIAddress(row[2]); strings.Count(address, ":") == 2 && len(address) <= 16 {
			id = address
		}
		ratio, ok := nvidiaRatio(strings.TrimSpace(row[3]))
		if !ok {
			ratio = -1
		}
		var memory *uint64
		if n, ok := fdinfoBytes(strings.TrimSpace(row[4])+" MiB", false); ok {
			memory = &n
		}
		out[index] = nvidiaDevice{id, ratio, memory}
	}
	return out
}

func nvidiaRatio(s string) (float64, bool) {
	n, err := strconv.ParseUint(s, 10, 8)
	return float64(n) / 100, err == nil && n <= 100
}

var runtimeIDPattern = regexp.MustCompile(`(?:^|/)(?:(?:cri-containerd|crio|docker|libpod)-)?([a-f0-9]{64})(?:\.scope)?(?:/|$)`)

func containerRuntimeID(cgroups string) string {
	for _, line := range strings.Split(cgroups, "\n") {
		_, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		_, path, ok := strings.Cut(rest, ":")
		if !ok {
			continue
		}
		if m := runtimeIDPattern.FindStringSubmatch(path); m != nil {
			return m[1]
		}
	}
	return ""
}

func parseNVIDIAProcesses(text string, devices map[string]nvidiaDevice, resolve func(string) string) []DeviceUsage {
	type key struct{ device, container, engine string }
	type processKey struct{ index, pid string }
	values := map[key]float64{}
	seen := map[processKey]bool{}
	for line := range strings.SplitSeq(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 7 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		device, ok := devices[fields[0]]
		if !ok {
			continue
		}
		pid := fields[1]
		if p, err := strconv.ParseUint(pid, 10, 32); err != nil || p == 0 {
			continue
		}
		process := processKey{fields[0], pid}
		if seen[process] {
			continue
		}
		seen[process] = true
		container := resolve(pid)
		if container == "" {
			continue
		}
		for _, column := range []struct {
			name  string
			index int
		}{{"sm", 3}, {"encoder", 5}, {"decoder", 6}} {
			if ratio, ok := nvidiaRatio(fields[column.index]); ok {
				k := key{device.id, container, column.name}
				if _, exists := values[k]; exists || len(values) < 512 {
					values[k] = min(1, values[k]+ratio)
				}
			}
		}
	}
	var out []DeviceUsage
	for k, v := range values {
		out = append(out, DeviceUsage{Driver: "nvidia", Device: k.device, Engine: k.engine, ContainerID: k.container, Ratio: v})
	}
	return out
}

func nvidiaCommand(ctx context.Context, path string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	// Use the collector's trusted runtime environment. This program is never
	// invoked from a workload root or the ephemeral file-server process.
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err = cmd.Start(); err != nil {
		return "", err
	}
	const limit = 128 << 10
	body, readErr := io.ReadAll(io.LimitReader(stdout, limit+1))
	if len(body) > limit || readErr != nil {
		_ = cmd.Process.Kill()
	}
	err = cmd.Wait()
	if readErr != nil {
		return "", readErr
	}
	if len(body) > limit {
		return "", errors.New("nvidia-smi output exceeds limit")
	}
	return string(body), err
}

func sampleNVIDIA(ctx context.Context, path string) []DeviceUsage {
	text, err := nvidiaCommand(ctx, path, "--query-gpu=index,uuid,pci.bus_id,utilization.gpu,memory.used", "--format=csv,noheader,nounits")
	if err != nil {
		return nil
	}
	devices := parseNVIDIADevices(text)
	var out []DeviceUsage
	for _, d := range devices {
		if d.ratio >= 0 {
			out = append(out, DeviceUsage{Driver: "nvidia", Device: d.id, Engine: "gpu", Ratio: d.ratio})
		}
		if d.memory != nil {
			out = append(out, DeviceUsage{Driver: "nvidia", Device: d.id, Engine: "memory", MemoryBytes: d.memory, MemoryScope: "device"})
		}
	}
	text, err = nvidiaCommand(ctx, path, "pmon", "-s", "u", "-c", "1")
	if err != nil {
		return out
	}
	return append(out, parseNVIDIAProcesses(text, devices, func(pid string) string {
		cgroups, err := smallFile(filepath.Join("/proc", pid, "cgroup"))
		if err != nil {
			return ""
		}
		return containerRuntimeID(cgroups)
	})...)
}
