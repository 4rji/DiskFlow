package transport

import (
	"net"
	"testing"
	"time"
)

func TestCheckSingleService(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	var target = "sftp://analyst@" + l.Addr().String() + "/unneeded"
	if err = CheckHost(t.Context(), target); err != nil {
		t.Fatal(err)
	}
	l.(*net.TCPListener).SetDeadline(time.Now().Add(time.Second))
	conn, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	l.Close()
	if err = CheckHost(t.Context(), target); err == nil {
		t.Fatal("closed port was reachable")
	}
	if err = CheckHost(t.Context(), t.TempDir()); err == nil {
		t.Fatal("unexpected TCP check for local directory")
	}
}
