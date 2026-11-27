package discovery

import (
	"bufio"
	"diskflow/internal/connections"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// SSHProfiles returns concrete hosts explicitly configured in the user's main
// OpenSSH config. It never connects to a host during discovery.
func SSHProfiles() []connections.Profile {
	home, e := os.UserHomeDir()
	if e != nil {
		return nil
	}
	f, e := os.Open(filepath.Join(home, ".ssh", "config"))
	if e != nil {
		return nil
	}
	defer f.Close()
	type entry struct {
		names                 []string
		host, user, port, key string
		unsupported           bool
	}
	var cur entry
	out := []connections.Profile{}
	flush := func() {
		if cur.unsupported {
			return
		}
		for _, alias := range cur.names {
			if strings.ContainsAny(alias, "*?!%/") {
				continue
			}
			host := cur.host
			if host == "" {
				host = alias
			}
			host = strings.ReplaceAll(host, "%h", alias)
			if strings.Contains(host, "%") {
				continue
			}
			if cur.port != "" {
				host = net.JoinHostPort(host, cur.port)
			} else if strings.Contains(host, ":") {
				host = "[" + host + "]"
			}
			u := url.URL{Scheme: "sftp", Host: host}
			if cur.user != "" {
				u.User = url.User(cur.user)
			}
			out = append(out, connections.Profile{Name: alias, Target: u.String(), KeyFile: cur.key})
		}
	}
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		line, _, _ := strings.Cut(scan.Text(), "#")
		fields := strings.Fields(strings.Replace(line, "=", " ", 1))
		if len(fields) < 2 {
			continue
		}
		v := strings.Trim(strings.Join(fields[1:], " "), "\x22")
		switch strings.ToLower(fields[0]) {
		case "host":
			flush()
			cur = entry{names: fields[1:]}
		case "match":
			flush()
			cur = entry{}
		case "hostname":
			cur.host = v
		case "user":
			cur.user = v
		case "port":
			cur.port = v
		case "identityfile":
			if cur.key == "" {
				cur.key = v
			}
		case "proxyjump", "proxycommand":
			cur.unsupported = true
		}
	}
	flush()
	return out
}
