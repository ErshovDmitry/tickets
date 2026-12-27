package index

import (
	"reflect"
	"testing"
	"time"
)

const recordHead = "# T-0037 · ENH: Title\n\n- Status: open\n- Priority: high\n- Project: alpha\n\n"

const recordDumpRaw = recordHead +
	"## Summary (Кратко)\n\n" +
	"## Details (Подробности)\n\n\t \n  detail line  \nsecond\n\n" +
	"## User comments (Комментарии от пользователя)\n\n" +
	"## Comments (Комментарии)\n\n" +
	"## Journal\n\nentry\n" +
	"## Custom\n\nother body\n"

type recordCase struct {
	name, file, where, raw string
	wantErr                bool
	fields                 map[string]string
	wantIDs                []string
}

func TestBuildRecord(t *testing.T) {
	mod := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	for _, tt := range recordCases() {
		t.Run(tt.name, func(t *testing.T) {
			got, err := BuildRecord(tt.file, tt.where, []byte(tt.raw), 123, mod)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %#v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			checkRecord(t, tt, got, mod)
		})
	}
}

func recordCases() []recordCase {
	return []recordCase{
		{
			name: "acceptance 27 dump fixture", file: "T-0037-open.md", where: "main", raw: recordDumpRaw,
			fields: map[string]string{"number": "T-0037", "status": "open", "type": "ENH", "title": "Title",
				"priority": "high", "project": "alpha", "snippet": "  detail line  "},
			wantIDs: []string{"title", "summary", "details", "user-comments", "comments", "journal", "other"},
		},
		{
			name: "all bodies empty gives empty snippet", file: "T-0001-done.md", where: "archive",
			raw: "# T-0001 · BUG: Empty\n\n- Status: open\n\n## Summary\n\n   \n## Details\n\t\n## User comments\n## Comments\n## Journal\n",
			fields: map[string]string{"number": "T-0001", "status": "done", "type": "BUG", "title": "Empty",
				"priority": "", "project": "", "snippet": ""},
			wantIDs: []string{"title", "summary", "details", "user-comments", "comments", "journal"},
		},
		{
			name: "filename status and four-digit padding", file: "T-0007-wip.md", where: "deleted",
			raw:     "# T-0007 · TD: Pad\n\n- Status: closed\n- Priority: low\n- Project: beta\n\n## Details\n\nx\n",
			fields:  map[string]string{"number": "T-0007", "status": "wip", "type": "TD", "title": "Pad", "priority": "low", "project": "beta", "snippet": "x"},
			wantIDs: []string{"title", "details"},
		},
		{name: "bad file name", file: "T-37-open.md", where: "main", wantErr: true},
		{name: "bad where", file: "T-0037-open.md", where: "tmp", raw: recordHead, wantErr: true},
		{name: "h1 number mismatch", file: "T-0037-open.md", where: "main", raw: "# T-0038 · ENH: Other\n", wantErr: true},
		{name: "missing h1", file: "T-0037-open.md", where: "main", raw: "## Details\n\nx\n", wantErr: true},
	}
}

func checkRecord(t *testing.T, tt recordCase, got Record, mod time.Time) {
	t.Helper()
	if got.Name != tt.file || got.Size != 123 || !got.ModTime.Equal(mod) || got.Where != tt.where {
		t.Fatalf("metadata mismatch: %#v", got)
	}
	gotFields := map[string]string{"number": got.Number, "status": got.Status, "type": got.Type, "title": got.Title,
		"priority": got.Priority, "project": got.Project, "snippet": got.Snippet}
	if !reflect.DeepEqual(gotFields, tt.fields) {
		t.Fatalf("fields %v, want %v", gotFields, tt.fields)
	}
	ids := make([]string, len(got.Sections))
	for i, sec := range got.Sections {
		ids[i] = sec.ID
	}
	if !reflect.DeepEqual(ids, tt.wantIDs) {
		t.Fatalf("section IDs %v, want %v", ids, tt.wantIDs)
	}
}
