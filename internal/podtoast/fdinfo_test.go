package podtoast

import (
	"math"
	"testing"
	"time"
)

// Blaize exports the accelerator identity as drm-dev, even without drm-pdev
// or drm-driver. Two handles for the same client must not inflate the total.
func TestBlaizeFDInfoAndEngineRates(t *testing.T) {
	driver, device, client, engines, memory := parseFDInfo("drm-dev: accel2\ndrm-client-id: 42\ndrm-memory-gsp: 4096\ndrm-engine-core: 1000000000 ns\ndrm-engine-dma: 200000000 ns\ndrm-engine-pcidma: 0 ns\n")
	if memory == nil || *memory != 4096 {
		t.Fatal("GSP memory counter missing")
	}
	if driver != "blaize" || device != "accel2" || client != 42 || len(engines) != 3 {
		t.Fatalf("bad identity: %q %q %d %v", driver, device, client, engines)
	}
	core := deviceClient{deviceEngine{driver, device, "core"}, client}
	other := deviceClient{core.deviceEngine, 51}
	start := time.Now()
	s := &deviceSampler{}
	first := s.update(map[deviceClient]engineCounter{core: engines["core"], other: {busy: 1, capacity: 1}}, start)
	if len(first) != 1 || !math.IsNaN(first[0].Ratio) {
		t.Fatalf("first sample: %v", first)
	}
	second := s.update(map[deviceClient]engineCounter{core: {busy: 1500000000, capacity: 1}, other: {busy: 200000001, capacity: 1}}, start.Add(time.Second))
	if len(second) != 1 || math.Abs(second[0].Ratio-.7) > 1e-9 {
		t.Fatalf("usage = %v, want 70%%", second)
	}
	afterExit := s.update(map[deviceClient]engineCounter{core: {busy: 1600000000, capacity: 1}}, start.Add(2*time.Second))
	if len(afterExit) != 1 || afterExit[0].Ratio != .1 {
		t.Fatalf("after exit: %v", afterExit)
	}
	dip := s.update(map[deviceClient]engineCounter{core: {busy: 1, capacity: 1}}, start.Add(3*time.Second))
	if !math.IsNaN(dip[0].Ratio) {
		t.Fatalf("temporary driver dip: %v", dip)
	}
}

func TestDRMCapacityAndCycleUtilization(t *testing.T) {
	driver, device, id, engines, _ := parseFDInfo("drm-driver: xe\ndrm-pdev: 0000:01:00.0\ndrm-client-id: 7\ndrm-cycles-render: 100\ndrm-total-cycles-render: 200\ndrm-engine-capacity-render: 2\n")
	key := deviceClient{deviceEngine{driver, device, "render"}, id}
	s := &deviceSampler{}
	start := time.Now()
	s.update(map[deviceClient]engineCounter{key: engines["render"]}, start)
	out := s.update(map[deviceClient]engineCounter{key: {busy: 200, total: 400, capacity: 2, cycles: true}}, start.Add(time.Second))
	if len(out) != 1 || out[0].Ratio != .25 {
		t.Fatalf("cycle ratio: %v", out)
	}
}

func TestNVIDIAFDInfoPrefersResidentVRAM(t *testing.T) {
	driver, device, _, _, memory := parseFDInfo("drm-driver: nouveau\ndrm-pdev: 00000000:4A:00.0\ndrm-client-id: 5\ndrm-resident-vram: 32 MiB\ndrm-memory-vram: 65536 KiB\ndrm-resident-gtt: 777 MiB\n")
	if driver != "nvidia" || device != "0000:4a:00.0" || memory == nil || *memory != 32<<20 {
		t.Fatalf("driver %q device %q memory %v", driver, device, memory)
	}
}
