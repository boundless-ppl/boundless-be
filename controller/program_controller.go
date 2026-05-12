package controller

import (
	"errors"
	"net/http"

	"boundless-be/dto"
	"boundless-be/errs"
	"boundless-be/repository"
	"boundless-be/service"

	"github.com/gin-gonic/gin"
)

type ProgramController struct {
	service *service.ProgramService
}

func NewProgramController(s *service.ProgramService) *ProgramController {
	return &ProgramController{service: s}
}

func toProgramUniversityResponse(item repository.ProgramItem) dto.ProgramUniversityResponse {
	return dto.ProgramUniversityResponse{
		UniversityID: item.UniversityID,
		Nama:         item.UniversityNama,
		Kota:         item.UniversityKota,
		Negara:       item.NamaNegaraLabel,
		Ranking:      item.UniversityRanking,
		Website:      item.UniversityWebsite,
	}
}

func toProgramUniversityResponseFromDetail(d repository.ProgramDetail) dto.ProgramUniversityResponse {
	return dto.ProgramUniversityResponse{
		UniversityID: d.UniversityID,
		Nama:         d.UniversityNama,
		Kota:         d.UniversityKota,
		Negara:       d.NamaNegaraLabel,
		Ranking:      d.UniversityRanking,
		Website:      d.UniversityWebsite,
	}
}

func (c *ProgramController) List(ctx *gin.Context) {
	var query dto.ProgramListQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.ErrorResponse{Error: "invalid query"})
		return
	}

	result, err := c.service.ListPrograms(ctx.Request.Context(), query)
	if err != nil {
		if errors.Is(err, errs.ErrInvalidInput) {
			ctx.JSON(http.StatusBadRequest, dto.ErrorResponse{Error: "invalid query parameter"})
			return
		}
		ctx.JSON(http.StatusInternalServerError, dto.ErrorResponse{Error: "internal server error"})
		return
	}

	data := make([]dto.ProgramListItemResponse, 0, len(result.Data))
	for _, item := range result.Data {
		data = append(data, dto.ProgramListItemResponse{
			ProgramID:        item.ProgramID,
			Nama:             item.Nama,
			Jenjang:          item.Jenjang,
			Bahasa:           item.Bahasa,
			Universitas:      toProgramUniversityResponse(item),
			EarliestDeadline: item.EarliestDeadline,
		})
	}

	ctx.JSON(http.StatusOK, dto.ProgramListResponse{
		Data:      data,
		Total:     result.Total,
		Page:      result.Page,
		PageSize:  result.PageSize,
		TotalPage: result.TotalPage,
	})
}

func (c *ProgramController) GetByID(ctx *gin.Context) {
	id := ctx.Param("id")
	detail, err := c.service.GetProgramByID(ctx.Request.Context(), id)
	if err != nil {
		if errors.Is(err, errs.ErrProgramNotFound) {
			ctx.JSON(http.StatusNotFound, dto.ErrorResponse{Error: "program not found"})
			return
		}
		ctx.JSON(http.StatusInternalServerError, dto.ErrorResponse{Error: "internal server error"})
		return
	}

	paths := make([]dto.AdmissionPathResponse, 0, len(detail.AdmissionPaths))
	for _, p := range detail.AdmissionPaths {
		paths = append(paths, dto.AdmissionPathResponse{
			AdmissionID:        p.AdmissionID,
			Nama:               p.Nama,
			Intake:             p.Intake,
			Deadline:           p.Deadline,
			RequiresSupervisor: p.RequiresSupervisor,
			WebsiteURL:         p.WebsiteURL,
		})
	}

	fundings := make([]dto.ProgramFundingResponse, 0, len(detail.Funding))
	for _, f := range detail.Funding {
		fundings = append(fundings, dto.ProgramFundingResponse{
			FundingID:      f.FundingID,
			NamaBeasiswa:   f.NamaBeasiswa,
			Provider:       f.Provider,
			TipePembiayaan: string(f.TipePembiayaan),
			Deskripsi:      f.Deskripsi,
			Website:        f.Website,
			Persyaratan:    f.Persyaratan,
			Benefit:        f.Benefit,
		})
	}

	ctx.JSON(http.StatusOK, dto.ProgramDetailResponse{
		ProgramID:      detail.ProgramID,
		Nama:           detail.Nama,
		Jenjang:        detail.Jenjang,
		Bahasa:         detail.Bahasa,
		ProgramURL:     detail.ProgramURL,
		Universitas:    toProgramUniversityResponseFromDetail(detail),
		AdmissionPaths: paths,
		Funding:        fundings,
	})
}
