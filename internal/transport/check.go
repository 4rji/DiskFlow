package transport

import (
	"context"
	"fmt"
	"net"
	"time"

	"diskflow/internal/connections"
)

// CheckHost makes a single TCP connection to the configured service on request.
func CheckHost(ctx context.Context, target string) error {
	u, err := connections.Parse(target)
	if err != nil {
		return err
	}
	var port string
	switch u.Scheme {
	case "ssh", "sftp":
		port = "22"
	case "smb":
		port = "445"
	case "iperf3":
		port = "5201"
	default:
		return fmt.Errorf("choose a remote service to check")
	}
	endpoint := address(u, port)
	dialer := net.Dialer{Timeout: 4 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", endpoint)
	if err != nil {
		return fmt.Errorf("%s: %w", endpoint, err)
	}
	conn.Close()
	return nil
}
