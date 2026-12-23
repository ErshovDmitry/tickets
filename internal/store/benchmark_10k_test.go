package store

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"ticket/internal/domain"
)

const (
	bench10kCount     = 10000
	bench10kTarget    = 5000
	benchNumberMarker = "# T-0000"
)

type benchLocationSpec struct {
	subdir string
	status domain.Status
	first  int
	count  int
}

type benchFileJob struct {
	path string
	num  int
	base []byte
}

func benchMain10kSpec() []benchLocationSpec {
	return []benchLocationSpec{{subdir: "", status: domain.StatusOpen, first: 0, count: bench10kCount}}
}

func benchAllLocations10kSpec() []benchLocationSpec {
	return []benchLocationSpec{
		{subdir: "", status: domain.StatusOpen, first: 0, count: 7000},
		{subdir: LocationArchive, status: domain.StatusDone, first: 7000, count: 2500},
		{subdir: LocationDeleted, status: domain.StatusDeleted, first: 9500, count: 500},
	}
}

// WHY: rendering once per status avoids template.ParseFS per file (~1.38 s -> ~0.45 s setup).
func renderBenchBase10k(b *testing.B, status domain.Status) []byte {
	b.Helper()
	t := &domain.Ticket{
		Number: 0, Status: status, Type: domain.TypeBUG, Priority: domain.PriorityNormal,
		Title: "benchmark ticket", Who: "bench", Project: "tickets",
		Lang: domain.LangRU, Created: benchCreated,
	}
	rendered, err := domain.RenderNewTicket(t)
	if err != nil {
		b.Fatalf("RenderNewTicket(%s): %v", status, err)
	}
	return append(rendered, []byte("\n## Details\n"+strings.Repeat("body line\n", 100))...)
}

func buildBenchJobs10k(b *testing.B, s *Store, specs []benchLocationSpec, bases map[domain.Status][]byte) []benchFileJob {
	b.Helper()
	var jobs []benchFileJob
	for _, spec := range specs {
		targetDir := filepath.Join(s.Dir, spec.subdir)
		if spec.subdir != "" {
			if err := os.MkdirAll(targetDir, 0o755); err != nil {
				b.Fatalf("MkdirAll(%s): %v", targetDir, err)
			}
		}
		for num := spec.first; num < spec.first+spec.count; num++ {
			jobs = append(jobs, benchFileJob{
				path: filepath.Join(targetDir, domain.Filename(num, spec.status)),
				num:  num,
				base: bases[spec.status],
			})
		}
	}
	return jobs
}

func writeBenchJobs10k(b *testing.B, jobs []benchFileJob) {
	b.Helper()
	jobCh := make(chan benchFileJob, len(jobs))
	errCh := make(chan error, len(jobs))
	for _, j := range jobs {
		jobCh <- j
	}
	close(jobCh)

	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), 8) {
		wg.Go(func() {
			for j := range jobCh {
				numBytes := []byte(fmt.Sprintf("# T-%04d", j.num))
				data := bytes.Replace(j.base, []byte(benchNumberMarker), numBytes, 1)
				if err := os.WriteFile(j.path, data, 0o644); err != nil {
					errCh <- err
				}
			}
		})
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		b.Fatalf("write fixture: %v", err)
	}
}

func checkBenchCount10k(b *testing.B, label string, got, warns, want int) {
	b.Helper()
	if got != want || warns != 0 {
		b.Fatalf("%s returned %d tickets, %d warnings; want %d, 0", label, got, warns, want)
	}
}

func verifyBenchStore10k(b *testing.B, s *Store, specs []benchLocationSpec) {
	b.Helper()
	for _, spec := range specs {
		switch spec.subdir {
		case "":
			tickets, warns := s.List()
			checkBenchCount10k(b, "List", len(tickets), len(warns), spec.count)
		case LocationArchive:
			tickets, warns := s.ListArchive()
			checkBenchCount10k(b, "ListArchive", len(tickets), len(warns), spec.count)
		case LocationDeleted:
			tickets, warns := s.ListDeleted()
			checkBenchCount10k(b, "ListDeleted", len(tickets), len(warns), spec.count)
		}
	}
	entries, warns, err := s.scan()
	if err != nil {
		b.Fatalf("scan: %v", err)
	}
	checkBenchCount10k(b, "scan(main)", len(entries), len(warns), specs[0].count)
}

// WHY: numbers 0..9999 give exactly 10,000 main files because maxTicketNumber is 9999 and T-10000 fails the 4-digit regex; setup asserts counts and 0 warnings.
func setupBenchStore10k(b *testing.B, specs []benchLocationSpec) *Store {
	b.Helper()
	s, err := New(b.TempDir())
	if err != nil {
		b.Fatalf("New: %v", err)
	}
	bases := make(map[domain.Status][]byte, len(specs))
	for _, spec := range specs {
		if _, ok := bases[spec.status]; !ok {
			bases[spec.status] = renderBenchBase10k(b, spec.status)
		}
	}
	writeBenchJobs10k(b, buildBenchJobs10k(b, s, specs, bases))
	verifyBenchStore10k(b, s, specs)
	return s
}

