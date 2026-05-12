package repository_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"boundless-be/errs"
	"boundless-be/repository"
)

type fakeResult struct{ affected int64 }

func (r fakeResult) LastInsertId() (int64, error) { return 0, nil }
func (r fakeResult) RowsAffected() (int64, error) { return r.affected, nil }

type fakeRows struct {
	columns []string
	rows    [][]driver.Value
	idx     int
	iterErr error
}

func (r *fakeRows) Columns() []string { return r.columns }
func (r *fakeRows) Close() error      { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		if r.iterErr != nil {
			return r.iterErr
		}
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

type fakeBehavior struct {
	execFn  func(query string, args []driver.NamedValue) (driver.Result, error)
	queryFn func(query string, args []driver.NamedValue) (driver.Rows, error)
}

type fakeDriver struct{ behavior *fakeBehavior }

func (d *fakeDriver) Open(name string) (driver.Conn, error) {
	return &fakeConn{behavior: d.behavior}, nil
}

type fakeConn struct{ behavior *fakeBehavior }

func (c *fakeConn) Prepare(query string) (driver.Stmt, error) {
	return nil, errors.New("not implemented")
}
func (c *fakeConn) Close() error              { return nil }
func (c *fakeConn) Begin() (driver.Tx, error) { return &fakeTx{}, nil }
func (c *fakeConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if c.behavior.execFn == nil {
		return fakeResult{affected: 1}, nil
	}
	return c.behavior.execFn(query, args)
}
func (c *fakeConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if c.behavior.queryFn == nil {
		return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
	}
	return c.behavior.queryFn(query, args)
}

type fakeTx struct{}

func (t *fakeTx) Commit() error   { return nil }
func (t *fakeTx) Rollback() error { return nil }

var seq int

func newFakeDB(t *testing.T, behavior *fakeBehavior) *sql.DB {
	t.Helper()
	seq++
	driverName := fmt.Sprintf("program_repo_fakedb_%d", seq)
	sql.Register(driverName, &fakeDriver{behavior: behavior})
	db, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatalf("open fake db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// ── Column helpers ───────────────────────────────────────────────────────────

var listColumns = []string{
	"program_id", "nama", "jenjang", "bahasa", "program_url",
	"university_id", "university_nama", "kota", "negara_id", "negara_label",
	"ranking", "website", "earliest_deadline",
}

var apColumns = []string{
	"admission_id", "nama", "intake", "deadline",
	"requires_supervisor", "website_url",
}

var fundingColumns = []string{
	"funding_id", "nama_beasiswa", "provider", "tipe_pembiayaan", "deskripsi", "website",
}

// sampleProgram returns one valid list row.
func sampleProgram() []driver.Value {
	return []driver.Value{
		"prog-1", "MSc Computer Science", "S2", "English", "https://ed.ac.uk/msc-cs",
		"univ-1", "University of Edinburgh", "Edinburgh", "GB", "United Kingdom",
		nil, "https://ed.ac.uk", "2025-09-15",
	}
}

// sampleAdmissionPath returns one valid admission path row.
func sampleAdmissionPath() []driver.Value {
	return []driver.Value{"ap-1", "September 2025", "September", "2025-09-15", false, "https://apply.ed.ac.uk"}
}

// sampleFunding returns one valid funding row.
func sampleFunding() []driver.Value {
	return []driver.Value{"fund-1", "LPDP", "Kemenkeu RI", "SCHOLARSHIP", "Beasiswa penuh", "https://lpdp.go.id"}
}

// ── Interface contract ───────────────────────────────────────────────────────

func TestProgramRepositoryImplementsContract(t *testing.T) {
	var _ repository.ProgramRepository = (*repository.DBProgramRepository)(nil)
}

// ── List — success path ──────────────────────────────────────────────────────

func TestProgramListRepository_Success(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "COUNT") {
				return &fakeRows{columns: []string{"count"}, rows: [][]driver.Value{{int64(1)}}}, nil
			}
			return &fakeRows{columns: listColumns, rows: [][]driver.Value{sampleProgram()}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	result, err := repo.List(context.Background(), repository.ProgramListFilter{Page: 1, PageSize: 10, SortBy: "deadline", SortOrder: "asc"})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if result.Total != 1 {
		t.Fatalf("expected total 1, got %d", result.Total)
	}
	if len(result.Data) != 1 {
		t.Fatalf("expected 1 item, got %d", len(result.Data))
	}
	if result.Data[0].ProgramID != "prog-1" {
		t.Fatalf("expected program_id 'prog-1', got %q", result.Data[0].ProgramID)
	}
	if result.Data[0].NamaNegaraLabel != "United Kingdom" {
		t.Fatalf("expected negara label 'United Kingdom', got %q", result.Data[0].NamaNegaraLabel)
	}
}

func TestProgramListRepository_NullRanking(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "COUNT") {
				return &fakeRows{columns: []string{"count"}, rows: [][]driver.Value{{int64(1)}}}, nil
			}
			row := sampleProgram() // ranking is nil (index 10)
			return &fakeRows{columns: listColumns, rows: [][]driver.Value{row}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	result, err := repo.List(context.Background(), repository.ProgramListFilter{Page: 1, PageSize: 10, SortBy: "deadline", SortOrder: "asc"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Data[0].UniversityRanking != nil {
		t.Fatalf("expected nil ranking for NULL db value, got %v", result.Data[0].UniversityRanking)
	}
}

func TestProgramListRepository_WithRanking(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "COUNT") {
				return &fakeRows{columns: []string{"count"}, rows: [][]driver.Value{{int64(1)}}}, nil
			}
			row := sampleProgram()
			row[10] = int64(20) // ranking = 20
			return &fakeRows{columns: listColumns, rows: [][]driver.Value{row}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	result, err := repo.List(context.Background(), repository.ProgramListFilter{Page: 1, PageSize: 10, SortBy: "deadline", SortOrder: "asc"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Data[0].UniversityRanking == nil || *result.Data[0].UniversityRanking != 20 {
		t.Fatalf("expected ranking 20, got %v", result.Data[0].UniversityRanking)
	}
}

// ── List — empty result ──────────────────────────────────────────────────────

func TestProgramListRepository_EmptyResult(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "COUNT") {
				return &fakeRows{columns: []string{"count"}, rows: [][]driver.Value{{int64(0)}}}, nil
			}
			return &fakeRows{columns: listColumns, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	result, err := repo.List(context.Background(), repository.ProgramListFilter{Page: 1, PageSize: 10, SortBy: "deadline", SortOrder: "asc"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Total != 0 || len(result.Data) != 0 {
		t.Fatalf("expected empty result, got %+v", result)
	}
	if result.TotalPage != 0 {
		t.Fatalf("expected total_pages 0, got %d", result.TotalPage)
	}
}

// ── List — pagination metadata ───────────────────────────────────────────────

func TestProgramListRepository_PaginationMetadata(t *testing.T) {
	// 25 total items, page 2, page_size 10 -> total_pages 3
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "COUNT") {
				return &fakeRows{columns: []string{"count"}, rows: [][]driver.Value{{int64(25)}}}, nil
			}
			return &fakeRows{columns: listColumns, rows: [][]driver.Value{sampleProgram()}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	result, err := repo.List(context.Background(), repository.ProgramListFilter{Page: 2, PageSize: 10, SortBy: "deadline", SortOrder: "asc"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Total != 25 {
		t.Fatalf("expected total 25, got %d", result.Total)
	}
	if result.Page != 2 {
		t.Fatalf("expected page 2, got %d", result.Page)
	}
	if result.PageSize != 10 {
		t.Fatalf("expected page_size 10, got %d", result.PageSize)
	}
	if result.TotalPage != 3 {
		t.Fatalf("expected total_pages 3, got %d", result.TotalPage)
	}
}

// ── List — filter arg passing ────────────────────────────────────────────────

func TestProgramListRepository_SearchArgPassed(t *testing.T) {
	var capturedArgs []driver.NamedValue
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			capturedArgs = args
			if strings.Contains(query, "COUNT") {
				return &fakeRows{columns: []string{"count"}, rows: [][]driver.Value{{int64(0)}}}, nil
			}
			return &fakeRows{columns: listColumns, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	_, _ = repo.List(context.Background(), repository.ProgramListFilter{
		Page: 1, PageSize: 10, Search: "Edinburgh", SortBy: "deadline", SortOrder: "asc",
	})

	found := false
	for _, a := range capturedArgs {
		if s, ok := a.Value.(string); ok && strings.Contains(s, "Edinburgh") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected search arg containing 'Edinburgh' to be passed to query, got %v", capturedArgs)
	}
}

func TestProgramListRepository_DeadlineFromArgPassed(t *testing.T) {
	var capturedArgs []driver.NamedValue
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			capturedArgs = args
			if strings.Contains(query, "COUNT") {
				return &fakeRows{columns: []string{"count"}, rows: [][]driver.Value{{int64(0)}}}, nil
			}
			return &fakeRows{columns: listColumns, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	_, _ = repo.List(context.Background(), repository.ProgramListFilter{
		Page: 1, PageSize: 10, DeadlineFrom: "2025-09-01", SortBy: "deadline", SortOrder: "asc",
	})

	found := false
	for _, a := range capturedArgs {
		if s, ok := a.Value.(string); ok && s == "2025-09-01" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected deadline_from arg '2025-09-01' to be passed, got %v", capturedArgs)
	}
}

// ── List — sorting directions ────────────────────────────────────────────────

func TestProgramListRepository_SortByNamaDesc(t *testing.T) {
	var capturedQuery string
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			capturedQuery = query
			if strings.Contains(query, "COUNT") {
				return &fakeRows{columns: []string{"count"}, rows: [][]driver.Value{{int64(0)}}}, nil
			}
			return &fakeRows{columns: listColumns, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	_, _ = repo.List(context.Background(), repository.ProgramListFilter{
		Page: 1, PageSize: 10, SortBy: "nama", SortOrder: "desc",
	})

	if !strings.Contains(capturedQuery, "DESC") {
		t.Fatalf("expected DESC in ORDER BY for sort_order desc, query was: %s", capturedQuery)
	}
	if !strings.Contains(capturedQuery, "p.nama") {
		t.Fatalf("expected p.nama as primary sort for sort_by=nama, query was: %s", capturedQuery)
	}
}

func TestProgramListRepository_SortByDeadlineAsc_HasSecondarySort(t *testing.T) {
	var capturedQuery string
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			capturedQuery = query
			if strings.Contains(query, "COUNT") {
				return &fakeRows{columns: []string{"count"}, rows: [][]driver.Value{{int64(0)}}}, nil
			}
			return &fakeRows{columns: listColumns, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	_, _ = repo.List(context.Background(), repository.ProgramListFilter{
		Page: 1, PageSize: 10, SortBy: "deadline", SortOrder: "asc",
	})

	// Primary: MIN(ap.deadline), secondary: p.nama — ensures deterministic pagination
	if !strings.Contains(capturedQuery, "p.nama") {
		t.Fatalf("expected secondary sort by p.nama for determinism, query was: %s", capturedQuery)
	}
}

// ── List — error propagation ─────────────────────────────────────────────────

func TestProgramListRepository_CountQueryError(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "COUNT") {
				return nil, errors.New("count failed")
			}
			return &fakeRows{columns: listColumns, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	_, err := repo.List(context.Background(), repository.ProgramListFilter{Page: 1, PageSize: 10, SortBy: "deadline", SortOrder: "asc"})
	if err == nil {
		t.Fatal("expected error from count query, got nil")
	}
}

func TestProgramListRepository_ListQueryError(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "COUNT") {
				return &fakeRows{columns: []string{"count"}, rows: [][]driver.Value{{int64(1)}}}, nil
			}
			return nil, errors.New("list query failed")
		},
	})
	repo := repository.NewProgramRepository(db)

	_, err := repo.List(context.Background(), repository.ProgramListFilter{Page: 1, PageSize: 10, SortBy: "deadline", SortOrder: "asc"})
	if err == nil {
		t.Fatal("expected error from list query, got nil")
	}
}

func TestProgramListRepository_ScanError(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "COUNT") {
				return &fakeRows{columns: []string{"count"}, rows: [][]driver.Value{{int64(1)}}}, nil
			}
			// wrong column count causes scan error
			return &fakeRows{columns: []string{"only_one"}, rows: [][]driver.Value{{"bad"}}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	_, err := repo.List(context.Background(), repository.ProgramListFilter{Page: 1, PageSize: 10, SortBy: "deadline", SortOrder: "asc"})
	if err == nil {
		t.Fatal("expected scan error, got nil")
	}
}

// ── FindByID — success with full detail ─────────────────────────────────────

func TestProgramFindByIDRepository_FullDetail(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM programs p") && strings.Contains(query, "INNER JOIN universities"):
				// Query 1: program + university
				row := []driver.Value{
					"prog-1", "MSc CS", "S2", "English", "https://ed.ac.uk/msc-cs",
					"univ-1", "University of Edinburgh", "Edinburgh", "GB", "United Kingdom",
					nil, "https://ed.ac.uk",
				}
				return &fakeRows{
					columns: []string{"program_id", "nama", "jenjang", "bahasa", "program_url", "univ_id", "univ_nama", "kota", "negara_id", "negara_label", "ranking", "website"},
					rows:    [][]driver.Value{row},
				}, nil
			case strings.Contains(query, "FROM admission_paths ap"):
				// Query 2: active admission paths
				return &fakeRows{columns: apColumns, rows: [][]driver.Value{sampleAdmissionPath()}}, nil
			case strings.Contains(query, "FROM admission_funding af"):
				// Query 3: funding options
				return &fakeRows{columns: fundingColumns, rows: [][]driver.Value{sampleFunding()}}, nil
			case strings.Contains(query, "FROM funding_requirements fr"):
				// Query 4: requirements (batch)
				return &fakeRows{
					columns: []string{"funding_id", "label"},
					rows:    [][]driver.Value{{"fund-1", "IPK minimum 3.0"}},
				}, nil
			case strings.Contains(query, "FROM funding_benefits fb"):
				// Query 5: benefits (batch)
				return &fakeRows{
					columns: []string{"funding_id", "label"},
					rows:    [][]driver.Value{{"fund-1", "Full tuition: covered"}},
				}, nil
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	detail, err := repo.FindByID(context.Background(), "prog-1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if detail.ProgramID != "prog-1" {
		t.Fatalf("expected program_id 'prog-1', got %q", detail.ProgramID)
	}
	if detail.NamaNegaraLabel != "United Kingdom" {
		t.Fatalf("expected negara label 'United Kingdom', got %q", detail.NamaNegaraLabel)
	}
	if len(detail.AdmissionPaths) != 1 {
		t.Fatalf("expected 1 admission path, got %d", len(detail.AdmissionPaths))
	}
	if detail.AdmissionPaths[0].AdmissionID != "ap-1" {
		t.Fatalf("expected admission_id 'ap-1', got %q", detail.AdmissionPaths[0].AdmissionID)
	}
	if len(detail.Funding) != 1 {
		t.Fatalf("expected 1 funding, got %d", len(detail.Funding))
	}
	if detail.Funding[0].FundingID != "fund-1" {
		t.Fatalf("expected funding_id 'fund-1', got %q", detail.Funding[0].FundingID)
	}
	if len(detail.Funding[0].Persyaratan) != 1 || detail.Funding[0].Persyaratan[0] != "IPK minimum 3.0" {
		t.Fatalf("expected persyaratan ['IPK minimum 3.0'], got %v", detail.Funding[0].Persyaratan)
	}
	if len(detail.Funding[0].Benefit) != 1 || detail.Funding[0].Benefit[0] != "Full tuition: covered" {
		t.Fatalf("expected benefit ['Full tuition: covered'], got %v", detail.Funding[0].Benefit)
	}
}

// ── FindByID — not found ─────────────────────────────────────────────────────

func TestProgramFindByIDRepository_NotFound(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			// Return empty rows for the program query -> sql.ErrNoRows -> ErrProgramNotFound
			return &fakeRows{
				columns: []string{"program_id", "nama", "jenjang", "bahasa", "program_url", "univ_id", "univ_nama", "kota", "negara_id", "negara_label", "ranking", "website"},
				rows:    [][]driver.Value{},
			}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	_, err := repo.FindByID(context.Background(), "missing")
	if !errors.Is(err, errs.ErrProgramNotFound) {
		t.Fatalf("expected ErrProgramNotFound, got %v", err)
	}
}

// ── FindByID — DB error on main query ────────────────────────────────────────

func TestProgramFindByIDRepository_MainQueryError(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "FROM programs p") {
				return nil, errors.New("db connection lost")
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	_, err := repo.FindByID(context.Background(), "prog-1")
	if err == nil {
		t.Fatal("expected error from main query, got nil")
	}
}

// ── FindByID — empty admission paths ────────────────────────────────────────

func TestProgramFindByIDRepository_NoAdmissionPaths(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM programs p") && strings.Contains(query, "INNER JOIN universities"):
				row := []driver.Value{"prog-1", "MSc CS", "S2", "English", "", "univ-1", "University of Edinburgh", "Edinburgh", "GB", "United Kingdom", nil, ""}
				return &fakeRows{
					columns: []string{"program_id", "nama", "jenjang", "bahasa", "program_url", "univ_id", "univ_nama", "kota", "negara_id", "negara_label", "ranking", "website"},
					rows:    [][]driver.Value{row},
				}, nil
			case strings.Contains(query, "FROM admission_paths ap"):
				// no active paths
				return &fakeRows{columns: apColumns, rows: [][]driver.Value{}}, nil
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	detail, err := repo.FindByID(context.Background(), "prog-1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if len(detail.AdmissionPaths) != 0 {
		t.Fatalf("expected 0 admission paths, got %d", len(detail.AdmissionPaths))
	}
	// No admissions -> funding query is skipped entirely
	if len(detail.Funding) != 0 {
		t.Fatalf("expected 0 fundings when no admission paths, got %d", len(detail.Funding))
	}
}

// ── FindByID — admission paths but no funding ────────────────────────────────

func TestProgramFindByIDRepository_NoFunding(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM programs p") && strings.Contains(query, "INNER JOIN universities"):
				row := []driver.Value{"prog-1", "MSc CS", "S2", "English", "", "univ-1", "Edinburgh", "Edinburgh", "GB", "United Kingdom", nil, ""}
				return &fakeRows{
					columns: []string{"program_id", "nama", "jenjang", "bahasa", "program_url", "univ_id", "univ_nama", "kota", "negara_id", "negara_label", "ranking", "website"},
					rows:    [][]driver.Value{row},
				}, nil
			case strings.Contains(query, "FROM admission_paths ap"):
				return &fakeRows{columns: apColumns, rows: [][]driver.Value{sampleAdmissionPath()}}, nil
			case strings.Contains(query, "FROM admission_funding af"):
				// no funding linked
				return &fakeRows{columns: fundingColumns, rows: [][]driver.Value{}}, nil
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	detail, err := repo.FindByID(context.Background(), "prog-1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if len(detail.Funding) != 0 {
		t.Fatalf("expected 0 fundings, got %d", len(detail.Funding))
	}
}

// ── FindByID — funding deduplication ─────────────────────────────────────────

func TestProgramFindByIDRepository_FundingDeduplicatedByGroupBy(t *testing.T) {
	// When GROUP BY fo.funding_id is used in the SQL, the same funding_id
	// linked to multiple admissions appears only once in the result set.
	// We test that only unique funding_id rows returned by the driver are kept.
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM programs p") && strings.Contains(query, "INNER JOIN universities"):
				row := []driver.Value{"prog-1", "MSc CS", "S2", "English", "", "univ-1", "Edinburgh", "Edinburgh", "GB", "United Kingdom", nil, ""}
				return &fakeRows{
					columns: []string{"program_id", "nama", "jenjang", "bahasa", "program_url", "univ_id", "univ_nama", "kota", "negara_id", "negara_label", "ranking", "website"},
					rows:    [][]driver.Value{row},
				}, nil
			case strings.Contains(query, "FROM admission_paths ap"):
				// Two admission paths linked to the same program
				return &fakeRows{columns: apColumns, rows: [][]driver.Value{
					{"ap-1", "September", "September", "2025-09-15", false, ""},
					{"ap-2", "January", "January", "2026-01-15", false, ""},
				}}, nil
			case strings.Contains(query, "FROM admission_funding af"):
				// GROUP BY in real SQL would return only one row per funding_id.
				// Simulate what the DB returns after GROUP BY: one row for fund-1.
				return &fakeRows{columns: fundingColumns, rows: [][]driver.Value{
					{"fund-1", "LPDP", "Kemenkeu RI", "SCHOLARSHIP", "", ""},
				}}, nil
			case strings.Contains(query, "FROM funding_requirements fr"):
				return &fakeRows{columns: []string{"funding_id", "label"}, rows: [][]driver.Value{}}, nil
			case strings.Contains(query, "FROM funding_benefits fb"):
				return &fakeRows{columns: []string{"funding_id", "label"}, rows: [][]driver.Value{}}, nil
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	detail, err := repo.FindByID(context.Background(), "prog-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(detail.Funding) != 1 {
		t.Fatalf("expected 1 deduplicated funding, got %d", len(detail.Funding))
	}
}

// ── FindByID — requirements & benefits batch query ───────────────────────────

func TestProgramFindByIDRepository_RequirementsAndBenefitsBatchLoaded(t *testing.T) {
	reqQueryCount := 0
	benefitQueryCount := 0

	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM programs p") && strings.Contains(query, "INNER JOIN universities"):
				row := []driver.Value{"prog-1", "MSc CS", "S2", "English", "", "univ-1", "Edinburgh", "Edinburgh", "GB", "United Kingdom", nil, ""}
				return &fakeRows{
					columns: []string{"program_id", "nama", "jenjang", "bahasa", "program_url", "univ_id", "univ_nama", "kota", "negara_id", "negara_label", "ranking", "website"},
					rows:    [][]driver.Value{row},
				}, nil
			case strings.Contains(query, "FROM admission_paths ap"):
				return &fakeRows{columns: apColumns, rows: [][]driver.Value{sampleAdmissionPath()}}, nil
			case strings.Contains(query, "FROM admission_funding af"):
				return &fakeRows{columns: fundingColumns, rows: [][]driver.Value{
					{"fund-1", "LPDP", "Kemenkeu", "SCHOLARSHIP", "", ""},
					{"fund-2", "DIKTI", "Kemendikbud", "SCHOLARSHIP", "", ""},
				}}, nil
			case strings.Contains(query, "FROM funding_requirements fr"):
				reqQueryCount++ // must be exactly 1 batch call
				return &fakeRows{
					columns: []string{"funding_id", "label"},
					rows: [][]driver.Value{
						{"fund-1", "Req A"},
						{"fund-2", "Req B"},
					},
				}, nil
			case strings.Contains(query, "FROM funding_benefits fb"):
				benefitQueryCount++ // must be exactly 1 batch call
				return &fakeRows{
					columns: []string{"funding_id", "label"},
					rows: [][]driver.Value{
						{"fund-1", "Benefit A"},
						{"fund-2", "Benefit B"},
					},
				}, nil
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	detail, err := repo.FindByID(context.Background(), "prog-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify single batch query (no N+1)
	if reqQueryCount != 1 {
		t.Fatalf("expected exactly 1 requirements batch query, got %d", reqQueryCount)
	}
	if benefitQueryCount != 1 {
		t.Fatalf("expected exactly 1 benefits batch query, got %d", benefitQueryCount)
	}

	// Verify requirements routed to correct funding (order-independent lookup)
	if len(detail.Funding) != 2 {
		t.Fatalf("expected 2 fundings, got %d", len(detail.Funding))
	}
	fundingByID := make(map[string]repository.ProgramFunding)
	for _, f := range detail.Funding {
		fundingByID[f.FundingID] = f
	}
	f1, ok1 := fundingByID["fund-1"]
	f2, ok2 := fundingByID["fund-2"]
	if !ok1 || !ok2 {
		t.Fatalf("expected fund-1 and fund-2 in result, got keys from %v", detail.Funding)
	}
	if len(f1.Persyaratan) != 1 || f1.Persyaratan[0] != "Req A" {
		t.Fatalf("expected ['Req A'] for fund-1, got %v", f1.Persyaratan)
	}
	if len(f2.Persyaratan) != 1 || f2.Persyaratan[0] != "Req B" {
		t.Fatalf("expected ['Req B'] for fund-2, got %v", f2.Persyaratan)
	}
}

// ── FindByID — admission path scan error ────────────────────────────────────

func TestProgramFindByIDRepository_AdmissionPathScanError(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM programs p") && strings.Contains(query, "INNER JOIN universities"):
				row := []driver.Value{"prog-1", "MSc CS", "S2", "English", "", "univ-1", "Edinburgh", "Edinburgh", "GB", "United Kingdom", nil, ""}
				return &fakeRows{
					columns: []string{"program_id", "nama", "jenjang", "bahasa", "program_url", "univ_id", "univ_nama", "kota", "negara_id", "negara_label", "ranking", "website"},
					rows:    [][]driver.Value{row},
				}, nil
			case strings.Contains(query, "FROM admission_paths ap"):
				return nil, errors.New("admission paths query error")
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	// admission path error is swallowed (graceful degradation) — program detail still returned
	detail, err := repo.FindByID(context.Background(), "prog-1")
	if err != nil {
		t.Fatalf("expected nil error (graceful degradation), got %v", err)
	}
	if len(detail.AdmissionPaths) != 0 {
		t.Fatalf("expected empty admission paths on error, got %d", len(detail.AdmissionPaths))
	}
}

// ── FindByID — funding query error (graceful) ────────────────────────────────

func TestProgramFindByIDRepository_FundingQueryError_GracefulDegradation(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM programs p") && strings.Contains(query, "INNER JOIN universities"):
				row := []driver.Value{"prog-1", "MSc CS", "S2", "English", "", "univ-1", "Edinburgh", "Edinburgh", "GB", "United Kingdom", nil, ""}
				return &fakeRows{
					columns: []string{"program_id", "nama", "jenjang", "bahasa", "program_url", "univ_id", "univ_nama", "kota", "negara_id", "negara_label", "ranking", "website"},
					rows:    [][]driver.Value{row},
				}, nil
			case strings.Contains(query, "FROM admission_paths ap"):
				return &fakeRows{columns: apColumns, rows: [][]driver.Value{sampleAdmissionPath()}}, nil
			case strings.Contains(query, "FROM admission_funding af"):
				return nil, errors.New("funding query failed")
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	detail, err := repo.FindByID(context.Background(), "prog-1")
	if err != nil {
		t.Fatalf("expected nil error (graceful degradation), got %v", err)
	}
	if len(detail.Funding) != 0 {
		t.Fatalf("expected empty funding on error, got %d", len(detail.Funding))
	}
}

// ── FindByID — ranking present ───────────────────────────────────────────────

func TestProgramFindByIDRepository_WithRanking(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM programs p") && strings.Contains(query, "INNER JOIN universities"):
				row := []driver.Value{"prog-1", "MSc CS", "S2", "English", "", "univ-1", "Edinburgh", "Edinburgh", "GB", "United Kingdom", int64(20), "https://ed.ac.uk"}
				return &fakeRows{
					columns: []string{"program_id", "nama", "jenjang", "bahasa", "program_url", "univ_id", "univ_nama", "kota", "negara_id", "negara_label", "ranking", "website"},
					rows:    [][]driver.Value{row},
				}, nil
			case strings.Contains(query, "FROM admission_paths ap"):
				return &fakeRows{columns: apColumns, rows: [][]driver.Value{}}, nil
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	detail, err := repo.FindByID(context.Background(), "prog-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if detail.UniversityRanking == nil || *detail.UniversityRanking != 20 {
		t.Fatalf("expected ranking 20, got %v", detail.UniversityRanking)
	}
}

// ── List — negara filter arg passed ─────────────────────────────────────────

func TestProgramListRepository_NegaraArgPassed(t *testing.T) {
	var capturedArgs []driver.NamedValue
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			capturedArgs = args
			if strings.Contains(query, "COUNT") {
				return &fakeRows{columns: []string{"count"}, rows: [][]driver.Value{{int64(0)}}}, nil
			}
			return &fakeRows{columns: listColumns, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	_, _ = repo.List(context.Background(), repository.ProgramListFilter{
		Page: 1, PageSize: 10, Negara: "United Kingdom", SortBy: "deadline", SortOrder: "asc",
	})

	found := false
	for _, a := range capturedArgs {
		if s, ok := a.Value.(string); ok && strings.EqualFold(s, "United Kingdom") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected negara arg 'United Kingdom' to be passed, got %v", capturedArgs)
	}
}

// ── List — sort safety net: unknown SortBy defaults to deadline ───────────────

func TestProgramListRepository_UnknownSortByFallsBackToDeadline(t *testing.T) {
	var capturedQuery string
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			capturedQuery = query
			if strings.Contains(query, "COUNT") {
				return &fakeRows{columns: []string{"count"}, rows: [][]driver.Value{{int64(0)}}}, nil
			}
			return &fakeRows{columns: listColumns, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	// Bypass service by calling repo directly with an empty/unknown SortBy
	_, _ = repo.List(context.Background(), repository.ProgramListFilter{
		Page: 1, PageSize: 10, SortBy: "", SortOrder: "asc",
	})

	if !strings.Contains(capturedQuery, "MIN(ap.deadline)") {
		t.Fatalf("expected fallback to MIN(ap.deadline) for unknown sort_by, query was: %s", capturedQuery)
	}
}

// ── List — sort safety net: unknown SortOrder defaults to ASC ────────────────

func TestProgramListRepository_UnknownSortOrderFallsBackToASC(t *testing.T) {
	var capturedQuery string
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			capturedQuery = query
			if strings.Contains(query, "COUNT") {
				return &fakeRows{columns: []string{"count"}, rows: [][]driver.Value{{int64(0)}}}, nil
			}
			return &fakeRows{columns: listColumns, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	_, _ = repo.List(context.Background(), repository.ProgramListFilter{
		Page: 1, PageSize: 10, SortBy: "deadline", SortOrder: "",
	})

	if !strings.Contains(capturedQuery, "ASC") {
		t.Fatalf("expected ASC fallback for unknown sort_order, query was: %s", capturedQuery)
	}
}

// ── List — rows.Err() propagated ─────────────────────────────────────────────

func TestProgramListRepository_RowsIterateError(t *testing.T) {
	iterErr := errors.New("network error mid-iteration")
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "COUNT") {
				return &fakeRows{columns: []string{"count"}, rows: [][]driver.Value{{int64(1)}}}, nil
			}
			// Rows succeeds for first row, then returns iterErr instead of EOF
			return &fakeRows{columns: listColumns, rows: [][]driver.Value{sampleProgram()}, iterErr: iterErr}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	_, err := repo.List(context.Background(), repository.ProgramListFilter{Page: 1, PageSize: 10, SortBy: "deadline", SortOrder: "asc"})
	if err == nil {
		t.Fatal("expected error from rows.Err(), got nil")
	}
}

// ── findActiveAdmissionPaths — scan error ────────────────────────────────────

func TestProgramFindByIDRepository_AdmissionPathScanSideError(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM programs p") && strings.Contains(query, "INNER JOIN universities"):
				row := []driver.Value{"prog-1", "MSc CS", "S2", "English", "", "univ-1", "Edinburgh", "Edinburgh", "GB", "United Kingdom", nil, ""}
				return &fakeRows{
					columns: []string{"program_id", "nama", "jenjang", "bahasa", "program_url", "univ_id", "univ_nama", "kota", "negara_id", "negara_label", "ranking", "website"},
					rows:    [][]driver.Value{row},
				}, nil
			case strings.Contains(query, "FROM admission_paths ap"):
				// Wrong column count -> scan error -> graceful degradation
				return &fakeRows{columns: []string{"only_one"}, rows: [][]driver.Value{{"bad"}}}, nil
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	detail, err := repo.FindByID(context.Background(), "prog-1")
	if err != nil {
		t.Fatalf("expected graceful degradation, got %v", err)
	}
	if len(detail.AdmissionPaths) != 0 {
		t.Fatalf("expected 0 admission paths after scan error, got %d", len(detail.AdmissionPaths))
	}
}

// ── findActiveAdmissionPaths — rows.Err() ────────────────────────────────────

func TestProgramFindByIDRepository_AdmissionPathIterateError(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM programs p") && strings.Contains(query, "INNER JOIN universities"):
				row := []driver.Value{"prog-1", "MSc CS", "S2", "English", "", "univ-1", "Edinburgh", "Edinburgh", "GB", "United Kingdom", nil, ""}
				return &fakeRows{
					columns: []string{"program_id", "nama", "jenjang", "bahasa", "program_url", "univ_id", "univ_nama", "kota", "negara_id", "negara_label", "ranking", "website"},
					rows:    [][]driver.Value{row},
				}, nil
			case strings.Contains(query, "FROM admission_paths ap"):
				return &fakeRows{columns: apColumns, rows: [][]driver.Value{sampleAdmissionPath()}, iterErr: errors.New("iterate error")}, nil
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	detail, err := repo.FindByID(context.Background(), "prog-1")
	if err != nil {
		t.Fatalf("expected graceful degradation, got %v", err)
	}
	if len(detail.AdmissionPaths) != 0 {
		t.Fatalf("expected 0 paths after iterate error, got %d", len(detail.AdmissionPaths))
	}
}

// ── findFundingForAdmissions — scan error ────────────────────────────────────

func TestProgramFindByIDRepository_FundingScanError(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM programs p") && strings.Contains(query, "INNER JOIN universities"):
				row := []driver.Value{"prog-1", "MSc CS", "S2", "English", "", "univ-1", "Edinburgh", "Edinburgh", "GB", "United Kingdom", nil, ""}
				return &fakeRows{
					columns: []string{"program_id", "nama", "jenjang", "bahasa", "program_url", "univ_id", "univ_nama", "kota", "negara_id", "negara_label", "ranking", "website"},
					rows:    [][]driver.Value{row},
				}, nil
			case strings.Contains(query, "FROM admission_paths ap"):
				return &fakeRows{columns: apColumns, rows: [][]driver.Value{sampleAdmissionPath()}}, nil
			case strings.Contains(query, "FROM admission_funding af"):
				// Wrong column count -> scan error
				return &fakeRows{columns: []string{"only_one"}, rows: [][]driver.Value{{"bad"}}}, nil
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	detail, err := repo.FindByID(context.Background(), "prog-1")
	if err != nil {
		t.Fatalf("expected graceful degradation, got %v", err)
	}
	if len(detail.Funding) != 0 {
		t.Fatalf("expected 0 fundings after scan error, got %d", len(detail.Funding))
	}
}

// ── findFundingForAdmissions — rows.Err() ────────────────────────────────────

func TestProgramFindByIDRepository_FundingIterateError(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM programs p") && strings.Contains(query, "INNER JOIN universities"):
				row := []driver.Value{"prog-1", "MSc CS", "S2", "English", "", "univ-1", "Edinburgh", "Edinburgh", "GB", "United Kingdom", nil, ""}
				return &fakeRows{
					columns: []string{"program_id", "nama", "jenjang", "bahasa", "program_url", "univ_id", "univ_nama", "kota", "negara_id", "negara_label", "ranking", "website"},
					rows:    [][]driver.Value{row},
				}, nil
			case strings.Contains(query, "FROM admission_paths ap"):
				return &fakeRows{columns: apColumns, rows: [][]driver.Value{sampleAdmissionPath()}}, nil
			case strings.Contains(query, "FROM admission_funding af"):
				return &fakeRows{columns: fundingColumns, rows: [][]driver.Value{sampleFunding()}, iterErr: errors.New("iterate error")}, nil
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	detail, err := repo.FindByID(context.Background(), "prog-1")
	if err != nil {
		t.Fatalf("expected graceful degradation, got %v", err)
	}
	if len(detail.Funding) != 0 {
		t.Fatalf("expected 0 fundings after iterate error, got %d", len(detail.Funding))
	}
}

// ── findRequirementsByFundingIDs — scan and iterate errors ───────────────────

func TestProgramFindByIDRepository_RequirementsScanError(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM programs p") && strings.Contains(query, "INNER JOIN universities"):
				row := []driver.Value{"prog-1", "MSc CS", "S2", "English", "", "univ-1", "Edinburgh", "Edinburgh", "GB", "United Kingdom", nil, ""}
				return &fakeRows{
					columns: []string{"program_id", "nama", "jenjang", "bahasa", "program_url", "univ_id", "univ_nama", "kota", "negara_id", "negara_label", "ranking", "website"},
					rows:    [][]driver.Value{row},
				}, nil
			case strings.Contains(query, "FROM admission_paths ap"):
				return &fakeRows{columns: apColumns, rows: [][]driver.Value{sampleAdmissionPath()}}, nil
			case strings.Contains(query, "FROM admission_funding af"):
				return &fakeRows{columns: fundingColumns, rows: [][]driver.Value{sampleFunding()}}, nil
			case strings.Contains(query, "FROM funding_requirements fr"):
				// Wrong columns -> scan error -> graceful: empty map used
				return &fakeRows{columns: []string{"only_one"}, rows: [][]driver.Value{{"bad"}}}, nil
			case strings.Contains(query, "FROM funding_benefits fb"):
				return &fakeRows{columns: []string{"funding_id", "label"}, rows: [][]driver.Value{{"fund-1", "Benefit A"}}}, nil
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	// Req scan error -> graceful: empty Persyaratan, Benefit still populated
	detail, err := repo.FindByID(context.Background(), "prog-1")
	if err != nil {
		t.Fatalf("expected graceful degradation, got %v", err)
	}
	if len(detail.Funding) != 1 {
		t.Fatalf("expected 1 funding, got %d", len(detail.Funding))
	}
	if len(detail.Funding[0].Persyaratan) != 0 {
		t.Fatalf("expected empty persyaratan after scan error, got %v", detail.Funding[0].Persyaratan)
	}
}

func TestProgramFindByIDRepository_RequirementsIterateError(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM programs p") && strings.Contains(query, "INNER JOIN universities"):
				row := []driver.Value{"prog-1", "MSc CS", "S2", "English", "", "univ-1", "Edinburgh", "Edinburgh", "GB", "United Kingdom", nil, ""}
				return &fakeRows{
					columns: []string{"program_id", "nama", "jenjang", "bahasa", "program_url", "univ_id", "univ_nama", "kota", "negara_id", "negara_label", "ranking", "website"},
					rows:    [][]driver.Value{row},
				}, nil
			case strings.Contains(query, "FROM admission_paths ap"):
				return &fakeRows{columns: apColumns, rows: [][]driver.Value{sampleAdmissionPath()}}, nil
			case strings.Contains(query, "FROM admission_funding af"):
				return &fakeRows{columns: fundingColumns, rows: [][]driver.Value{sampleFunding()}}, nil
			case strings.Contains(query, "FROM funding_requirements fr"):
				return &fakeRows{
					columns: []string{"funding_id", "label"},
					rows:    [][]driver.Value{{"fund-1", "Req A"}},
					iterErr: errors.New("iterate error"),
				}, nil
			case strings.Contains(query, "FROM funding_benefits fb"):
				return &fakeRows{columns: []string{"funding_id", "label"}, rows: [][]driver.Value{}}, nil
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	detail, err := repo.FindByID(context.Background(), "prog-1")
	if err != nil {
		t.Fatalf("expected graceful degradation, got %v", err)
	}
	if len(detail.Funding[0].Persyaratan) != 0 {
		t.Fatalf("expected empty persyaratan after iterate error, got %v", detail.Funding[0].Persyaratan)
	}
}

func TestProgramFindByIDRepository_RequirementsQueryError(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM programs p") && strings.Contains(query, "INNER JOIN universities"):
				row := []driver.Value{"prog-1", "MSc CS", "S2", "English", "", "univ-1", "Edinburgh", "Edinburgh", "GB", "United Kingdom", nil, ""}
				return &fakeRows{
					columns: []string{"program_id", "nama", "jenjang", "bahasa", "program_url", "univ_id", "univ_nama", "kota", "negara_id", "negara_label", "ranking", "website"},
					rows:    [][]driver.Value{row},
				}, nil
			case strings.Contains(query, "FROM admission_paths ap"):
				return &fakeRows{columns: apColumns, rows: [][]driver.Value{sampleAdmissionPath()}}, nil
			case strings.Contains(query, "FROM admission_funding af"):
				return &fakeRows{columns: fundingColumns, rows: [][]driver.Value{sampleFunding()}}, nil
			case strings.Contains(query, "FROM funding_requirements fr"):
				return nil, errors.New("requirements query failed")
			case strings.Contains(query, "FROM funding_benefits fb"):
				return &fakeRows{columns: []string{"funding_id", "label"}, rows: [][]driver.Value{}}, nil
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	detail, err := repo.FindByID(context.Background(), "prog-1")
	if err != nil {
		t.Fatalf("expected graceful degradation, got %v", err)
	}
	if len(detail.Funding[0].Persyaratan) != 0 {
		t.Fatalf("expected empty persyaratan after query error, got %v", detail.Funding[0].Persyaratan)
	}
}

// ── findBenefitsByFundingIDs — scan, iterate, and query errors ───────────────

func TestProgramFindByIDRepository_BenefitsScanError(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM programs p") && strings.Contains(query, "INNER JOIN universities"):
				row := []driver.Value{"prog-1", "MSc CS", "S2", "English", "", "univ-1", "Edinburgh", "Edinburgh", "GB", "United Kingdom", nil, ""}
				return &fakeRows{
					columns: []string{"program_id", "nama", "jenjang", "bahasa", "program_url", "univ_id", "univ_nama", "kota", "negara_id", "negara_label", "ranking", "website"},
					rows:    [][]driver.Value{row},
				}, nil
			case strings.Contains(query, "FROM admission_paths ap"):
				return &fakeRows{columns: apColumns, rows: [][]driver.Value{sampleAdmissionPath()}}, nil
			case strings.Contains(query, "FROM admission_funding af"):
				return &fakeRows{columns: fundingColumns, rows: [][]driver.Value{sampleFunding()}}, nil
			case strings.Contains(query, "FROM funding_requirements fr"):
				return &fakeRows{columns: []string{"funding_id", "label"}, rows: [][]driver.Value{}}, nil
			case strings.Contains(query, "FROM funding_benefits fb"):
				return &fakeRows{columns: []string{"only_one"}, rows: [][]driver.Value{{"bad"}}}, nil
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	detail, err := repo.FindByID(context.Background(), "prog-1")
	if err != nil {
		t.Fatalf("expected graceful degradation, got %v", err)
	}
	if len(detail.Funding[0].Benefit) != 0 {
		t.Fatalf("expected empty benefit after scan error, got %v", detail.Funding[0].Benefit)
	}
}

func TestProgramFindByIDRepository_BenefitsIterateError(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM programs p") && strings.Contains(query, "INNER JOIN universities"):
				row := []driver.Value{"prog-1", "MSc CS", "S2", "English", "", "univ-1", "Edinburgh", "Edinburgh", "GB", "United Kingdom", nil, ""}
				return &fakeRows{
					columns: []string{"program_id", "nama", "jenjang", "bahasa", "program_url", "univ_id", "univ_nama", "kota", "negara_id", "negara_label", "ranking", "website"},
					rows:    [][]driver.Value{row},
				}, nil
			case strings.Contains(query, "FROM admission_paths ap"):
				return &fakeRows{columns: apColumns, rows: [][]driver.Value{sampleAdmissionPath()}}, nil
			case strings.Contains(query, "FROM admission_funding af"):
				return &fakeRows{columns: fundingColumns, rows: [][]driver.Value{sampleFunding()}}, nil
			case strings.Contains(query, "FROM funding_requirements fr"):
				return &fakeRows{columns: []string{"funding_id", "label"}, rows: [][]driver.Value{}}, nil
			case strings.Contains(query, "FROM funding_benefits fb"):
				return &fakeRows{
					columns: []string{"funding_id", "label"},
					rows:    [][]driver.Value{{"fund-1", "Benefit A"}},
					iterErr: errors.New("iterate error"),
				}, nil
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	detail, err := repo.FindByID(context.Background(), "prog-1")
	if err != nil {
		t.Fatalf("expected graceful degradation, got %v", err)
	}
	if len(detail.Funding[0].Benefit) != 0 {
		t.Fatalf("expected empty benefit after iterate error, got %v", detail.Funding[0].Benefit)
	}
}

func TestProgramFindByIDRepository_BenefitsQueryError(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM programs p") && strings.Contains(query, "INNER JOIN universities"):
				row := []driver.Value{"prog-1", "MSc CS", "S2", "English", "", "univ-1", "Edinburgh", "Edinburgh", "GB", "United Kingdom", nil, ""}
				return &fakeRows{
					columns: []string{"program_id", "nama", "jenjang", "bahasa", "program_url", "univ_id", "univ_nama", "kota", "negara_id", "negara_label", "ranking", "website"},
					rows:    [][]driver.Value{row},
				}, nil
			case strings.Contains(query, "FROM admission_paths ap"):
				return &fakeRows{columns: apColumns, rows: [][]driver.Value{sampleAdmissionPath()}}, nil
			case strings.Contains(query, "FROM admission_funding af"):
				return &fakeRows{columns: fundingColumns, rows: [][]driver.Value{sampleFunding()}}, nil
			case strings.Contains(query, "FROM funding_requirements fr"):
				return &fakeRows{columns: []string{"funding_id", "label"}, rows: [][]driver.Value{}}, nil
			case strings.Contains(query, "FROM funding_benefits fb"):
				return nil, errors.New("benefits query failed")
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewProgramRepository(db)

	detail, err := repo.FindByID(context.Background(), "prog-1")
	if err != nil {
		t.Fatalf("expected graceful degradation, got %v", err)
	}
	if len(detail.Funding[0].Benefit) != 0 {
		t.Fatalf("expected empty benefit after query error, got %v", detail.Funding[0].Benefit)
	}
}
