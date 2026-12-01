//go:build linux

package podtoast

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFDInfoScopedToTargetAndDeduplicated(t *testing.T) {
	root := t.TempDir()
	for _, p := range []struct{ pid, cgroup, client string }{{"1", "/app", "42"}, {"2", "/app", "42"}, {"3", "/sidecar", "43"}} {
		base := filepath.Join(root, p.pid)
		for _, d := range []string{"fd", "fdinfo"} {
			if err := os.MkdirAll(filepath.Join(base, d), 0700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(root, filepath.Join(base, "root")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("/dev/null", filepath.Join(base, "fd", "5")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(base, "cgroup"), []byte("0::"+p.cgroup+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		data := "drm-dev: accel0\ndrm-memory-gsp: 1\ndrm-client-id: " + p.client + "\ndrm-engine-core: 10 ns\n"
		if err := os.WriteFile(filepath.Join(base, "fdinfo", "5"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, spec := range []struct{ pid, count int }{{1, 1}, {0, 2}} {
		got, memory, err := collectFDInfo(context.Background(), root, spec.pid)
		if err != nil || len(got) != spec.count || len(memory) != 1 || *memory[0].MemoryBytes != uint64(spec.count) {
			t.Fatalf("target %d: %v, %v", spec.pid, got, err)
		}
	}
}

func TestNVIDIAPmonAttributesOnlyContainerProcesses(t *testing.T) {
	id := strings.Repeat("b", 64)
	if got := containerRuntimeID("0::/kubepods.slice/pod.slice/cri-containerd-" + id + ".scope"); got != id {
		t.Fatal(got)
	}
	devices := parseNVIDIADevices("0, GPU-abc, [N/A], 78, 220\n1, GPU-other, [N/A], [N/A], [N/A]\n")
	if devices["0"].memory == nil || *devices["0"].memory != 220<<20 || devices["1"].memory != nil {
		t.Fatal("incorrect NVIDIA memory samples", devices)
	}
	lines := "# gpu pid type sm mem enc dec command\n0 100 C 33 10 - 18 example\n0 100 C 33 10 - 18 duplicate\n0 102 C 12 3 5 1 system\n0 101 C 7 4 - - example\n"
	got := parseNVIDIAProcesses(lines, devices, func(pid string) string {
		if pid == "102" {
			return ""
		}
		return id
	})
	if len(got) != 2 {
		t.Fatal(got)
	}
	for _, d := range got {
		if d.ContainerID != id || d.Device != "GPU-abc" || d.Engine == "sm" && d.Ratio != .4 || d.Engine == "decoder" && d.Ratio != .18 {
			t.Fatal(d)
		}
	}
}
