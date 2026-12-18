package bridge

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"oci-watch/internal/history"
)

var archiveName = regexp.MustCompile(`^watch-[0-9]{8}-[0-9]{6}-[0-9]+\.ndjson$`)

func historyDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "oci-watch", "history")
}

func (m *Monitor) createArchive() (*os.File, error) {
	if err := os.MkdirAll(m.dir, 0700); err != nil {
		return nil, err
	}
	return os.CreateTemp(m.dir, time.Now().Format("watch-20060102-150405-")+"*.ndjson")
}

func (m *Monitor) Archives() ([]string, error) {
	names := []string{}
	entries, err := os.ReadDir(m.dir)
	if m.dir == "" || err != nil && !os.IsNotExist(err) {
		return nil, errors.New("无法读取历史目录")
	}
	for _, entry := range entries {
		if entry.Type().IsRegular() && archiveName.MatchString(entry.Name()) {
			names = append(names, entry.Name())
		}
	}
	slices.Sort(names)
	slices.Reverse(names)
	return names, nil
}

func (m *Monitor) History(name string, available bool) (history.Page, error) {
	filter := ""
	if available {
		filter = "AVAILABLE"
	}
	return m.FilteredHistory(name, filter)
}

func (m *Monitor) FilteredHistory(name, filter string) (history.Page, error) {
	if m.dir == "" || !archiveName.MatchString(name) {
		return history.Page{}, errors.New("无效的历史文件")
	}
	root, err := os.OpenRoot(m.dir)
	if err != nil {
		return history.Page{}, errors.New("无法读取历史目录")
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return history.Page{}, errors.New("无效的历史文件")
	}
	f, err := root.Open(name)
	if err != nil {
		return history.Page{}, errors.New("无法打开历史文件")
	}
	defer f.Close()
	return history.ReadFiltered(f, 100, filter)
}