// WHY: BenchmarkList10k measures s.List() on 10k main tickets (0..9999; maxTicketNumber is 9999).
func BenchmarkList10k(b *testing.B) {
	s := setupBenchStore10k(b, benchMain10kSpec())
	b.ReportAllocs()
	for b.Loop() {
		s.List()
	}
}

// WHY: BenchmarkScan10k measures s.scan() on 10k main tickets (0..9999; maxTicketNumber is 9999) without reading bodies.
func BenchmarkScan10k(b *testing.B) {
	s := setupBenchStore10k(b, benchMain10kSpec())
	b.ReportAllocs()
	for b.Loop() {
		s.scan()
	}
}

// WHY: BenchmarkFind10k measures lookup paths on one shared 10k-main store (0..9999; maxTicketNumber is 9999): FindShowAcross and FindExactShowAcross are the ticket show calls, Find is reference.
func BenchmarkFind10k(b *testing.B) {
	s := setupBenchStore10k(b, benchMain10kSpec())
	if _, _, _, _, _, err := s.FindShowAcross(bench10kTarget); err != nil {
		b.Fatalf("FindShowAcross(%d): %v", bench10kTarget, err)
	}
	exactName := domain.Filename(bench10kTarget, domain.StatusOpen)
	if _, _, _, _, _, err := s.FindExactShowAcross(exactName); err != nil {
		b.Fatalf("FindExactShowAcross(%s): %v", exactName, err)
	}
	if _, err := s.Find(bench10kTarget); err != nil {
		b.Fatalf("Find(%d): %v", bench10kTarget, err)
	}

	b.Run("ShowNumber", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			s.FindShowAcross(bench10kTarget)
		}
	})
	b.Run("ExactName", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			s.FindExactShowAcross(exactName)
		}
	})
	b.Run("Find", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			s.Find(bench10kTarget)
		}
	})
}

// WHY: BenchmarkSearch10k measures Search on 10k main (0..9999; maxTicketNumber is 9999) for MainMatch (10k hits) and MainMiss (0 hits), plus AllLocations on 7k main / 2.5k archive / 0.5k deleted (10k hits).
func BenchmarkSearch10k(b *testing.B) {
	mainStore := setupBenchStore10k(b, benchMain10kSpec())
	mainQuery := SearchQuery{Terms: []string{"benchmark"}, Where: []string{LocationMain}}
	missQuery := SearchQuery{Terms: []string{"quasarabsent"}, Where: []string{LocationMain}}
	allQuery := SearchQuery{Terms: []string{"benchmark"}}

	if hits, warns := mainStore.Search(mainQuery); len(hits) != bench10kCount || len(warns) != 0 {
		b.Fatalf("MainMatch precheck: got %d hits, %d warnings", len(hits), len(warns))
	}
	if hits, warns := mainStore.Search(missQuery); len(hits) != 0 || len(warns) != 0 {
		b.Fatalf("MainMiss precheck: got %d hits, %d warnings", len(hits), len(warns))
	}

	b.Run("MainMatch", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			mainStore.Search(mainQuery)
		}
	})
	b.Run("AllLocations", func(b *testing.B) {
		s := setupBenchStore10k(b, benchAllLocations10kSpec())
		hits, warns := s.Search(allQuery)
		if len(hits) != bench10kCount || len(warns) != 0 {
			b.Fatalf("AllLocations precheck: got %d hits, %d warnings", len(hits), len(warns))
		}
		b.ReportAllocs()
		for b.Loop() {
			s.Search(allQuery)
		}
	})
	b.Run("MainMiss", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			mainStore.Search(missQuery)
		}
	})
}

// WHY: BenchmarkDuplicates10k measures Duplicates (extra call in full CLI list/search) on 10k main (0..9999; maxTicketNumber is 9999).
func BenchmarkDuplicates10k(b *testing.B) {
	s := setupBenchStore10k(b, benchMain10kSpec())
	conflicts, err := s.Duplicates()
	if err != nil || len(conflicts) != 0 {
		b.Fatalf("Duplicates precheck: conflicts=%d err=%v", len(conflicts), err)
	}
	b.ReportAllocs()
	for b.Loop() {
		s.Duplicates()
	}
}

// WHY: BenchmarkParallel10k shares one 10k-main store (0..9999; maxTicketNumber is 9999) so setup runs once outside b.RunParallel calibration; ResetTimer before RunParallel excludes setup from timing.
func BenchmarkParallel10k(b *testing.B) {
	s := setupBenchStore10k(b, benchMain10kSpec())

	b.Run("List", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				s.List()
			}
		})
	})
	b.Run("FindShowAcross", func(b *testing.B) {
		if _, _, _, _, _, err := s.FindShowAcross(bench10kTarget); err != nil {
			b.Fatalf("FindShowAcross(%d): %v", bench10kTarget, err)
		}
		b.ReportAllocs()
		b.ResetTimer()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				s.FindShowAcross(bench10kTarget)
			}
		})
	})
	b.Run("Scan", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				s.scan()
			}
		})
	})
}
