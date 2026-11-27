package discovery

import (
	"os"
	"path/filepath"
	"testing"

	"diskflow/internal/connections"
)

func TestSSHSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".ssh")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("id_ed25519.pub", "public only")
	s, err := ReadSSHSettings("")
	if err != nil || s.ConfigPath != "" || s.DefaultKey != "" || len(s.Hosts) != 0 {
		t.Fatalf("missing defaults: %+v, %v", s, err)
	}
	write("config", "Host normal\n  HostName example.test\n")
	write("id_rsa", "")
	write("id_ed25519", "")
	write("work config", `Host lab
  HostName example.test
  User tester
  IdentityFile = "~/test keys/lab"
  UserKnownHostsFile "~/.ssh/lab hosts"
Host second
  HostName 2001:db8::1
Host jump
  ProxyJump gateway
Host *
  IdentityFile ~/.ssh/group-key
  Port 2222
Match exec "exit 1"
  User other
`)
	for _, tc := range []struct {
		path, config string
		want         []connections.Profile
	}{
		{"", "~/.ssh/config", []connections.Profile{{Name: "normal", Target: "sftp://example.test"}}},
		{"~/.ssh/work config", "~/.ssh/work config", []connections.Profile{
			{Name: "lab", Target: "sftp://tester@example.test:2222", KeyFile: "~/test keys/lab", KnownHosts: "~/.ssh/lab hosts"},
			{Name: "second", Target: "sftp://[2001:db8::1]:2222", KeyFile: "~/.ssh/group-key"},
		}},
	} {
		s, err := ReadSSHSettings(tc.path)
		if err != nil || s.ConfigPath != tc.config || s.DefaultKey != "~/.ssh/id_ed25519" || len(s.Hosts) != len(tc.want) {
			t.Fatalf("%q: %+v, %v", tc.path, s, err)
		}
		for i, want := range tc.want {
			if s.Hosts[i] != want {
				t.Errorf("got %+v, want %+v", s.Hosts[i], want)
			}
		}
	}
	for _, file := range []string{"~/.ssh/missing", "~/.ssh"} {
		if _, err := ReadSSHSettings(file); err == nil {
			t.Fatalf("accepted %s", file)
		}
	}
}
