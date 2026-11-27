package tests

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"diskflow/internal/benchmark"
	"diskflow/internal/connections"
	"diskflow/internal/database"
	"diskflow/internal/service"
	"encoding/pem"
	"fmt"
	"github.com/pkg/sftp"
	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sshKey(t *testing.T) (ed25519.PrivateKey, ssh.Signer) {
	t.Helper()
	_, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	sign, e := ssh.NewSignerFromKey(key)
	if e != nil {
		t.Fatal(e)
	}
	return key, sign
}

// Loopback SSH fixture serves exclusively the SFTP subsystem and Disk Flow worker.
func server(t *testing.T, clientKey ssh.PublicKey) (string, string) {
	t.Helper()
	_, host := sshKey(t)
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
		if ssh.FingerprintSHA256(k) != ssh.FingerprintSHA256(clientKey) {
			return nil, fmt.Errorf("unauthorized")
		}
		return nil, nil
	}}
	cfg.AddHostKey(host)
	// Like many OpenSSH servers, offer a second algorithm. The client only
	// enrolled the ED25519 key, while Go normally prefers ECDSA over ED25519.
	ec, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	alternate, e := ssh.NewSignerFromKey(ec)
	if e != nil {
		t.Fatal(e)
	}
	cfg.AddHostKey(alternate)
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { l.Close() })
	addr := l.Addr().String()
	known := filepath.Join(t.TempDir(), "known_hosts")
	hashed := knownhosts.HashHostname(knownhosts.Normalize(addr))
	if e = os.WriteFile(known, []byte(hashed+" "+string(ssh.MarshalAuthorizedKey(host.PublicKey()))), 0600); e != nil {
		t.Fatal(e)
	}
	go func() {
		for {
			raw, e := l.Accept()
			if e != nil {
				return
			}
			go func() {
				defer raw.Close()
				_, chs, req, e := ssh.NewServerConn(raw, cfg)
				if e != nil {
					return
				}
				go ssh.DiscardRequests(req)
				for n := range chs {
					if n.ChannelType() != "session" {
						n.Reject(ssh.UnknownChannelType, "unsupported")
						continue
					}
					ch, requests, e := n.Accept()
					if e != nil {
						return
					}
					go func() {
						defer ch.Close()
						for r := range requests {
							var data struct{ Text string }
							if ssh.Unmarshal(r.Payload, &data) != nil {
								r.Reply(false, nil)
								continue
							}
							switch {
							case r.Type == "subsystem" && data.Text == "sftp":
								r.Reply(true, nil)
								s, e := sftp.NewServer(ch)
								if e == nil {
									s.Serve()
									s.Close()
								}
								return
							case r.Type == "exec" && data.Text == "diskflow worker":
								r.Reply(true, nil)
								e := service.Worker(context.Background(), ch, ch)
								var status uint32
								if e != nil {
									status = 1
								}
								ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{status}))
								return
							default:
								r.Reply(false, nil)
							}
						}
					}()
				}
			}()
		}
	}()
	return addr, known
}
func TestRemoteTransports(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SSH_AUTH_SOCK", "")
	key, sign := sshKey(t)
	sshDir := filepath.Join(os.Getenv("HOME"), ".ssh")
	if e := os.Mkdir(sshDir, 0700); e != nil {
		t.Fatal(e)
	}
	keyFile := filepath.Join(sshDir, "id_ed25519")
	b, e := ssh.MarshalPrivateKey(key, "test")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(keyFile, pem.EncodeToMemory(b), 0600); e != nil {
		t.Fatal(e)
	}
	addr, known := server(t, sign.PublicKey())
	t.Setenv("DISKFLOW_HOME", t.TempDir())
	db, e := database.Open()
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	dir := t.TempDir()
	for _, proto := range []string{"sftp", "ssh"} {
		t.Run(proto, func(t *testing.T) {
			u := url.URL{Scheme: proto, Host: addr, Path: dir, User: url.User("tester")}
			p := connections.Profile{Name: proto, Target: u.String(), KeyFile: keyFile, KnownHosts: known}
			if proto == "sftp" {
				p.KeyFile = "" // Exercise automatic identity discovery.
			}
			if e := db.Add(p, ""); e != nil {
				t.Fatal(e)
			}
			c := benchmark.Default()
			c.Target = "@" + proto
			c.Size = 1 << 20
			c.Block = 4096
			c.Threads = 2
			c.Verify = true
			c.Durable = proto == "ssh"
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			r, e := (service.Service{Store: db}).Run(ctx, c, nil, nil)
			if e != nil {
				t.Fatal(e)
			}
			if !r.Verified || r.Summary.WriteBytes != c.Size || r.ID < 1 {
				t.Fatal(r)
			}
			files, _ := os.ReadDir(dir)
			if len(files) != 0 {
				t.Fatal("remote files remain")
			}
			if proto == "sftp" {
				c.Durable = true
				failed, e := (service.Service{Store: db}).Run(ctx, c, nil, nil)
				if e == nil || failed.Status != "failed" {
					t.Fatal("unsupported SFTP sync was hidden")
				}
				fs, _ := os.ReadDir(dir)
				if len(fs) != 0 {
					t.Fatal("cleanup after unsupported sync")
				}
			}
		})
	}
	// Replace the trusted server key and check the client fails closed.
	_, other := sshKey(t)
	c := benchmark.Default()
	c.Target = "@sftp"
	for _, tc := range []struct{ name, entry, want string }{
		{"changed", knownhosts.Line([]string{addr}, other.PublicKey()) + "\n", "key mismatch"},
		{"unknown", "", "key is unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if e := os.WriteFile(known, []byte(tc.entry), 0600); e != nil {
				t.Fatal(e)
			}
			r, e := (service.Service{Store: db}).Run(t.Context(), c, nil, nil)
			if e == nil || r.Status != "failed" || !strings.Contains(r.Error, tc.want) || !strings.Contains(r.Error, "SHA256:") {
				t.Fatalf("expected host verification failure with fingerprint, got %v", e)
			}
			got, e := os.ReadFile(known)
			if e != nil || string(got) != tc.entry {
				t.Fatal("known_hosts was modified", e)
			}
		})
	}
}
func TestNativeSMB(t *testing.T) {
	target := os.Getenv("DISKFLOW_TEST_SMB")
	if target == "" {
		t.Skip("requires a disposable SMB share")
	}
	t.Setenv("DISKFLOW_HOME", t.TempDir())
	keyring.MockInit()
	db, e := database.Open()
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = db.Add(connections.Profile{Name: "smb", Target: target}, os.Getenv("DISKFLOW_TEST_SMB_PASSWORD")); e != nil {
		t.Fatal(e)
	}
	c := benchmark.Default()
	c.Target = "@smb"
	c.Size = 1 << 20
	c.Block = 16 << 10
	c.Verify = true
	c.Durable = true
	r, e := (service.Service{Store: db}).Run(t.Context(), c, nil, nil)
	if e != nil || !r.Verified {
		t.Fatal(r.Error, e)
	}
}
