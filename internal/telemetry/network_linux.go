package telemetry

import (
	"context"
	"fmt"
	"github.com/shirou/gopsutil/v4/net"
)

func networkBytes(ctx context.Context) (uint64, error) {
	list, e := net.IOCountersWithContext(ctx, false)
	if e != nil {
		return 0, e
	}
	if len(list) == 0 {
		return 0, fmt.Errorf("network counters unavailable")
	}
	return list[0].BytesSent + list[0].BytesRecv, nil
}
