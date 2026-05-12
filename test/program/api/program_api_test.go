package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"boundless-be/api"
	"boundless-be/dto"
	"boundless-be/errs"
	"boundless-be/repository"
)

func TestMain(m *testing.M) {
	os.Setenv("AUTH_SECRET", "test-secret")
	os.Setenv("CORS_ALLOWED_ORIGINS", "*")
	os.Exit(m.Run())
}

type testProgramRepo struct {
	listOut repository.ProgramListResult
	listErr error
	findOut repository.ProgramDetail
	findErr error
}

func (r *testProgramRepo) List(ctx context.Context, filter repository.ProgramListFilter) (repository.ProgramListResult, error) {
	return r.listOut, r.listErr
}

func (r *testProgramRepo) FindByID(ctx context.Context, id string) (repository.ProgramDetail, error) {
	return r.findOut, r.findErr
}

func newHandler(repo repository.ProgramRepository) http.Handler {
	return api.NewHandler(api.Dependencies{
		ProgramRepo: repo,
	})
}

// ── Route registration sanity ─────────────────────────────────────────────────

func TestProgramListRouteRegistered(t *testing.T) {
	h := newHandler(&testProgramRepo{
		listOut: repository.ProgramListResult{Data: []repository.ProgramItem{}, Total: 0},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/programs", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code == http.StatusNotFound {
		t.Fatalf("GET /api/programs route not registered (404)")
	}
}

func TestProgramDetailRouteRegistered(t *testing.T) {
	h := newHandler(&testProgramRepo{findErr: errs.ErrProgramNotFound})

	req := httptest.NewRequest(http.MethodGet, "/api/programs/some-id", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	// 404 from our handler (program not found) is different from gin 404 (route not found)
	if rec.Code == http.StatusNotFound {
		var body map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("route not registered or invalid response: %v", err)
		}
		// Gin's 404 has no JSON body — our handler's 404 does
		if _, hasError := body["error"]; !hasError {
			t.Fatal("GET /api/programs/:id route not registered")
		}
	}
}

// ── Integration-style: list -> 200 with pagination metadata ───────────────────

func TestProgramListApiReturns200WithData(t *testing.T) {
	h := newHandler(&testProgramRepo{
		listOut: repository.ProgramListResult{
			Data: []repository.ProgramItem{{
				ProgramID:        "prog-api-1",
				Nama:             "MSc Data Science",
				Jenjang:          "S2",
				Bahasa:           "English",
				NamaNegaraLabel:  "United Kingdom",
				EarliestDeadline: "2025-10-01",
			}},
			Total:     1,
			Page:      1,
			PageSize:  10,
			TotalPage: 1,
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/programs", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d — body: %s", rec.Code, rec.Body.String())
	}
	var out dto.ProgramListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(out.Data) != 1 || out.Data[0].ProgramID != "prog-api-1" {
		t.Fatalf("unexpected response: %+v", out)
	}
	if out.Total != 1 || out.TotalPage != 1 {
		t.Fatalf("unexpected pagination: %+v", out)
	}
}

// ── Integration-style: list -> 200 with empty data (not 404) ──────────────────

func TestProgramListApiEmptyReturns200(t *testing.T) {
	h := newHandler(&testProgramRepo{
		listOut: repository.ProgramListResult{Data: []repository.ProgramItem{}, Total: 0},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/programs?search=nomatch", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for empty search result, got %d", rec.Code)
	}
}

// ── Integration-style: detail -> 200 ──────────────────────────────────────────

func TestProgramDetailApiReturns200(t *testing.T) {
	h := newHandler(&testProgramRepo{
		findOut: repository.ProgramDetail{
			ProgramID:      "prog-api-1",
			Nama:           "MSc CS",
			Jenjang:        "S2",
			AdmissionPaths: []repository.ProgramAdmissionPath{},
			Funding:        []repository.ProgramFunding{},
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/programs/prog-api-1", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d — body: %s", rec.Code, rec.Body.String())
	}
	var out dto.ProgramDetailResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.ProgramID != "prog-api-1" {
		t.Fatalf("expected program_id 'prog-api-1', got %q", out.ProgramID)
	}
}

// ── Integration-style: detail not found -> 404 ────────────────────────────────

func TestProgramDetailApiNotFoundReturns404(t *testing.T) {
	h := newHandler(&testProgramRepo{findErr: errs.ErrProgramNotFound})

	req := httptest.NewRequest(http.MethodGet, "/api/programs/ghost", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

// ── Integration-style: invalid sort_by -> 400 ─────────────────────────────────

func TestProgramListApiInvalidSortByReturns400(t *testing.T) {
	h := newHandler(&testProgramRepo{})

	req := httptest.NewRequest(http.MethodGet, "/api/programs?sort_by=hack", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid sort_by, got %d", rec.Code)
	}
}

// ── Integration-style: internal server error -> 500 ───────────────────────────

func TestProgramListApiInternalErrorReturns500(t *testing.T) {
	h := newHandler(&testProgramRepo{listErr: context.DeadlineExceeded})

	req := httptest.NewRequest(http.MethodGet, "/api/programs", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}
