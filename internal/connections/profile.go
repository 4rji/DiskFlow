package connections

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/zalando/go-keyring"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type Profile struct {
	Name, Target, KeyFile, KnownHosts string
	HasSecret                         bool
}

// DefaultSSHKey checks conventional filenames without opening any key material.
func DefaultSSHKey() string {
	for _, name := range []string{"id_ed25519", "id_ecdsa", "id_rsa"} {
		path := "~/.ssh/" + name
		if info, err := os.Stat(HomePath(path)); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	return ""
}

func Parse(target string) (*url.URL, error) {
	if !strings.Contains(target, "://") {
		if target == "" {
			return nil, fmt.Errorf("choose a target directory")
		}
		abs, e := filepath.Abs(target)
		return &url.URL{Scheme: "file", Path: abs}, e
	}
	u, e := url.Parse(target)
	if e != nil {
		return nil, fmt.Errorf("invalid target URL")
	}
	if u.User != nil {
		if _, ok := u.User.Password(); ok {
			return nil, fmt.Errorf("store passwords in the connection manager")
		}
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("queries and fragments are unsupported")
	}
	switch u.Scheme {
	case "file":
		if u.Host != "" || !filepath.IsAbs(u.Path) {
			return nil, fmt.Errorf("file URL requires an absolute local path")
		}
	case "sftp", "smb", "ssh", "iperf3":
		if u.Hostname() == "" || strings.ContainsAny(u.Hostname(), " \t\r\n/") {
			return nil, fmt.Errorf("invalid hostname")
		}
		if u.Scheme == "smb" && (strings.Trim(u.Path, "/") == "" || strings.ContainsAny(u.Path, `\:*`)) {
			return nil, fmt.Errorf("specify an SMB share and directory")
		}
	default:
		return nil, fmt.Errorf("unsupported protocol %q (use a local mount path for NFS)", u.Scheme)
	}
	return u, nil
}
func (p Profile) account() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(p.Name+"\x00"+p.Target)))
}
func (p Profile) Secret() (string, error) {
	if !p.HasSecret {
		return "", nil
	}
	return keyring.Get("Disk Flow", p.account())
}
func (p Profile) SetSecret(s string) error { return keyring.Set("Disk Flow", p.account(), s) }
func (p Profile) Forget() error {
	if !p.HasSecret {
		return nil
	}
	e := keyring.Delete("Disk Flow", p.account())
	if errors.Is(e, keyring.ErrNotFound) {
		return nil
	}
	return e
}
func HomePath(p string) string {
	if strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, p[2:])
	}
	return p
}
