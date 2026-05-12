package service_test

import (
	"context"
	"errors"
	"testing"

	"boundless-be/dto"
	"boundless-be/errs"
	"boundless-be/repository"
	"boundless-be/service"
)

type fakeProgramRepo struct {
	lastFilter repository.ProgramListFilter
	listOut    repository.ProgramListResult
	listErr    error

	findID  string
	findOut repository.ProgramDetail
	findErr error
}

func (f *fakeProgramRepo) List(ctx context.Context, filter repository.ProgramListFilter) (repository.ProgramListResult, error) {
	f.lastFilter = filter
	return f.listOut, f.listErr
}

func (f *fakeProgramRepo) FindByID(ctx context.Context, id string) (repository.ProgramDetail, error) {
	f.findID = id
	return f.findOut, f.findErr
}

// ── Pagination normalization ─────────────────────────────────────────────────

func TestProgramServiceList_DefaultPage(t *testing.T) {
	repo := &fakeProgramRepo{}
	svc := service.NewProgramService(repo)

	_, _ = svc.ListPrograms(context.Background(), dto.ProgramListQuery{})

	if repo.lastFilter.Page != 1 {
		t.Fatalf("expected default page 1, got %d", repo.lastFilter.Page)
	}
}

func TestProgramServiceList_DefaultPageSize(t *testing.T) {
	repo := &fakeProgramRepo{}
	svc := service.NewProgramService(repo)

	_, _ = svc.ListPrograms(context.Background(), dto.ProgramListQuery{})

	if repo.lastFilter.PageSize != 10 {
		t.Fatalf("expected default page_size 10, got %d", repo.lastFilter.PageSize)
	}
}

func TestProgramServiceList_NegativePage_DefaultsToOne(t *testing.T) {
	repo := &fakeProgramRepo{}
	svc := service.NewProgramService(repo)

	_, _ = svc.ListPrograms(context.Background(), dto.ProgramListQuery{Page: -5})

	if repo.lastFilter.Page != 1 {
		t.Fatalf("expected page 1 for negative input, got %d", repo.lastFilter.Page)
	}
}

func TestProgramServiceList_ZeroPageSize_DefaultsTen(t *testing.T) {
	repo := &fakeProgramRepo{}
	svc := service.NewProgramService(repo)

	_, _ = svc.ListPrograms(context.Background(), dto.ProgramListQuery{PageSize: 0})

	if repo.lastFilter.PageSize != 10 {
		t.Fatalf("expected clamped page_size 10, got %d", repo.lastFilter.PageSize)
	}
}

func TestProgramServiceList_ClampPageSizeTo100(t *testing.T) {
	repo := &fakeProgramRepo{}
	svc := service.NewProgramService(repo)

	_, _ = svc.ListPrograms(context.Background(), dto.ProgramListQuery{PageSize: 9999})

	if repo.lastFilter.PageSize != 100 {
		t.Fatalf("expected clamped page_size 100, got %d", repo.lastFilter.PageSize)
	}
}

func TestProgramServiceList_Exactly100_NotClamped(t *testing.T) {
	repo := &fakeProgramRepo{}
	svc := service.NewProgramService(repo)

	_, _ = svc.ListPrograms(context.Background(), dto.ProgramListQuery{PageSize: 100})

	if repo.lastFilter.PageSize != 100 {
		t.Fatalf("expected page_size 100, got %d", repo.lastFilter.PageSize)
	}
}

// ── Sort validation ──────────────────────────────────────────────────────────

func TestProgramServiceList_DefaultSort(t *testing.T) {
	repo := &fakeProgramRepo{}
	svc := service.NewProgramService(repo)

	_, _ = svc.ListPrograms(context.Background(), dto.ProgramListQuery{})

	if repo.lastFilter.SortBy != "deadline" {
		t.Fatalf("expected default sort_by 'deadline', got %q", repo.lastFilter.SortBy)
	}
	if repo.lastFilter.SortOrder != "asc" {
		t.Fatalf("expected default sort_order 'asc', got %q", repo.lastFilter.SortOrder)
	}
}

