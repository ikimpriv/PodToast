# Changelog

## 0.9.1

- Export Blaize GSP used memory and NVIDIA resident VRAM from driver-provided fdinfo, deduplicating DRM clients per device.
- Report whole-device NVIDIA memory from the node collector's NVML-backed fallback when fdinfo does not expose it.
- Match PCI addresses across fdinfo and NVML to prefer fdinfo and avoid duplicate device samples.
- Include memory gauges in retained workload history.

## 0.9.0

- Export per-device engine utilization for target containers from Linux DRM fdinfo, including Blaize GSP core, DMA and PCIe DMA. Verify the target cgroup and deduplicate DRM clients.
- Add the opt-in, metrics-only `device-metrics` command for node visibility. With `--nvidia`, it uses the collector's NVML-backed `nvidia-smi` and attributes process samples by runtime container ID.
- Retain up to 20 minutes of metrics history while idle, including device measurements. Keep the history bounded by frames and bytes.

## 0.8.2

- Export working set, anonymous application memory, and file cache separately from total cgroup memory.
- Include the memory breakdown in autonomous retained metrics history.
- Omit unavailable components and clamp working set at zero when snapshots race with reclaim.

## 0.8.1

- Add verified, pidfd-based retirement of superseded toolbox processes. Wait for active file sessions, shells and diagnostic processes; leave busy agents running after a bounded wait.
- Support legacy toolbox retirement with a temporary helper supplied by the replacement image, without changing the application filesystem.
- Drain shared client connections only after borrowed filesystems and HTTP requests finish.
- Test legacy-agent shutdown with an active shell in a shared PID namespace on amd64 and arm64.

## 0.8.0

- Stream recursive directory summaries from inside the target container, including file/folder/link counts, logical and allocated sizes, unreadable entries, intermediate updates and request cancellation. Advertise the optional capability for older-client compatibility.
- Collect bounded target metrics history while idle and expose it through `/metrics/history`; preserve timestamps across client reconnections without writing into target filesystems.

## 0.7.1

- Include the target mount path, filesystem type and mount-point flag in streamed directory entries. Read the mount table once per listing, with bounded memory and no per-entry remote requests.
- Resolve the listing directory once for correct mount identity through directory symlinks. Keep symlink entries classified by their own location.
- Let FarshMac combine observed mount identity with Kubernetes volume metadata to distinguish container filesystems, disk/RAM emptyDir, PVCs and other volume types.

## 0.7.0

- Observe existing TCP/UDP sockets over IPv4/IPv6 without enabling traffic redirection.
- Count per-flow IP bytes with a bounded Linux packet ring; retain cumulative incoming/outgoing port groups across short-lived connections.
- Expose capture timestamps, kernel drops, parsing and retention limits. No payloads are retained or exported.
- Keep observation running when fault injection is stopped, and shut capture down on monitor disconnect.
- Show interval process CPU utilization separately from lifetime CPU seconds, with PID reuse and missing-sample protection.
- Test passive socket inventory, real TCP/UDP capture, short-lived connection accounting, and fault isolation/cleanup in disposable network namespaces.

## 0.6.0

- Add explicit port-wide delay, per-connection bandwidth, packet loss and reset controls, scoped to the selected direction and peer CIDR.
- Apply port conditions to existing and future flows while retaining additional per-connection settings.
- Wake queued chunks when conditions change so clearing long delays takes effect immediately.
- Expose port-control capabilities and state; test scope isolation, inheritance, combined conditions and live clearing using real TCP flows.

## 0.5.0

- Support interactive traffic sessions with renewable leases and automatic cleanup on disconnect or lease expiry.
- Add selected-connection reset, delay, rate limiting, packet loss and fault clearing through the authenticated exec API.
- Keep dynamic rules under the watchdog's exclusive ownership; retain active connection records and bound history.
- Include symlink target types in directory listings, avoiding separate remote stat requests for each link; buffer listings and avoid duplicate name encoding.
- Test selected-flow isolation, live fault changes, renewal and cleanup in disposable network namespaces on amd64 and arm64.

## 0.4.0

- Add bounded pod traffic experiments over the authenticated exec transport: IPv4 TCP monitoring, delay, bandwidth, packet loss and resets.
- Add independent watchdog ownership, crash/deadline cleanup and pod-wide experiment locking.
- Keep TLS opaque and bound connection records and buffers.
- Add real network fault and recovery tests on amd64 and arm64.

## 0.3.1

- Include toolbox notices in the Docker build context; 0.3.0 image publication failed before upload.

- Add an Alpine-based ephemeral toolbox with bash, filesystem/archive utilities, networking and process diagnostics. Targets still need no shell or tools.
- Document target-cwd execution, explicit ephemeral context and third-party image licenses. The Go agent protocol is unchanged.

## 0.2.0

- Prometheus metrics over exec and an optional read-only HTTP listener.
- Bounded concurrent scrapes, documented metric scopes and missing-value semantics.
- Compatible filesystem error types for creation and collision handling in FarshMac.

## 0.1.0

First standalone release, extracted from FarshMac.

- Shell-free Go agent for Linux Kubernetes ephemeral containers, including distroless targets.
- Streaming file operations over multiplexed HTTP/2 on Kubernetes exec.
- Process, cgroup v2, storage and pod-network observations.
- Bounded DNS, TCP, HTTP and HTTP load probes.
- Public amd64/arm64 container builds through GitHub Actions.
- MIT license and English architecture/protocol documentation.
