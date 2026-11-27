package telemetry

import (
	"context"
	"os"
	"path/filepath"
)

func physicalDevice(_ context.Context, source string) string {
	dev, e := filepath.EvalSymlinks(source)
	if e != nil {
		return ""
	}
	entry, e := filepath.EvalSymlinks("/sys/class/block/" + filepath.Base(dev))
	if e != nil {
		return ""
	}
	if _, e = os.Stat(filepath.Join(entry, "partition")); e == nil {
		entry = filepath.Dir(entry)
	}
	return "/dev/" + filepath.Base(entry)
}
