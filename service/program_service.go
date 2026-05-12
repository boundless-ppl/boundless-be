package service

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"boundless-be/dto"
	"boundless-be/errs"
	"boundless-be/repository"
)

var isoDateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

var allowedSortBy = map[string]bool{
	"deadline": true,
	"nama":     true,
}

type ProgramService struct {
	programRepo repository.ProgramRepository
}

func NewProgramService(repo repository.ProgramRepository) *ProgramService {
	return &ProgramService{programRepo: repo}
}

func (s *ProgramService) ListPrograms(ctx context.Context, query dto.ProgramListQuery) (repository.ProgramListResult, error) {
	page := query.Page
	if page <= 0 {
		page = 1
	}
	pageSize := query.PageSize
	if pageSize <= 0 {
		pageSize = 10
	}
	if pageSize > 100 {
		pageSize = 100
	}

	if query.DeadlineFrom != "" && !isoDateRe.MatchString(query.DeadlineFrom) {
		return repository.ProgramListResult{}, fmt.Errorf("%w: deadline_from must be YYYY-MM-DD", errs.ErrInvalidInput)
	}

	sortBy := strings.ToLower(strings.TrimSpace(query.SortBy))
	if sortBy == "" {
		sortBy = "deadline"
	} else if !allowedSortBy[sortBy] {
		return repository.ProgramListResult{}, fmt.Errorf("%w: sort_by must be 'deadline' or 'nama'", errs.ErrInvalidInput)
	}

	sortOrder := strings.ToLower(strings.TrimSpace(query.SortOrder))
	if sortOrder == "" {
		sortOrder = "asc"
	} else if sortOrder != "asc" && sortOrder != "desc" {
		return repository.ProgramListResult{}, fmt.Errorf("%w: sort_order must be 'asc' or 'desc'", errs.ErrInvalidInput)
	}

	return s.programRepo.List(ctx, repository.ProgramListFilter{
		Page:         page,
		PageSize:     pageSize,
		Search:       query.Search,
		Negara:       query.Negara,
		DeadlineFrom: query.DeadlineFrom,
		SortBy:       sortBy,
		SortOrder:    sortOrder,
	})
}

func (s *ProgramService) GetProgramByID(ctx context.Context, id string) (repository.ProgramDetail, error) {
	return s.programRepo.FindByID(ctx, id)
}
