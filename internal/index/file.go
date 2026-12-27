package index

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

const (
	IndexName         = ".ticket-index.gob"
	indexTempPrefix   = IndexName + ".tmp-"
	indexSaveAttempts = 5
)

type State string

const StateOK, StateUnavailable, StateCorrupt State = "ok", "недоступен", "повреждён"

var (
	errIndexNotRegular, errIndexChanged                    = errors.New("index is not a regular file"), errors.New("index changed while opening")
	indexReadDir, indexRemove, indexSameFile, indexReadAll = os.ReadDir, os.Remove, os.SameFile, io.ReadAll
	indexWrite, indexRenameFile, indexSeq                  = func(f *os.File, b []byte) (int, error) { return f.Write(b) }, renameIndex, atomic.Uint64{}
)

func Load(dir string) (*Snapshot, State, error) {
	info, err := os.Lstat(filepath.Join(dir, IndexName))
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, StateUnavailable, nil
	case err != nil:
		return nil, StateUnavailable, err
	case !info.Mode().IsRegular():
		return nil, StateUnavailable, errIndexNotRegular
	}
	f, err := openIndexFile(filepath.Join(dir, IndexName))
	if err != nil {
		return nil, StateUnavailable, err
	}
	defer f.Close()
	opened, err := f.Stat()
	switch {
	case err != nil:
		return nil, StateUnavailable, err
	case !opened.Mode().IsRegular():
		return nil, StateUnavailable, errIndexNotRegular
	case !indexSameFile(info, opened):
		return nil, StateUnavailable, errIndexChanged
	}
	raw, err := indexReadAll(f)
	if err != nil {
		return nil, StateUnavailable, err
	}
	snap, err := Decode(raw)
	if err != nil {
		return nil, StateCorrupt, err
	}
	return snap, StateOK, nil
}

func Save(dir string, snap *Snapshot, sources []Source) error {
	data, err := Encode(snap)
	if err != nil {
		return err
	}
	if err = cleanupLeftovers(dir); err != nil {
		return err
	}
	temp, f := "", (*os.File)(nil)
	for range indexSaveAttempts {
		temp = filepath.Join(dir, fmt.Sprintf("%s%d-%d-%d", indexTempPrefix, os.Getpid(), time.Now().UnixNano(), indexSeq.Add(1)))
		if f, err = createIndexTemp(temp, dir, sources); !errors.Is(err, os.ErrExist) {
			break
		}
	}
	if err != nil {
		return err
	}
	n, err := indexWrite(f, data)
	if err == nil && n == len(data) {
		err = f.Sync()
	} else if err == nil {
		err = io.ErrShortWrite
	}
	err = errors.Join(err, f.Close())
	if err == nil {
		err = indexRenameFile(temp, filepath.Join(dir, IndexName))
	}
	if err == nil {
		return nil
	}
	return errors.Join(err, indexRemove(temp))
}

func cleanupLeftovers(dir string) error {
	entries, err := indexReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), indexTempPrefix) {
			continue
		}
		if err := indexRemove(filepath.Join(dir, entry.Name())); err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}
