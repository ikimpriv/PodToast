package podtoast

import (
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

const DeviceUtilizationMetric = "podtoast_device_engine_utilization_ratio"

type DeviceUsage struct {
	Driver, Device, Engine, ContainerID string
	Ratio                               float64
}

func writeDeviceUsage(w io.Writer, devices []DeviceUsage) {
	if len(devices) == 0 {
		return
	}
	fmt.Fprintf(w, "# TYPE %s gauge\n", DeviceUtilizationMetric)
	for _, d := range devices {
		labels := fmt.Sprintf("driver=%s,device=%s,engine=%s", metricLabel(d.Driver), metricLabel(d.Device), metricLabel(d.Engine))
		if d.ContainerID != "" {
			labels += ",runtime_id=" + metricLabel(d.ContainerID)
		}
		value := strconv.FormatFloat(d.Ratio, 'g', -1, 64)
		if math.IsNaN(d.Ratio) {
			value = "NaN"
		}
		fmt.Fprintf(w, "%s{%s} %s\n", DeviceUtilizationMetric, labels, value)
	}
}

func metricLabel(value string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(value) + `"`
}
