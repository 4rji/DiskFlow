package transport

import (
	"context"
	"diskflow/internal/connections"
	"diskflow/internal/filesystem"
	"errors"
	"fmt"
	smb "github.com/hirochachacha/go-smb2"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
	"net"
	"net/url"
	"os"
	"path"
	"strings"
	"time"
)

type idleConn struct{ net.Conn }

func (c idleConn) Read(b []byte) (int, error) {
	c.SetReadDeadline(time.Now().Add(time.Minute))
	return c.Conn.Read(b)
}
func (c idleConn) Write(b []byte) (int, error) {
	c.SetWriteDeadline(time.Now().Add(time.Minute))
	return c.Conn.Write(b)
}
func address(u *url.URL, port string) string {
	if u.Port() != "" {
		port = u.Port()
	}
	return net.JoinHostPort(u.Hostname(), port)
}
func SSH(ctx context.Context, u *url.URL, p connections.Profile) (*ssh.Client, error) {
	kh := p.KnownHosts
	if kh == "" {
		kh = "~/.ssh/known_hosts"
	}
	check, e := knownhosts.New(connections.HomePath(kh))
	if e != nil {
		return nil, fmt.Errorf("known_hosts: %w", e)
	}
	password, e := p.Secret()
	if e != nil {
		return nil, e
	}
	var methods []ssh.AuthMethod
	if p.KeyFile != "" {
		b, e := os.ReadFile(connections.HomePath(p.KeyFile))
		if e != nil {
			return nil, e
		}
		key, e := ssh.ParsePrivateKey(b)
		if e != nil && password != "" {
			key, e = ssh.ParsePrivateKeyWithPassphrase(b, []byte(password))
		}
		if e != nil {
			return nil, e
		}
		methods = append(methods, ssh.PublicKeys(key))
	}
	if socket := os.Getenv("SSH_AUTH_SOCK"); socket != "" {
		if a, e := net.DialTimeout("unix", socket, 3*time.Second); e == nil {
			defer a.Close()
			methods = append(methods, ssh.PublicKeysCallback(agent.NewClient(a).Signers))
		}
	}
	if password != "" {
		methods = append(methods, ssh.Password(password))
	}
	user := u.User.Username()
	if user == "" {
		user = os.Getenv("USER")
	}
	addr := address(u, "22")
	d := net.Dialer{Timeout: 10 * time.Second}
	raw, e := d.DialContext(ctx, "tcp", addr)
	if e != nil {
		return nil, e
	}
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	defer stop()
	conn, ch, req, e := ssh.NewClientConn(idleConn{raw}, addr, &ssh.ClientConfig{User: user, Auth: methods, HostKeyCallback: check})
	if e != nil {
		raw.Close()
		return nil, e
	}
	return ssh.NewClient(conn, ch, req), nil
}

type remote struct {
	base              string
	space             func(string) (uint64, error)
	mkdir             func(string) error
	open              func(string, int) (filesystem.File, error)
	remove, removeDir func(string) error
	close             func() error
}

func (r *remote) Direct() bool               { return false }
func (r *remote) Available() (uint64, error) { return r.space(r.base) }
func (r *remote) Workspace() (filesystem.Workspace, error) {
	dir := path.Join(r.base, ID())
	if e := r.mkdir(dir); e != nil {
		return nil, e
	}
	return &remoteWork{r, dir}, nil
}

type remoteWork struct {
	*remote
	dir string
}

func (w *remoteWork) Create(n string, d bool) (filesystem.File, error) {
	if d {
		return nil, fmt.Errorf("direct I/O unavailable")
	}
	return w.open(path.Join(w.dir, n), os.O_RDWR|os.O_CREATE|os.O_EXCL)
}
func (w *remoteWork) Open(n string, d bool) (filesystem.File, error) {
	if d {
		return nil, fmt.Errorf("direct I/O unavailable")
	}
	return w.open(path.Join(w.dir, n), os.O_RDWR)
}
func (w *remoteWork) Remove(n string) error { return w.remove(path.Join(w.dir, n)) }
func (w *remoteWork) Close() error          { return w.removeDir(w.dir) }
func Connect(ctx context.Context, u *url.URL, p connections.Profile) (filesystem.Storage, func() error, error) {
	if u.Scheme == "file" {
		return Local(u.Path), func() error { return nil }, nil
	}
	r := &remote{base: u.Path}
	if r.base == "" {
		r.base = "."
	}
	switch u.Scheme {
	case "sftp":
		c, e := SSH(ctx, u, p)
		if e != nil {
			return nil, nil, e
		}
		s, e := sftp.NewClient(c)
		if e != nil {
			c.Close()
			return nil, nil, e
		}
		r.space = func(n string) (uint64, error) {
			v, e := s.StatVFS(n)
			if e != nil {
				return 0, e
			}
			if v.Flag&1 != 0 {
				return 0, fmt.Errorf("read-only filesystem")
			}
			return v.Frsize * v.Bavail, nil
		}
		r.mkdir = s.Mkdir
		r.open = func(n string, f int) (filesystem.File, error) { return s.OpenFile(n, f) }
		r.remove = s.Remove
		r.removeDir = s.RemoveDirectory
		r.close = func() error { return errors.Join(s.Close(), c.Close()) }
	case "smb":
		secret, e := p.Secret()
		if e != nil {
			return nil, nil, e
		}
		d := net.Dialer{Timeout: 10 * time.Second}
		raw, e := d.DialContext(ctx, "tcp", address(u, "445"))
		if e != nil {
			return nil, nil, e
		}
		dial := smb.Dialer{Initiator: &smb.NTLMInitiator{User: u.User.Username(), Password: secret}}
		s, e := dial.DialContext(ctx, idleConn{raw})
		if e != nil {
			raw.Close()
			return nil, nil, e
		}
		share, rest, _ := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/")
		fs, e := s.Mount(share)
		if e != nil {
			s.Logoff()
			raw.Close()
			return nil, nil, e
		}
		r.base = rest
		if rest == "" {
			r.base = "."
		}
		r.space = func(n string) (uint64, error) {
			v, e := fs.Statfs(n)
			if e != nil {
				return 0, e
			}
			return v.AvailableBlockCount() * v.BlockSize() * v.FragmentSize(), nil
		}
		r.mkdir = func(n string) error { return fs.Mkdir(n, 0700) }
		r.open = func(n string, flag int) (filesystem.File, error) { return fs.OpenFile(n, flag, 0600) }
		r.remove = fs.Remove
		r.removeDir = fs.Remove
		r.close = func() error {
			protocolErr := errors.Join(fs.Umount(), s.Logoff())
			closeErr := raw.Close()
			// Some servers close the transport as soon as they acknowledge logoff.
			if errors.Is(closeErr, net.ErrClosed) {
				closeErr = nil
			}
			return errors.Join(protocolErr, closeErr)
		}
	default:
		return nil, nil, fmt.Errorf("invalid storage protocol")
	}
	return r, r.close, nil
}
