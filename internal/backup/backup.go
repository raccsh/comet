// Package backup creates timestamped tar archives of the journal data
// directory. Safety rules:
//   - archives are only ever created, never deleted or overwritten
//   - the archive name embeds the creation timestamp, so collisions
//     effectively never happen; if one does, a numeric suffix is added
//   - the backup path must differ from the data path (validated in config)
package backup

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/raccsh/comet/internal/config"
)

// Create writes journal-<timestamp>.tar of everything inside cfg.DataPath
// into cfg.BackupPath and returns the archive path.
func Create(cfg config.Config, now time.Time) (string, error) {
	if err := cfg.Validate(); err != nil {
		return "", err
	}
	if err := os.MkdirAll(cfg.BackupPath, 0o700); err != nil {
		return "", fmt.Errorf("create backup path: %w", err)
	}

	// Exclusive-create loop: we claim the name with O_EXCL, so there is no
	// stat/create race and no way to overwrite. os.ErrExist picks the next
	// suffix; any other error aborts (a permission problem must not spin).
	stamp := now.Format("2006-01-02_150405")
	var f *os.File
	path := filepath.Join(cfg.BackupPath, "journal-"+stamp+".tar")
	for i := 1; ; i++ {
		if i > 1 {
			path = filepath.Join(cfg.BackupPath, fmt.Sprintf("journal-%s-%d.tar", stamp, i))
		}
		ff, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			f = ff
			break
		}
		if !errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("create archive: %w", err)
		}
	}

	tw := tar.NewWriter(f)

	files, err := os.ReadDir(cfg.DataPath)
	if err != nil {
		f.Close()
		return "", fmt.Errorf("read data path: %w", err)
	}

	for _, fi := range files {
		if fi.IsDir() {
			continue
		}
		info, err := fi.Info()
		if err != nil {
			f.Close()
			return "", err
		}
		if info.Mode().IsRegular() {
			if err := addFile(tw, filepath.Join(cfg.DataPath, fi.Name()), fi.Name()); err != nil {
				f.Close()
				return "", err
			}
		}
	}
	// Close in order: tar writer flushes its buffer, then the file is
	// fsynced so a completed backup survives a power cut uncorrupted. A
	// backup that "exists" but is truncated would be worse than none,
	// because the timestamped name guarantees it is never rewritten.
	if err := tw.Close(); err != nil {
		f.Close()
		return "", fmt.Errorf("finish archive: %w", err)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return "", fmt.Errorf("sync archive: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("close archive: %w", err)
	}
	return path, nil
}

func addFile(tw *tar.Writer, full, name string) error {
	f, err := os.Open(full)
	if err != nil {
		return fmt.Errorf("open %s: %w", name, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	hdr := &tar.Header{
		Name:     filepath.ToSlash(name),
		Mode:     int64(info.Mode().Perm()),
		Size:     info.Size(),
		ModTime:  info.ModTime(),
		Typeflag: tar.TypeReg,
	}
	if err := tw.WriteHeader(hdr); err != nil {
		return fmt.Errorf("write header %s: %w", name, err)
	}
	if _, err := io.Copy(tw, f); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	return nil
}

// List returns existing archives, oldest first.
func List(cfg config.Config) ([]string, error) {
	files, err := os.ReadDir(cfg.BackupPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, f := range files {
		if !f.IsDir() && strings.HasSuffix(f.Name(), ".tar") {
			out = append(out, filepath.Join(cfg.BackupPath, f.Name()))
		}
	}
	return out, nil
}
