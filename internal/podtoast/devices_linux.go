//go:build linux

package podtoast

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

type deviceCollector struct {
	mu      sync.Mutex
	sampler deviceSampler
	sampled time.Time
	usage   []DeviceUsage
}

func (s *Server) metricSnapshot(ctx context.Context) Snapshot {
	snap := s.snapshot(ctx)
	if s.TargetPID > 0 {
		snap.devices = s.devices.sample(ctx, s.path("/proc"), s.TargetPID)
	}
	return snap
}

// Only use a target's own processes, even when the pod shares a PID namespace.
// Some cgroup namespaces render paths as "/"; comparing the root as well
// prevents an unrelated container with that same path from entering the sum.
func deviceProcessFilter(proc string, target int) (func(string) bool, error) {
	if target == 0 {
		return func(string) bool { return true }, nil
	}
	dir := filepath.Join(proc, strconv.Itoa(target))
	raw, err := smallFile(filepath.Join(dir, "cgroup"))
	cgroup := strings.TrimSpace(raw)
	if err != nil || cgroup == "" {
		return nil, fmt.Errorf("cannot verify target cgroup")
	}
	root, err := os.Stat(filepath.Join(dir, "root"))
	if err != nil {
		return nil, err
	}
	return func(pid string) bool {
		if pid == strconv.Itoa(target) {
			return true
		}
		cg, err := smallFile(filepath.Join(proc, pid, "cgroup"))
		if err != nil || strings.TrimSpace(cg) != cgroup {
			return false
		}
		other, err := os.Stat(filepath.Join(proc, pid, "root"))
		return err == nil && os.SameFile(root, other)
	}, nil
}

func numericChildren(ctx context.Context, path string, visit func(string) error) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		names, err := dir.Readdirnames(128)
		for _, name := range names {
			if err := ctx.Err(); err != nil {
				return err
			}
			if _, err := strconv.ParseUint(name, 10, 32); err != nil {
				continue
			}
			if err := visit(name); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func collectFDInfo(ctx context.Context, proc string, target int) (map[deviceClient]engineCounter, []DeviceUsage, error) {
	filter, err := deviceProcessFilter(proc, target)
	if err != nil {
		return nil, nil, err
	}
	out := map[deviceClient]engineCounter{}
	memory := map[deviceClient]uint64{}
	pids, fds := 0, 0
	err = numericChildren(ctx, proc, func(pid string) error {
		pids++
		if pids > 32768 {
			return fmt.Errorf("device scan: process limit reached")
		}
		if !filter(pid) {
			return nil
		}
		base := filepath.Join(proc, pid)
		err := numericChildren(ctx, filepath.Join(base, "fdinfo"), func(fd string) error {
			fds++
			if fds > 65536 {
				return fmt.Errorf("device scan: descriptor limit reached")
			}
			// Avoid invoking the fdinfo callback for sockets, pipes and
			// regular files. stat follows the proc link without opening it.
			var st unix.Stat_t
			if err := unix.Stat(filepath.Join(base, "fd", fd), &st); err != nil || st.Mode&unix.S_IFMT != unix.S_IFCHR {
				return nil
			}
			text, err := smallFile(filepath.Join(base, "fdinfo", fd))
			if err != nil {
				return nil
			}
			driver, device, client, engines, bytes := parseFDInfo(text)
			if len(engines) == 0 && bytes == nil {
				return nil
			}
			if device == "" {
				device = fmt.Sprintf("%d:%d", unix.Major(uint64(st.Rdev)), unix.Minor(uint64(st.Rdev)))
			}
			if bytes != nil {
				key := deviceClient{deviceEngine{driver, device, ""}, client}
				memory[key] = max(memory[key], *bytes)
				if len(memory) > 8192 {
					return fmt.Errorf("device scan: memory counter limit reached")
				}
			}
			for name, counter := range engines {
				key := deviceClient{deviceEngine{driver, device, name}, client}
				if old, ok := out[key]; !ok || counter.busy > old.busy {
					out[key] = counter
				}
				if len(out) > 8192 {
					return fmt.Errorf("device scan: engine counter limit reached")
				}
			}
			return nil
		})
		if os.IsNotExist(err) || os.IsPermission(err) {
			return nil
		}
		return err
	})
	return out, deviceClientMemory(memory), err
}

func (d *deviceCollector) sample(ctx context.Context, proc string, target int) []DeviceUsage {
	if !d.mu.TryLock() {
		return nil
	}
	defer d.mu.Unlock()
	if time.Since(d.sampled) < time.Second {
		return d.usage
	}
	ctx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
	defer cancel()
	start := time.Now()
	counters, memory, err := collectFDInfo(ctx, proc, target)
	d.sampled = start
	if err != nil {
		d.usage = nil
		return nil
	}
	d.usage = append(d.sampler.update(counters, start), memory...)
	return d.usage
}
