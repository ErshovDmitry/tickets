package index

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ticket/internal/domain"
	"ticket/internal/store"
)

// Source is one readable ticket file found by Walk.
type Source struct {
	Name    string
	Path    string
	Where   string
	Size    int64
	ModTime time.Time
	Raw     []byte
}

// Warning reports a file or directory the walk could not use.
type Warning struct {
	Name   string
	Where  string
	Reason string
	Err    error
}

var (
	sourceReadable = store.SourceReadable
	readValidated  = store.ReadValidated
	readDir        = os.ReadDir
)

type location struct {
	where   string
	resolve func(string) (string, error)
	reason  func(error) string
}

var locations = []location{
	{where: "main", resolve: func(dir string) (string, error) { return dir, nil }, reason: store.ReadWarningReason},
	{where: "archive", resolve: store.ArchiveDir, reason: store.ArchiveWarningReason},
	{where: "deleted", resolve: store.DeletedDir, reason: store.DeletedWarningReason},
}

// Walk visits main, archive and deleted ticket locations under dir and returns
// every readable source plus the warnings for skipped or failed entries. A
// missing location is skipped; a broken location warns and does not stop the
// remaining locations. Entries inside a location are ordered by ticket number.
func Walk(dir string) ([]Source, []Warning) {
	var sources []Source
	var warnings []Warning
	for _, loc := range locations {
		resolved, err := loc.resolve(dir)
		if err != nil {
			name := filepath.Join(dir, loc.where)
			warnings = append(warnings, Warning{Name: name, Where: loc.where, Reason: loc.reason(err), Err: err})
			continue
		}
		if resolved == "" {
			continue
		}
		entries, err := readDir(resolved)
		if err != nil {
			warnings = append(warnings, Warning{Name: resolved, Where: loc.where, Reason: store.ReasonDirRead, Err: err})
			continue
		}
		collected, warns := collect(loc, resolved, entries)
		sources = append(sources, collected...)
		warnings = append(warnings, warns...)
	}
	return sources, warnings
}

type candidate struct {
	number int
	name   string
}

func collect(loc location, resolved string, entries []os.DirEntry) ([]Source, []Warning) {
	var (
		sources  []Source
		warnings []Warning
		order    []candidate
	)
	for _, de := range entries {
		name := de.Name()
		if skipEntry(name, de) {
			continue
		}
		if !de.Type().IsRegular() {
			warnings = append(warnings, Warning{Name: name, Where: loc.where, Reason: store.ReasonNotRegularFile, Err: errors.New("not a regular file")})
			continue
		}
		number, _, err := domain.ParseFilename(name)
		if err != nil {
			warnings = append(warnings, Warning{Name: name, Where: loc.where, Reason: store.ReasonBadName, Err: err})
			continue
		}
		order = append(order, candidate{number: number, name: name})
	}
	slices.SortFunc(order, func(a, b candidate) int { return cmp.Compare(a.number, b.number) })
	for _, c := range order {
		path := filepath.Join(resolved, c.name)
		// WHY: probe before open, so a denied source is not-readable, not a read error with another cause.
		if !sourceReadable(path) {
			warnings = append(warnings, Warning{Name: c.name, Where: loc.where, Reason: store.ReasonNotReadable, Err: errors.New("not readable")})
			continue
		}
		raw, info, err := readValidated(path)
		if err != nil {
			warnings = append(warnings, Warning{Name: c.name, Where: loc.where, Reason: loc.reason(err), Err: err})
			continue
		}
		sources = append(sources, Source{
			Name:    c.name,
			Path:    path,
			Where:   loc.where,
			Size:    info.Size(),
			ModTime: info.ModTime(),
			Raw:     raw,
		})
	}
	return sources, warnings
}

func skipEntry(name string, de os.DirEntry) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	if strings.HasSuffix(name, ".tmp") {
		return true
	}
	if de.IsDir() {
		return true
	}
	if !strings.HasSuffix(name, ".md") {
		return true
	}
	return !strings.HasPrefix(name, "T-")
}