func TestProgramServiceList_SortByNama(t *testing.T) {
	repo := &fakeProgramRepo{}
	svc := service.NewProgramService(repo)

	_, _ = svc.ListPrograms(context.Background(), dto.ProgramListQuery{SortBy: "nama", SortOrder: "desc"})

	if repo.lastFilter.SortBy != "nama" {
		t.Fatalf("expected sort_by 'nama', got %q", repo.lastFilter.SortBy)
	}
	if repo.lastFilter.SortOrder != "desc" {
		t.Fatalf("expected sort_order 'desc', got %q", repo.lastFilter.SortOrder)
	}
}

func TestProgramServiceList_SortByCaseInsensitive(t *testing.T) {
	repo := &fakeProgramRepo{}
	svc := service.NewProgramService(repo)

	_, _ = svc.ListPrograms(context.Background(), dto.ProgramListQuery{SortBy: "DEADLINE", SortOrder: "ASC"})

	if repo.lastFilter.SortBy != "deadline" {
		t.Fatalf("expected normalized sort_by 'deadline', got %q", repo.lastFilter.SortBy)
	}
	if repo.lastFilter.SortOrder != "asc" {
		t.Fatalf("expected normalized sort_order 'asc', got %q", repo.lastFilter.SortOrder)
	}
}

func TestProgramServiceList_InvalidSortBy_ReturnsErrInvalidInput(t *testing.T) {
	repo := &fakeProgramRepo{}
	svc := service.NewProgramService(repo)

	_, err := svc.ListPrograms(context.Background(), dto.ProgramListQuery{SortBy: "unknown_column"})

	if !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for bad sort_by, got %v", err)
	}
}

func TestProgramServiceList_InvalidSortOrder_ReturnsErrInvalidInput(t *testing.T) {
	repo := &fakeProgramRepo{}
	svc := service.NewProgramService(repo)

	_, err := svc.ListPrograms(context.Background(), dto.ProgramListQuery{SortOrder: "random"})

	if !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for bad sort_order, got %v", err)
	}
}

// ── deadline_from validation ─────────────────────────────────────────────────

func TestProgramServiceList_InvalidDeadlineFrom_ReturnsErrInvalidInput(t *testing.T) {
	cases := []string{"not-a-date", "12/31/2025", "2025-1-1", "20251231", "01-01-2025"}
	for _, v := range cases {
		repo := &fakeProgramRepo{}
		svc := service.NewProgramService(repo)

		_, err := svc.ListPrograms(context.Background(), dto.ProgramListQuery{DeadlineFrom: v})
		if !errors.Is(err, errs.ErrInvalidInput) {
			t.Fatalf("deadline_from=%q: expected ErrInvalidInput, got %v", v, err)
		}
	}
}

func TestProgramServiceList_ValidDeadlineFrom_PassedThrough(t *testing.T) {
	repo := &fakeProgramRepo{}
	svc := service.NewProgramService(repo)

	_, _ = svc.ListPrograms(context.Background(), dto.ProgramListQuery{DeadlineFrom: "2025-09-01"})

	if repo.lastFilter.DeadlineFrom != "2025-09-01" {
		t.Fatalf("expected deadline_from '2025-09-01', got %q", repo.lastFilter.DeadlineFrom)
	}
}

func TestProgramServiceList_EmptyDeadlineFrom_PassedThrough(t *testing.T) {
	repo := &fakeProgramRepo{}
	svc := service.NewProgramService(repo)

	_, _ = svc.ListPrograms(context.Background(), dto.ProgramListQuery{})

	if repo.lastFilter.DeadlineFrom != "" {
		t.Fatalf("expected empty deadline_from, got %q", repo.lastFilter.DeadlineFrom)
	}
}

// ── Filter forwarding ────────────────────────────────────────────────────────

