package database

import (
	"diskflow/internal/connections"
	"github.com/zalando/go-keyring"
	"testing"
)

func TestUpdateSSHFilesPreservesCredential(t *testing.T) {
	t.Setenv("DISKFLOW_HOME", t.TempDir())
	keyring.MockInit()
	db, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p := connections.Profile{Name: "lab", Target: "sftp://tester@lab"}
	if err := db.Add(p, "saved credential"); err != nil {
		t.Fatal(err)
	}
	p.KeyFile, p.KnownHosts = "~/keys/lab", "~/lab_hosts"
	if err := db.UpdateSSHFiles(p); err != nil {
		t.Fatal(err)
	}
	ps, err := db.Profiles()
	if err != nil || len(ps) != 1 {
		t.Fatal(ps, err)
	}
	secret, err := ps[0].Secret()
	p.HasSecret = true
	if err != nil || ps[0] != p || secret != "saved credential" {
		t.Fatal("SSH references or keyring state did not round-trip", err)
	}
	p.Target = "sftp://other"
	if err := db.UpdateSSHFiles(p); err == nil {
		t.Fatal("updated a different endpoint")
	}
}
