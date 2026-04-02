package file

import (
	"os"
	"path/filepath"
	"sort"
	"time"
)

type FileInfoSlice []os.FileInfo

func (fis FileInfoSlice) Len() int           { return len(fis) }
func (fis FileInfoSlice) Swap(i, j int)      { fis[i], fis[j] = fis[j], fis[i] }
func (fis FileInfoSlice) Less(i, j int) bool { return fis[i].ModTime().Before(fis[j].ModTime()) }

func PathExists(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, err
}

func CreateDir(dir string) error {
	exists, err := PathExists(dir)
	if err != nil {
		return err
	}
	if !exists {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}
	return nil
}

func CreateTempDir(baseDir string) (string, error) {
	now := time.Now()
	dirName := now.Format("20060102")
	tempDir := filepath.Join(baseDir, dirName)

	if err := CreateDir(tempDir); err != nil {
		return "", err
	}
	return tempDir, nil
}

func ListFiles(dir string) ([]os.FileInfo, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	fis, err := f.Readdir(-1)
	if err != nil {
		return nil, err
	}
	return fis, nil
}

func SortFilesByModTime(files []os.FileInfo) {
	sort.Sort(FileInfoSlice(files))
}

func CleanOldFiles(dir string, keepCount int) (int, error) {
	files, err := ListFiles(dir)
	if err != nil {
		return 0, err
	}

	if len(files) <= keepCount {
		return 0, nil
	}

	SortFilesByModTime(files)

	removeCount := 0
	for _, f := range files[:len(files)-keepCount] {
		path := filepath.Join(dir, f.Name())
		if err := os.Remove(path); err != nil {
			continue
		}
		removeCount++
	}
	return removeCount, nil
}

func GetFileSize(path string) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func ReadLines(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	lines := make([]string, 0)
	for _, line := range splitLines(string(data)) {
		line = trimSpace(line)
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines, nil
}

func splitLines(s string) []string {
	var lines []string
	start := 0
	for i, r := range s {
		if r == '\n' || r == '\r' {
			if i > start {
				lines = append(lines, s[start:i])
			}
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

func trimSpace(s string) string {
	start := 0
	end := len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t') {
		end--
	}
	return s[start:end]
}
