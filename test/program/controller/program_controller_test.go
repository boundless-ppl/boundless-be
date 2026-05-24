package controller_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"boundless-be/controller"
	"boundless-be/dto"
	"boundless-be/errs"
	"boundless-be/model"
	"boundless-be/repository"
	"boundless-be/service"

	"github.com/gin-gonic/gin"
)

type fakeProgramRepository struct {
	listOut repository.ProgramListResult
	listErr error
	findOut repository.ProgramDetail
	findErr error
}

func (f *fakeProgramRepository) List(ctx context.Context, filter repository.ProgramListFilter) (repository.ProgramListResult, error) {
	return f.listOut, f.listErr
}

func (f *fakeProgramRepository) FindByID(ctx context.Context, id string) (repository.ProgramDetail, error) {
	return f.findOut, f.findErr
}

func setupProgramRouter(repo *fakeProgramRepository) *gin.Engine {
	gin.SetMode(gin.TestMode)
	svc := service.NewProgramService(repo)
	ctrl := controller.NewProgramController(svc)
	r := gin.New()
	r.GET("/api/programs", ctrl.List)
	r.GET("/api/programs/:id", ctrl.GetByID)
	return r
}

func rankingPtr(v int) *int { return &v }

// ── List — success ────────────────────────────────────────────────────────────

func TestProgramListSuccessController(t *testing.T) {
	repo := &fakeProgramRepository{
		listOut: repository.ProgramListResult{
			Data: []repository.ProgramItem{{
				ProgramID:          "prog-1",
				Nama:               "MSc Computer Science",
				Jenjang:            "S2",
				Bahasa:             "English",
				ProgramURL:         "https://ed.ac.uk/msc-cs",
				UniversityID:       "univ-1",
				UniversityNama:     "University of Edinburgh",
				UniversityKota:     "Edinburgh",
				UniversityNegaraID: "GB",
				NamaNegaraLabel:    "United Kingdom",
				UniversityRanking:  rankingPtr(20),
				UniversityWebsite:  "https://ed.ac.uk",
				EarliestDeadline:   "2025-09-15",
			}},
			Total:     1,
			Page:      1,
			PageSize:  10,
			TotalPage: 1,
		},
	}
	r := setupProgramRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/api/programs?page=1&page_size=10", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected %d got %d — body: %s", http.StatusOK, rec.Code, rec.Body.String())
	}
	var out dto.ProgramListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(out.Data) != 1 {
		t.Fatalf("expected 1 data item, got %d", len(out.Data))
	}
	if out.Data[0].ProgramID != "prog-1" {
		t.Fatalf("expected program_id 'prog-1', got %q", out.Data[0].ProgramID)
	}
	if out.Data[0].Universitas.Negara != "United Kingdom" {
		t.Fatalf("expected negara 'United Kingdom', got %q", out.Data[0].Universitas.Negara)
	}
	if out.Data[0].Universitas.Ranking == nil || *out.Data[0].Universitas.Ranking != 20 {
		t.Fatalf("expected ranking 20, got %v", out.Data[0].Universitas.Ranking)
	}
	if out.Total != 1 || out.TotalPage != 1 {
		t.Fatalf("expected total=1 total_pages=1, got %+v", out)
	}
}

// ── List — empty result returns 200 with empty array ─────────────────────────

func TestProgramListEmptyResultController(t *testing.T) {
	repo := &fakeProgramRepository{
		listOut: repository.ProgramListResult{
			Data:      []repository.ProgramItem{},
			Total:     0,
			Page:      1,
			PageSize:  10,
			TotalPage: 0,
		},
	}
	r := setupProgramRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/api/programs", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for empty result, got %d", rec.Code)
	}
	var out dto.ProgramListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(out.Data) != 0 {
		t.Fatalf("expected empty data array, got %d items", len(out.Data))
	}
	if out.Total != 0 {
		t.Fatalf("expected total 0, got %d", out.Total)
	}
}

// ── List — invalid sort_by -> 400 ─────────────────────────────────────────────

func TestProgramListInvalidSortByController(t *testing.T) {
	r := setupProgramRouter(&fakeProgramRepository{})

	req := httptest.NewRequest(http.MethodGet, "/api/programs?sort_by=injection", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid sort_by, got %d", rec.Code)
	}
	var out dto.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if out.Error == "" {
		t.Fatal("expected non-empty error message")
	}
}

// ── List — invalid sort_order -> 400 ──────────────────────────────────────────

func TestProgramListInvalidSortOrderController(t *testing.T) {
	r := setupProgramRouter(&fakeProgramRepository{})

	req := httptest.NewRequest(http.MethodGet, "/api/programs?sort_order=sideways", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid sort_order, got %d", rec.Code)
	}
}

// ── List — invalid deadline_from -> 400 ───────────────────────────────────────

func TestProgramListInvalidDeadlineFromController(t *testing.T) {
	r := setupProgramRouter(&fakeProgramRepository{})

	req := httptest.NewRequest(http.MethodGet, "/api/programs?deadline_from=31-12-2025", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid deadline_from, got %d", rec.Code)
	}
}

// ── List — repo internal error -> 500 ─────────────────────────────────────────

func TestProgramListInternalErrorController(t *testing.T) {
	repo := &fakeProgramRepository{listErr: errors.New("db failure")}
	r := setupProgramRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/api/programs", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	var out dto.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if out.Error == "" {
		t.Fatal("expected non-empty error message")
	}
}

// ── List — all query params accepted ─────────────────────────────────────────

