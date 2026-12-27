package index

import (
	"fmt"
	"strings"
	"time"

	"ticket/internal/domain"
)

// Record is one filesystem-independent index entry built from a ticket file's
// name, location, raw bytes and stat metadata.
type Record struct {
	Number   string
	Status   string
	Where    string
	Type     string
	Priority string
	Project  string
	Title    string
	Sections []Section
	Snippet  string
	Name     string
	Size     int64
	ModTime  time.Time
}

// BuildRecord builds an index record from the ticket file name, location,
// raw bytes and stat metadata. The file name owns the number and status; the
// H1 number must match it and the location must be main, archive or deleted.
func BuildRecord(name, where string, raw []byte, size int64, mod time.Time) (Record, error) {
	n, status, err := domain.ParseFilename(name)
	if err != nil {
		return Record{}, err
	}
	if !validWhere(where) {
		return Record{}, fmt.Errorf("расположение %q не из main, archive, deleted", where)
	}
	header, err := domain.ParseHeader(raw)
	if err != nil {
		return Record{}, err
	}
	if header.Number != n {
		return Record{}, fmt.Errorf("номер H1 %d не совпадает с именем файла %d", header.Number, n)
	}
	sections := SplitSections(raw)
	return Record{
		Number:   fmt.Sprintf("T-%04d", n),
		Status:   string(status),
		Where:    where,
		Type:     string(header.Type),
		Priority: string(header.Priority),
		Project:  header.Project,
		Title:    header.Title,
		Sections: sections,
		Snippet:  dumpSnippet(sections),
		Name:     name,
		Size:     size,
		ModTime:  mod,
	}, nil
}

func validWhere(where string) bool {
	switch where {
	case "main", "archive", "deleted":
		return true
	default:
		return false
	}
}

// dumpSnippet returns the first non-blank line of the first body section that
// has one, in file order; the title section has no body.
func dumpSnippet(sections []Section) string {
	for _, sec := range sections {
		if sec.ID == sectionTitle {
			continue
		}
		for _, line := range sec.Lines {
			if strings.TrimSpace(line) != "" {
				return line
			}
		}
	}
	return ""
}
