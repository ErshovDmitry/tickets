package store

import (
	"io"
	"os"
)

// ReadValidated reads path through the validated no-follow descriptor used by
// ticket reads: stat and content come from the same open handle. It returns no
// data on open, stat or read failure.
func ReadValidated(path string) (raw []byte, info os.FileInfo, err error) {
	f, err := openValidated(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	if info, err = f.Stat(); err != nil {
		return nil, nil, err
	}
	if raw, err = io.ReadAll(f); err != nil {
		return nil, nil, err
	}
	return raw, info, nil
}

// ArchiveDir exposes validArchiveDir for the index walker.
func ArchiveDir(dir string) (string, error) {
	return validArchiveDir(dir)
}

// DeletedDir exposes validDeletedDir for the index walker.
func DeletedDir(dir string) (string, error) {
	return validDeletedDir(dir)
}

const (
	ReasonNotRegularFile = reasonNotRegularFile
	ReasonBadName        = reasonBadName
	ReasonNotReadable    = reasonNotReadable
	ReasonDirRead        = reasonDirRead
)

// ReadWarningReason maps a main-store read error to its warning reason.
func ReadWarningReason(err error) string { return reasonOf(err) }

// ArchiveWarningReason maps an archive read error to its warning reason.
func ArchiveWarningReason(err error) string { return archiveReason(err) }

// DeletedWarningReason maps a deleted read error to its warning reason.
func DeletedWarningReason(err error) string { return deletedReason(err) }
