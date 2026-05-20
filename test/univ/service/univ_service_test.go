package service_test

import (
	"boundless-be/dto"
	"boundless-be/errs"
	"boundless-be/model"
	"boundless-be/service"
	"context"
	"errors"
	"testing"
)

type testUniversityRepo struct {
	data map[string]model.University
}

func newTestUniversityRepo() *testUniversityRepo {
	return &testUniversityRepo{
		data: map[string]model.University{},
	}
}

func (r *testUniversityRepo) Create(ctx context.Context, u model.University) (model.University, error) {
	r.data[u.ID] = u
	return u, nil
}

func (r *testUniversityRepo) FindAll(ctx context.Context) ([]model.University, error) {
	var result []model.University
	for _, v := range r.data {
		result = append(result, v)
	}
	return result, nil
}

func (r *testUniversityRepo) FindByID(ctx context.Context, id string) (model.University, error) {
	u, ok := r.data[id]
	if !ok {
		return model.University{}, errs.ErrUniversityNotFound
	}
	return u, nil
}

func (r *testUniversityRepo) Update(ctx context.Context, u model.University) (model.University, error) {
	if _, ok := r.data[u.ID]; !ok {
		return model.University{}, errs.ErrUniversityNotFound
	}
	r.data[u.ID] = u
	return u, nil
}

func (r *testUniversityRepo) Delete(ctx context.Context, id string) error {
	if _, ok := r.data[id]; !ok {
		return errs.ErrUniversityNotFound
	}
	delete(r.data, id)
	return nil
}

func TestCreateUniversity_ShouldSuccess(t *testing.T) {
	repo := newTestUniversityRepo()
	svc := service.NewUniversityService(repo)

	input := dto.CreateUniversityRequest{
		NegaraID:  "INA",
		Nama:      "ITB",
		Kota:      "Bandung",
		Tipe:      string(model.NATIONAL),
		Deskripsi: "Institut Teknologi Bandung",
		Website:   "https://itb.ac.id",
	}

	result, err := svc.CreateUniversity(context.Background(), input)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}

	if result.Nama != "ITB" {
		t.Fatal("expected university to be created")
	}
}

func TestCreateUniversity_ShouldFailIfAnyRequiredFieldEmpty(t *testing.T) {

	tests := []struct {
		name  string
		input dto.CreateUniversityRequest
	}{
		{
			name: "nama kosong",
			input: dto.CreateUniversityRequest{
				NegaraID:  "INA",
				Nama:      "",
				Kota:      "Bandung",
				Tipe:      string(model.NATIONAL),
				Deskripsi: "Institut Teknologi Bandung",
				Website:   "https://itb.ac.id",
			},
		},
		{
			name: "kota kosong",
			input: dto.CreateUniversityRequest{
				NegaraID:  "INA",
				Nama:      "ITB",
				Kota:      "",
				Tipe:      string(model.NATIONAL),
				Deskripsi: "Institut Teknologi Bandung",
				Website:   "https://itb.ac.id",
			},
		},
		{
			name: "tipe kosong",
			input: dto.CreateUniversityRequest{
				NegaraID:  "INA",
				Nama:      "ITB",
				Kota:      "Bandung",
				Tipe:      "",
				Deskripsi: "Institut Teknologi Bandung",
				Website:   "https://itb.ac.id",
			},
		},
		{
			name: "deskripsi kosong",
			input: dto.CreateUniversityRequest{
				NegaraID:  "INA",
				Nama:      "ITB",
				Kota:      "Bandung",
				Tipe:      string(model.NATIONAL),
				Deskripsi: "",
				Website:   "https://itb.ac.id",
			},
		},
		{
			name: "website kosong",
			input: dto.CreateUniversityRequest{
				NegaraID:  "INA",
				Nama:      "ITB",
				Kota:      "Bandung",
				Tipe:      string(model.NATIONAL),
				Deskripsi: "Institut Teknologi Bandung",
				Website:   "",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			repo := newTestUniversityRepo()
			svc := service.NewUniversityService(repo)

			_, err := svc.CreateUniversity(context.Background(), tt.input)

			if !errors.Is(err, errs.ErrInvalidInput) {
				t.Fatalf("expected %v, got %v", errs.ErrInvalidInput, err)
			}
		})
	}
}

func TestGetAllUniversities_ShouldReturnData(t *testing.T) {
	repo := newTestUniversityRepo()

	repo.data["1"] = model.University{
		ID:       "1",
		Nama:     "ITB",
		NegaraID: "INA",
		Kota:     "Bandung",
		Tipe:     model.NATIONAL,
	}

	svc := service.NewUniversityService(repo)

	result, err := svc.GetAllUniversities(context.Background())
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}

	if len(result) != 1 {
		t.Fatal("expected 1 university")
	}
}