func TestProgramServiceList_ForwardsAllFilters(t *testing.T) {
	repo := &fakeProgramRepo{}
	svc := service.NewProgramService(repo)

	q := dto.ProgramListQuery{
		Page:         3,
		PageSize:     25,
		Search:       "computer",
		Negara:       "United Kingdom",
		DeadlineFrom: "2025-08-01",
		SortBy:       "nama",
		SortOrder:    "desc",
	}
	_, _ = svc.ListPrograms(context.Background(), q)

	f := repo.lastFilter
	if f.Page != 3 {
		t.Fatalf("expected page 3, got %d", f.Page)
	}
	if f.PageSize != 25 {
		t.Fatalf("expected page_size 25, got %d", f.PageSize)
	}
	if f.Search != "computer" {
		t.Fatalf("expected search 'computer', got %q", f.Search)
	}
	if f.Negara != "United Kingdom" {
		t.Fatalf("expected negara 'United Kingdom', got %q", f.Negara)
	}
	if f.DeadlineFrom != "2025-08-01" {
		t.Fatalf("expected deadline_from '2025-08-01', got %q", f.DeadlineFrom)
	}
	if f.SortBy != "nama" {
		t.Fatalf("expected sort_by 'nama', got %q", f.SortBy)
	}
	if f.SortOrder != "desc" {
		t.Fatalf("expected sort_order 'desc', got %q", f.SortOrder)
	}
}

// ── Result propagation ───────────────────────────────────────────────────────

func TestProgramServiceList_ReturnsRepoResult(t *testing.T) {
	expected := repository.ProgramListResult{Total: 42, Page: 2, PageSize: 10, TotalPage: 5}
	repo := &fakeProgramRepo{listOut: expected}
	svc := service.NewProgramService(repo)

	got, err := svc.ListPrograms(context.Background(), dto.ProgramListQuery{Page: 2, PageSize: 10})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if got.Total != 42 || got.TotalPage != 5 {
		t.Fatalf("expected total=42 total_pages=5, got %+v", got)
	}
}

func TestProgramServiceList_PropagatesRepoError(t *testing.T) {
	repo := &fakeProgramRepo{listErr: errors.New("db failure")}
	svc := service.NewProgramService(repo)

	_, err := svc.ListPrograms(context.Background(), dto.ProgramListQuery{})
	if err == nil {
		t.Fatal("expected error from repo, got nil")
	}
}

func TestProgramServiceList_EmptyResult_NoError(t *testing.T) {
	repo := &fakeProgramRepo{listOut: repository.ProgramListResult{Data: []repository.ProgramItem{}, Total: 0}}
	svc := service.NewProgramService(repo)

	got, err := svc.ListPrograms(context.Background(), dto.ProgramListQuery{})
	if err != nil {
		t.Fatalf("expected nil error for empty result, got %v", err)
	}
	if got.Total != 0 {
		t.Fatalf("expected total 0, got %d", got.Total)
	}
}

// ── GetProgramByID ───────────────────────────────────────────────────────────

func TestProgramServiceGetByID_ForwardsID(t *testing.T) {
	repo := &fakeProgramRepo{findOut: repository.ProgramDetail{ProgramID: "prog-1"}}
	svc := service.NewProgramService(repo)

	_, err := svc.GetProgramByID(context.Background(), "prog-1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if repo.findID != "prog-1" {
		t.Fatalf("expected id 'prog-1' forwarded, got %q", repo.findID)
	}
}

func TestProgramServiceGetByID_ReturnsDetail(t *testing.T) {
	expected := repository.ProgramDetail{ProgramID: "prog-1", Nama: "MSc CS", Jenjang: "S2"}
	repo := &fakeProgramRepo{findOut: expected}
	svc := service.NewProgramService(repo)

	got, err := svc.GetProgramByID(context.Background(), "prog-1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if got.Nama != "MSc CS" || got.Jenjang != "S2" {
		t.Fatalf("unexpected detail: %+v", got)
	}
}

func TestProgramServiceGetByID_NotFound_PropagatesErr(t *testing.T) {
	repo := &fakeProgramRepo{findErr: errs.ErrProgramNotFound}
	svc := service.NewProgramService(repo)

	_, err := svc.GetProgramByID(context.Background(), "missing")
	if !errors.Is(err, errs.ErrProgramNotFound) {
		t.Fatalf("expected ErrProgramNotFound, got %v", err)
	}
}

func TestProgramServiceGetByID_PropagatesGenericError(t *testing.T) {
	repo := &fakeProgramRepo{findErr: errors.New("connection reset")}
	svc := service.NewProgramService(repo)

	_, err := svc.GetProgramByID(context.Background(), "prog-1")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
