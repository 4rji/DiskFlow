package reports

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"diskflow/internal/benchmark"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// DeleteExport accepts a path chosen by the user. Inspect the file before
// prompting, then check that the confirmed file still occupies that path.
func DeleteExport(path string, confirm func(string) (bool, error)) (bool, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return false, err
	}
	defer f.Close()
	before, err := f.Stat()
	if err != nil {
		return false, err
	}
	if !before.Mode().IsRegular() || !isExport(f, before.Size()) {
		return false, fmt.Errorf("choose a Disk Flow JSON, CSV or HTML report")
	}
	ok, err := confirm(path)
	if err != nil || !ok {
		return false, err
	}
	current, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	if !os.SameFile(before, current) || before.Size() != current.Size() || !before.ModTime().Equal(current.ModTime()) {
		return false, fmt.Errorf("the selected file changed; select it again")
	}
	if err := os.Remove(path); err != nil {
		return false, err
	}
	return true, nil
}

func isExport(f *os.File, size int64) bool {
	reader := bufio.NewReader(f)
	first, err := reader.Peek(1)
	if err != nil {
		return false
	}
	switch first[0] {
	case '{':
		var result benchmark.Result
		original := sha256.New()
		if err := json.NewDecoder(io.TeeReader(reader, original)).Decode(&result); err != nil || result.ID < 1 || result.Started.IsZero() {
			return false
		}
		// Compare the complete file, including any trailing data, to our export.
		rendered := sha256.New()
		if err := Write(rendered, "json", result); err != nil {
			return false
		}
		if _, err := io.Copy(original, reader); err != nil {
			return false
		}
		return bytes.Equal(original.Sum(nil), rendered.Sum(nil))
	case '<':
		const suffix = "</table></html>"
		prefix, err := reader.Peek(len(htmlPrefix))
		if err != nil || string(prefix) != htmlPrefix {
			return false
		}
		reader.Discard(len(prefix))
		// The session ID is followed by the exact title and style from our template.
		part, _ := reader.Peek(80)
		id, rest, ok := strings.Cut(string(part), "</title>")
		n, err := strconv.ParseInt(id, 10, 64)
		if !ok || err != nil || n < 1 || !strings.HasPrefix(rest, "<style>body{font:16px system-ui;") {
			return false
		}
		end := make([]byte, len(suffix))
		_, err = f.ReadAt(end, size-int64(len(end)))
		return err == nil && string(end) == suffix
	case 's':
		r := csv.NewReader(reader)
		header, err := r.Read()
		if err != nil || !slices.Equal(header, csvHeader) {
			return false
		}
		var session string
		for {
			row, err := r.Read()
			if errors.Is(err, io.EOF) {
				return true
			}
			if err != nil {
				return false
			}
			id, err := strconv.ParseInt(row[0], 10, 64)
			if err != nil || id < 1 || (session != "" && row[0] != session) {
				return false
			}
			session = row[0]
		}
	}
	return false
}