func TestGetUniversityByID_ShouldReturnDataIfExists(t *testing.T) {
	repo := newTestUniversityRepo()

	repo.data["1"] = model.University{
		ID:   "1",
		Nama: "ITB",
	}

	svc := service.NewUniversityService(repo)

	result, err := svc.GetUniversityByID(context.Background(), "1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}

	if result.ID != "1" {
		t.Fatal("expected university to exist")
	}
}

func TestGetUniversityByID_ShouldReturnErrorIfNotFound(t *testing.T) {
	repo := newTestUniversityRepo()
	svc := service.NewUniversityService(repo)

	_, err := svc.GetUniversityByID(context.Background(), "999")

	if !errors.Is(err, errs.ErrUniversityNotFound) {
		t.Fatalf("expected %v, got %v", errs.ErrUniversityNotFound, err)
	}
}

func TestUpdateUniversity_ShouldFailIfNotFound(t *testing.T) {
	repo := newTestUniversityRepo()
	svc := service.NewUniversityService(repo)

	update := dto.UpdateUniversityRequest{
		Nama: "Random Updated",
	}

	_, err := svc.UpdateUniversity(context.Background(), "999", update)

	if !errors.Is(err, errs.ErrUniversityNotFound) {
		t.Fatalf("expected %v, got %v", errs.ErrUniversityNotFound, err)
	}
}

func TestUpdateUniversity_ShouldPatchFields(t *testing.T) {
	repo := newTestUniversityRepo()

	repo.data["1"] = model.University{
		ID:   "1",
		Nama: "ITB",
		Kota: "Bandung",
	}

	svc := service.NewUniversityService(repo)

	updatePayload := dto.UpdateUniversityRequest{
		Nama: "ITB Updated",
	}

	updated, err := svc.UpdateUniversity(context.Background(), "1", updatePayload)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}

	if updated.Nama != "ITB Updated" {
		t.Fatal("expected name to be patched")
	}
	if updated.Kota != "Bandung" {
		t.Fatal("expected other fields unchanged")
	}
}

func TestDeleteUniversity_ShouldSuccess(t *testing.T) {
	repo := newTestUniversityRepo()

	repo.data["1"] = model.University{ID: "1"}

	svc := service.NewUniversityService(repo)

	err := svc.DeleteUniversity(context.Background(), "1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
}

func TestDeleteUniversity_ShouldFailIfNotFound(t *testing.T) {
	repo := newTestUniversityRepo()
	svc := service.NewUniversityService(repo)

	err := svc.DeleteUniversity(context.Background(), "999")

	if !errors.Is(err, errs.ErrUniversityNotFound) {
		t.Fatalf("expected %v, got %v", errs.ErrUniversityNotFound, err)
	}
}

func TestUpdateUniversity_ShouldPatchAllFields(t *testing.T) {
	repo := newTestUniversityRepo()
	repo.data["1"] = model.University{ID: "1", Nama: "ITB", Kota: "Bandung"}
	svc := service.NewUniversityService(repo)

	ranking := 5
	payload := dto.UpdateUniversityRequest{
		NegaraID:  "INA",
		Nama:      "ITB Updated",
		Kota:      "Bandung Updated",
		Tipe:      string(model.PRIVATE),
		Deskripsi: "Updated description",
		Website:   "https://itb-updated.ac.id",
		Ranking:   &ranking,
	}

	updated, err := svc.UpdateUniversity(context.Background(), "1", payload)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}

	if updated.NegaraID != "INA" {
		t.Fatalf("expected NegaraID INA, got %s", updated.NegaraID)
	}
	if updated.Nama != "ITB Updated" {
		t.Fatalf("expected Nama ITB Updated, got %s", updated.Nama)
	}
	if updated.Kota != "Bandung Updated" {
		t.Fatalf("expected Kota Bandung Updated, got %s", updated.Kota)
	}
	if updated.Tipe != model.PRIVATE {
		t.Fatalf("expected Tipe PRIVATE, got %s", updated.Tipe)
	}
	if updated.Deskripsi != "Updated description" {
		t.Fatalf("expected Deskripsi updated, got %s", updated.Deskripsi)
	}
	if updated.Website != "https://itb-updated.ac.id" {
		t.Fatalf("expected Website updated, got %s", updated.Website)
	}
	if updated.Ranking == nil || *updated.Ranking != 5 {
		t.Fatalf("expected Ranking 5, got %v", updated.Ranking)
	}
}

func TestCreateUniversity_ShouldFailIfTipeInvalid(t *testing.T) {
	repo := newTestUniversityRepo()
	svc := service.NewUniversityService(repo)

	_, err := svc.CreateUniversity(context.Background(), dto.CreateUniversityRequest{
		NegaraID:  "INA",
		Nama:      "ITB",
		Kota:      "Bandung",
		Tipe:      "INVALID",
		Deskripsi: "desc",
		Website:   "https://itb.ac.id",
	})

	if !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("expected %v, got %v", errs.ErrInvalidInput, err)
	}
}

func TestUpdateUniversity_ShouldFailIfTipeInvalid(t *testing.T) {
	repo := newTestUniversityRepo()
	repo.data["1"] = model.University{ID: "1", Tipe: model.NATIONAL}
	svc := service.NewUniversityService(repo)

	_, err := svc.UpdateUniversity(context.Background(), "1", dto.UpdateUniversityRequest{
		Tipe: "INVALID",
	})

	if !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("expected %v, got %v", errs.ErrInvalidInput, err)
	}
}
