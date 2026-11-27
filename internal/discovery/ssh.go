package discovery

import (
	"bufio"
	"cmp"
	"diskflow/internal/connections"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path"
	"strings"
)

type SSHSettings struct {
	ConfigPath string
	DefaultKey string
	Hosts      []connections.Profile
}

type sshBlock struct {
	patterns                          []string
	host, user, port, key, knownHosts string
	proxy                             bool
}

func (b sshBlock) matches(alias string) bool {
	match := false
	for _, pattern := range b.patterns {
		name, exclude := strings.CutPrefix(pattern, "!")
		ok, _ := path.Match(strings.ToLower(name), strings.ToLower(alias))
		if ok && exclude {
			return false
		}
		match = match || ok
	}
	return match
}

// ReadSSHSettings imports concrete hosts locally. An empty path selects the
// optional user config. An explicitly selected file must be readable.
func ReadSSHSettings(file string) (SSHSettings, error) {
	s := SSHSettings{DefaultKey: connections.DefaultSSHKey(), Hosts: []connections.Profile{}}
	selected := file != ""
	file = cmp.Or(file, "~/.ssh/config")
	info, err := os.Stat(connections.HomePath(file))
	if !selected && errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if !info.Mode().IsRegular() {
		return s, fmt.Errorf("select a regular SSH config file")
	}
	f, err := os.Open(connections.HomePath(file))
	if err != nil {
		return s, err
	}
	defer f.Close()
	s.ConfigPath = file

	// Global directives and matching Host sections apply in file order.
	// Never execute Match commands or expand wildcards into new targets.
	blocks := []sshBlock{{patterns: []string{"*"}}}
	var aliases []string
	seen := make(map[string]bool)
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		line, _, _ := strings.Cut(scan.Text(), "#")
		line = strings.TrimSpace(line)
		i := strings.IndexAny(line, " \t=")
		if i < 1 {
			continue
		}
		v := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line[i:]), "="))
		v = strings.Trim(v, "\"")
		cur := &blocks[len(blocks)-1]
		switch strings.ToLower(line[:i]) {
		case "host":
			names := strings.Fields(v)
			blocks = append(blocks, sshBlock{patterns: names})
			for _, n := range names {
				if !seen[strings.ToLower(n)] && !strings.ContainsAny(n, "*?!%/[]") {
					aliases = append(aliases, n)
					seen[strings.ToLower(n)] = true
				}
			}
		case "match":
			blocks = append(blocks, sshBlock{})
		case "hostname":
			cur.host = cmp.Or(cur.host, v)
		case "user":
			cur.user = cmp.Or(cur.user, v)
		case "port":
			cur.port = cmp.Or(cur.port, v)
		case "identityfile":
			cur.key = cmp.Or(cur.key, v)
		case "userknownhostsfile":
			cur.knownHosts = cmp.Or(cur.knownHosts, v)
		case "proxyjump", "proxycommand":
			cur.proxy = cur.proxy || !strings.EqualFold(v, "none")
		}
	}
	if err := scan.Err(); err != nil {
		return s, err
	}
	for _, alias := range aliases {
		var config sshBlock
		for _, b := range blocks {
			if b.matches(alias) {
				config.host = cmp.Or(config.host, b.host)
				config.user = cmp.Or(config.user, b.user)
				config.port = cmp.Or(config.port, b.port)
				config.key = cmp.Or(config.key, b.key)
				config.knownHosts = cmp.Or(config.knownHosts, b.knownHosts)
				config.proxy = config.proxy || b.proxy
			}
		}
		host := strings.ReplaceAll(cmp.Or(config.host, alias), "%h", alias)
		if config.proxy || strings.Contains(host, "%") {
			continue
		}
		if config.port != "" {
			host = net.JoinHostPort(host, config.port)
		} else if strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
		u := url.URL{Scheme: "sftp", Host: host}
		if config.user != "" {
			u.User = url.User(config.user)
		}
		s.Hosts = append(s.Hosts, connections.Profile{Name: alias, Target: u.String(), KeyFile: config.key, KnownHosts: config.knownHosts})
	}
	return s, nil
}
