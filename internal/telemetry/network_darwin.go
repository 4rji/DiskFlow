package telemetry

import (
	"context"
	"encoding/binary"
	"fmt"
	"golang.org/x/net/route"
	"golang.org/x/sys/unix"
	"unsafe"
)

// Read the kernel's 64-bit interface counters. Darwin routing records may be
// only 4-byte aligned, so decode fields without casting a pointer to the buffer.
func networkBytes(_ context.Context) (uint64, error) {
	raw, e := route.FetchRIB(0, route.RIBType(unix.NET_RT_IFLIST2), 0)
	if e != nil {
		return 0, e
	}
	var total uint64
	found := false
	var h unix.IfMsghdr2
	for len(raw) >= 4 {
		size := int(binary.NativeEndian.Uint16(raw))
		if size < 4 || size > len(raw) {
			return 0, fmt.Errorf("invalid interface record")
		}
		msg := raw[:size]
		raw = raw[size:]
		if msg[3] != unix.RTM_IFINFO2 || len(msg) < int(unsafe.Sizeof(h)) {
			continue
		}
		off := unsafe.Offsetof(h.Data)
		total += binary.NativeEndian.Uint64(msg[off+unsafe.Offsetof(h.Data.Ibytes):]) + binary.NativeEndian.Uint64(msg[off+unsafe.Offsetof(h.Data.Obytes):])
		found = true
	}
	if !found {
		return 0, fmt.Errorf("network counters unavailable")
	}
	return total, nil
}
