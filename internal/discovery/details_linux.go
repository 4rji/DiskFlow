package discovery

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type block struct {
	Path, Model, Tran, Type string
	Children                []block
}

func enrich(ctx context.Context, ds []Device) {
	c, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	data, e := exec.CommandContext(c, "lsblk", "--tree", "-J", "-p", "-o", "PATH,MODEL,TRAN,TYPE").Output()
	if e != nil {
		return
	}
	var tree struct{ Blockdevices []block }
	if json.Unmarshal(data, &tree) != nil {
		return
	}
	var walk func(block, string, string, bool, string)
	walk = func(b block, model, link string, encrypted bool, physical string) {
		if b.Type == "disk" {
			physical = b.Path
		}
		if b.Model != "" {
			model = strings.TrimSpace(b.Model)
		}
		if b.Tran != "" {
			link = b.Tran
		}
		encrypted = encrypted || b.Type == "crypt"
		for i := range ds {
			d := &ds[i]
			a, _ := filepath.EvalSymlinks(d.Source)
			z, _ := filepath.EvalSymlinks(b.Path)
			if a == "" || a != z {
				continue
			}
			d.Model = model
			d.Interface = link
			if encrypted {
				d.Encryption = "Encrypted"
			}
			if physical != "" {
				p := "/sys/class/block/" + filepath.Base(physical) + "/device/"
				for _, file := range []string{"current_link_speed", "speed"} {
					if raw, e := os.ReadFile(p + file); e == nil {
						d.Speed = strings.TrimSpace(string(raw))
						break
					}
				}
				var smart struct {
					Smart_status *struct{ Passed bool }
					Temperature  *struct{ Current float64 }
				}
				buf, _ := exec.CommandContext(c, "smartctl", "-j", "-a", physical).Output()
				if json.Unmarshal(buf, &smart) == nil {
					if smart.Smart_status != nil {
						d.Health = "Passed"
						if !smart.Smart_status.Passed {
							d.Health = "Failed"
						}
					}
					if smart.Temperature != nil {
						d.Temperature = &smart.Temperature.Current
					}
				}
			}
		}
		for _, child := range b.Children {
			walk(child, model, link, encrypted, physical)
		}
	}
	for _, b := range tree.Blockdevices {
		walk(b, "", "", false, "")
	}
}
