//go:build !linux

package podtoast

import "context"

type deviceCollector struct{}

func (s *Server) metricSnapshot(ctx context.Context) Snapshot { return s.snapshot(ctx) }
