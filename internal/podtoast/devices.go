package podtoast

import (
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

const DeviceUtilizationMetric = "podtoast_device_engine_utilization_ratio"
const DeviceMemoryMetric = "podtoast_device_memory_used_bytes"

// CanonicalPCIAddress matches the eight-digit domain NVML uses with the
// four-digit domain reported by DRM fdinfo.
func CanonicalPCIAddress(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) == 16 && strings.HasPrefix(s, "0000") {
		return s[4:]
	}
	return s
}

type DeviceUsage struct {
	Driver, Device, Engine, ContainerID string
	Ratio                               float64
	MemoryBytes                         *uint64
	MemoryScope                         string
}

func writeDeviceUsage(w io.Writer, devices []DeviceUsage) {
	if len(devices) == 0 {
		return
	}
	declared := map[string]bool{}
	for _, d := range devices {
		name := DeviceUtilizationMetric
		labels := fmt.Sprintf("driver=%s,device=%s,engine=%s", metricLabel(d.Driver), metricLabel(d.Device), metricLabel(d.Engine))
		if d.ContainerID != "" {
			labels += ",runtime_id=" + metricLabel(d.ContainerID)
		}
		value := strconv.FormatFloat(d.Ratio, 'g', -1, 64)
		if math.IsNaN(d.Ratio) {
			value = "NaN"
		}
		if d.MemoryBytes != nil {
			name = DeviceMemoryMetric
			labels += ",memory_scope=" + metricLabel(d.MemoryScope)
			value = strconv.FormatUint(*d.MemoryBytes, 10)
		}
		if !declared[name] {
			fmt.Fprintf(w, "# TYPE %s gauge\n", name)
			declared[name] = true
		}
		fmt.Fprintf(w, "%s{%s} %s\n", name, labels, value)
	}
}

func metricLabel(value string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(value) + `"`
}
