//go:build desktop || production || dev

package main

import (
	"context"
	"diskflow/frontend"
	"diskflow/internal/benchmark"
	"diskflow/internal/connections"
	"diskflow/internal/database"
	"diskflow/internal/discovery"
	"diskflow/internal/reports"
	"diskflow/internal/service"
	"diskflow/internal/transport"
	_ "embed"
	"errors"
	"fmt"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed build/appicon.png
var appIcon []byte

type App struct {
	ctx    context.Context
	db     *database.Store
	mu     sync.Mutex
	cancel context.CancelFunc
	gate   *benchmark.Gate
	done   chan struct{}
}

func (a *App) Devices() ([]discovery.Device, error)       { return discovery.List(a.ctx) }
func (a *App) History() ([]benchmark.Result, error)       { return a.db.History() }
func (a *App) Session(id int64) (benchmark.Result, error) { return a.db.Get(id) }
func (a *App) confirmDelete(title, message string) (bool, error) {
	// The Linux Wails backend passes the message as a GTK format string
	// and uses the standard Yes/No buttons.
	if runtime.GOOS == "linux" {
		message = strings.ReplaceAll(message, "%", "%%")
	}
	answer, err := wr.MessageDialog(a.ctx, wr.MessageDialogOptions{
		Type: wr.QuestionDialog, Title: title, Message: message, Buttons: []string{"Cancel", "Delete"},
		DefaultButton: "Cancel", CancelButton: "Cancel",
	})
	return answer == "Delete" || answer == "Yes", err
}
func (a *App) DeleteSessions(ids []int64) (bool, error) {
	if len(ids) == 0 {
		return false, nil
	}
	target := fmt.Sprintf("%d sessions", len(ids))
	if len(ids) == 1 {
		target = fmt.Sprintf("session #%d", ids[0])
	}
	ok, err := a.confirmDelete("Delete from history?", "Permanently delete "+target+" and the associated measurements from local history?")
	if err != nil || !ok {
		return false, err
	}
	err = a.db.DeleteSessions(ids)
	return err == nil, err
}
func (a *App) CheckHost(target string) error { return transport.CheckHost(a.ctx, target) }
func (a *App) SSHSettings(path string) (discovery.SSHSettings, error) {
	return discovery.ReadSSHSettings(path)
}
func (a *App) UpdateSSHFiles(p connections.Profile) error             { return a.db.UpdateSSHFiles(p) }
func (a *App) Profiles() ([]connections.Profile, error)               { return a.db.Profiles() }
func (a *App) SaveProfile(p connections.Profile, secret string) error { return a.db.Add(p, secret) }
func (a *App) RemoveProfile(name string) error                        { return a.db.DeleteProfile(name) }
func (a *App) Browse() (string, error) {
	return wr.OpenDirectoryDialog(a.ctx, wr.OpenDialogOptions{Title: "Select benchmark directory"})
}
func (a *App) BrowseSSHFile(kind, current string) (string, error) {
	titles := map[string]string{"config": "Choose SSH config", "key": "Choose SSH private key", "known_hosts": "Choose known hosts file"}
	title, ok := titles[kind]
	if !ok {
		return "", fmt.Errorf("unknown SSH file type")
	}
	dir := connections.HomePath("~/.ssh")
	if current != "" {
		path := connections.HomePath(current)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			dir = filepath.Dir(path)
		}
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		dir, _ = os.UserHomeDir()
	}
	return wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{Title: title, DefaultDirectory: dir, ShowHiddenFiles: true})
}
func (a *App) Home() string { s, _ := os.UserHomeDir(); return s }
func (a *App) Start(c benchmark.Config) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		return fmt.Errorf("a benchmark is active")
	}
	if e := c.Validate(); e != nil {
		return e
	}
	ctx, cancel := context.WithCancel(a.ctx)
	g := &benchmark.Gate{}
	done := make(chan struct{})
	a.gate = g
	a.cancel = cancel
	a.done = done
	go func() {
		defer cancel()
		r, e := (service.Service{Store: a.db}).Run(ctx, c, g, func(v *benchmark.Sample) { wr.EventsEmit(a.ctx, "sample", v) })
		msg := ""
		if e != nil {
			msg = e.Error()
		}
		a.mu.Lock()
		a.cancel = nil
		close(done)
		a.mu.Unlock()
		wr.EventsEmit(a.ctx, "finished", r, msg)
	}()
	return nil
}
func (a *App) Pause(on bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		a.gate.Pause(on)
	}
}
func (a *App) Cancel() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		a.cancel()
	}
}
func (a *App) Export(id int64, format string) (string, error) {
	r, e := a.db.Get(id)
	if e != nil {
		return "", e
	}
	p, e := wr.SaveFileDialog(a.ctx, wr.SaveDialogOptions{DefaultFilename: fmt.Sprintf("disk-flow-%d.%s", id, format)})
	if e != nil || p == "" {
		return "", e
	}
	f, e := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return "", e
	}
	e = errors.Join(reports.Write(f, format, r), f.Close())
	if e != nil {
		os.Remove(p)
	}
	return p, e
}
func (a *App) DeleteExportedReport() (string, error) {
	path, err := wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{
		Title:   "Choose a Disk Flow report to delete",
		Filters: []wr.FileFilter{{DisplayName: "Disk Flow reports", Pattern: "*.json;*.csv;*.html"}, {DisplayName: "All files", Pattern: "*"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	deleted, err := reports.DeleteExport(path, func(file string) (bool, error) {
		return a.confirmDelete("Delete exported report?", "Permanently delete this file?\n\n"+file)
	})
	if !deleted {
		return "", err
	}
	return path, nil
}
func main() {
	db, e := database.Open()
	if e != nil {
		log.Fatal(e)
	}
	defer db.Close()
	app := &App{db: db}
	assets, e := fs.Sub(frontend.Assets, "dist")
	if e != nil {
		log.Fatal(e)
	}
	e = wails.Run(&options.App{Title: "Disk Flow", Linux: &linux.Options{Icon: appIcon, WebviewGpuPolicy: linux.WebviewGpuPolicyNever}, Width: 1370, Height: 890, MinWidth: 920, MinHeight: 620, BackgroundColour: options.NewRGB(13, 16, 22), AssetServer: &assetserver.Options{Assets: assets}, OnStartup: func(ctx context.Context) { app.ctx = ctx }, OnBeforeClose: func(ctx context.Context) bool {
		app.mu.Lock()
		if app.cancel == nil {
			app.mu.Unlock()
			return false
		}
		app.cancel()
		done := app.done
		app.mu.Unlock()
		go func() { <-done; time.Sleep(25 * time.Millisecond); wr.Quit(ctx) }()
		return true
	}, Bind: []any{app}})
	if e != nil {
		log.Fatal(e)
	}
}
