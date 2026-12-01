package podtoast

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

type engineCounter struct {
	busy, total, capacity uint64
	cycles                bool
}
type deviceEngine struct{ driver, device, engine string }
type deviceClient struct {
	deviceEngine
	client uint64
}

func parseFDInfo(text string) (string, string, uint64, map[string]engineCounter) {
	var driver, device, pci string
	var client uint64
	identified, gsp := false, false
	times, cycles, totals, capacities := map[string]uint64{}, map[string]uint64{}, map[string]uint64{}, map[string]uint64{}
	for line := range strings.SplitSeq(text, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch key {
		case "drm-driver":
			driver = value
		case "drm-dev":
			device = value
		case "drm-pdev":
			pci = value
		case "drm-client-id":
			var err error
			client, err = strconv.ParseUint(value, 10, 64)
			identified = err == nil
		case "drm-memory-gsp":
			gsp = true
		default:
			for _, field := range []struct {
				prefix, unit string
				values       map[string]uint64
			}{
				{"drm-engine-capacity-", "", capacities}, {"drm-engine-", "ns", times},
				{"drm-cycles-", "", cycles}, {"drm-total-cycles-", "", totals},
			} {
				engine, found := strings.CutPrefix(key, field.prefix)
				if !found {
					continue
				}
				parts := strings.Fields(value)
				if engine != "" && len(engine) <= 48 && (field.unit == "" && len(parts) == 1 || len(parts) == 2 && parts[1] == field.unit) {
					if n, err := strconv.ParseUint(parts[0], 10, 64); err == nil {
						field.values[engine] = n
					}
				}
				break
			}
		}
	}
	_, pcieDMA := times["pcidma"]
	if gsp || driver == "" && strings.HasPrefix(device, "accel") && pcieDMA {
		driver = "blaize"
	}
	if pci != "" && (driver != "blaize" || device == "") {
		device = pci
	}
	if !identified || driver == "" || len(driver) > 48 || len(device) > 96 {
		return "", "", 0, nil
	}
	engines := map[string]engineCounter{}
	for engine, busy := range times {
		engines[engine] = engineCounter{busy: busy, capacity: max(1, capacities[engine])}
	}
	for engine, busy := range cycles {
		if total, ok := totals[engine]; ok {
			if _, hasTime := engines[engine]; !hasTime {
				engines[engine] = engineCounter{busy: busy, total: total, capacity: max(1, capacities[engine]), cycles: true}
			}
		}
	}
	return driver, device, client, engines
}

type deviceSampler struct {
	previous map[deviceClient]engineCounter
	at       time.Time
}

func (s *deviceSampler) update(current map[deviceClient]engineCounter, at time.Time) []DeviceUsage {
	values := map[deviceEngine]float64{}
	elapsed := at.Sub(s.at)
	for key, now := range current {
		engine := key.deviceEngine
		if _, exists := values[engine]; !exists {
			values[engine] = math.NaN()
		}
		old, ok := s.previous[key]
		if !ok || now.cycles != old.cycles || now.capacity != old.capacity || elapsed <= 0 || elapsed > 30*time.Second {
			continue
		}
		if now.busy < old.busy || now.total < old.total {
			// DRM drivers may briefly return an older value. Keep the
			// high-water mark and avoid manufacturing a rate on recovery.
			now.busy = max(now.busy, old.busy)
			now.total = max(now.total, old.total)
			current[key] = now
			continue
		}
		denominator := float64(elapsed.Nanoseconds())
		if now.cycles {
			denominator = float64(now.total - old.total)
		}
		if denominator <= 0 {
			continue
		}
		if math.IsNaN(values[engine]) {
			values[engine] = 0
		}
		values[engine] += float64(now.busy-old.busy) / (denominator * float64(now.capacity))
	}
	s.previous, s.at = current, at
	results := make([]DeviceUsage, 0, len(values))
	for key, value := range values {
		results = append(results, DeviceUsage{Driver: key.driver, Device: key.device, Engine: key.engine, Ratio: min(1, value)})
	}
	sort.Slice(results, func(i, j int) bool {
		a, b := results[i], results[j]
		if a.Driver != b.Driver {
			return a.Driver < b.Driver
		}
		if a.Device != b.Device {
			return a.Device < b.Device
		}
		return a.Engine < b.Engine
	})
	return results[:min(len(results), 64)]
}