func TestProgramListAllParamsController(t *testing.T) {
	repo := &fakeProgramRepository{
		listOut: repository.ProgramListResult{Data: []repository.ProgramItem{}, Total: 0},
	}
	r := setupProgramRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/api/programs?search=cs&negara=UK&deadline_from=2025-09-01&sort_by=nama&sort_order=desc&page=2&page_size=5", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid params, got %d — body: %s", rec.Code, rec.Body.String())
	}
}

// ── GetByID — success ────────────────────────────────────────────────────────

func TestProgramGetByIDSuccessController(t *testing.T) {
	repo := &fakeProgramRepository{
		findOut: repository.ProgramDetail{
			ProgramID:          "prog-1",
			Nama:               "MSc CS",
			Jenjang:            "S2",
			Bahasa:             "English",
			ProgramURL:         "https://ed.ac.uk/msc-cs",
			UniversityID:       "univ-1",
			UniversityNama:     "University of Edinburgh",
			UniversityKota:     "Edinburgh",
			UniversityNegaraID: "GB",
			NamaNegaraLabel:    "United Kingdom",
			UniversityRanking:  nil,
			UniversityWebsite:  "https://ed.ac.uk",
			AdmissionPaths: []repository.ProgramAdmissionPath{{
				AdmissionID:        "ap-1",
				Nama:               "September 2025",
				Intake:             "September",
				Deadline:           "2025-09-15",
				RequiresSupervisor: false,
				WebsiteURL:         "https://apply.ed.ac.uk",
			}},
			Funding: []repository.ProgramFunding{{
				FundingID:      "fund-1",
				NamaBeasiswa:   "LPDP",
				Provider:       "Kemenkeu RI",
				TipePembiayaan: model.FundingTypeScholarship,
				Deskripsi:      "Beasiswa penuh",
				Website:        "https://lpdp.go.id",
				Persyaratan:    []string{"IPK min 3.0"},
				Benefit:        []string{"Full tuition: covered"},
			}},
		},
	}
	r := setupProgramRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/api/programs/prog-1", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d — body: %s", rec.Code, rec.Body.String())
	}
	var out dto.ProgramDetailResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.ProgramID != "prog-1" {
		t.Fatalf("expected program_id 'prog-1', got %q", out.ProgramID)
	}
	if out.Universitas.Negara != "United Kingdom" {
		t.Fatalf("expected negara 'United Kingdom', got %q", out.Universitas.Negara)
	}
	if len(out.AdmissionPaths) != 1 || out.AdmissionPaths[0].AdmissionID != "ap-1" {
		t.Fatalf("expected 1 admission path with id 'ap-1', got %+v", out.AdmissionPaths)
	}
	if len(out.Funding) != 1 || out.Funding[0].FundingID != "fund-1" {
		t.Fatalf("expected 1 funding with id 'fund-1', got %+v", out.Funding)
	}
	if out.Funding[0].TipePembiayaan != "SCHOLARSHIP" {
		t.Fatalf("expected tipe_pembiayaan 'SCHOLARSHIP', got %q", out.Funding[0].TipePembiayaan)
	}
	if len(out.Funding[0].Persyaratan) != 1 || out.Funding[0].Persyaratan[0] != "IPK min 3.0" {
		t.Fatalf("expected persyaratan, got %v", out.Funding[0].Persyaratan)
	}
}

// ── GetByID — not found -> 404 ────────────────────────────────────────────────

func TestProgramGetByIDNotFoundController(t *testing.T) {
	repo := &fakeProgramRepository{findErr: errs.ErrProgramNotFound}
	r := setupProgramRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/api/programs/missing", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
	var out dto.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.Error == "" {
		t.Fatal("expected non-empty error message")
	}
}

// ── GetByID — internal error -> 500 ───────────────────────────────────────────

func TestProgramGetByIDInternalErrorController(t *testing.T) {
	repo := &fakeProgramRepository{findErr: errors.New("db timeout")}
	r := setupProgramRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/api/programs/prog-1", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

// ── GetByID — empty admission paths and funding ───────────────────────────────

func TestProgramGetByIDEmptySubresourcesController(t *testing.T) {
	repo := &fakeProgramRepository{
		findOut: repository.ProgramDetail{
			ProgramID:      "prog-2",
			Nama:           "MA Linguistics",
			AdmissionPaths: []repository.ProgramAdmissionPath{},
			Funding:        []repository.ProgramFunding{},
		},
	}
	r := setupProgramRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/api/programs/prog-2", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var out dto.ProgramDetailResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(out.AdmissionPaths) != 0 {
		t.Fatalf("expected empty admission_paths array, got %d", len(out.AdmissionPaths))
	}
	if len(out.Funding) != 0 {
		t.Fatalf("expected empty funding array, got %d", len(out.Funding))
	}
}

// ── List — bind failure -> 400 (non-integer page) ─────────────────────────────

func TestProgramListQueryBindErrorController(t *testing.T) {
	r := setupProgramRouter(&fakeProgramRepository{})

	req := httptest.NewRequest(http.MethodGet, "/api/programs?page=not-a-number", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-integer page, got %d", rec.Code)
	}
	var out dto.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if out.Error == "" {
		t.Fatal("expected non-empty error message")
	}
}

// ── Error response format ─────────────────────────────────────────────────────

func TestProgramErrorResponseFormatController(t *testing.T) {
	repo := &fakeProgramRepository{findErr: errs.ErrProgramNotFound}
	r := setupProgramRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/api/programs/x", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	// Must match repo convention: {"error": "..."}
	var raw map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if _, ok := raw["error"]; !ok {
		t.Fatalf("response must have 'error' key, got %v", raw)
	}
}
