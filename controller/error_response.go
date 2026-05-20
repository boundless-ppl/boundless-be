package controller

import (
	"errors"
	"net/http"

	"boundless-be/dto"
	"boundless-be/errs"

	"github.com/gin-gonic/gin"
)

type errMapping struct {
	target  error
	status  int
	message string 
}

var errMappings = []errMapping{
	{errs.ErrUnauthorized, http.StatusUnauthorized, "authentication failed"},
	{errs.ErrForbidden, http.StatusForbidden, "forbidden"},
	{errs.ErrInvalidInput, http.StatusBadRequest, "invalid input"},
	{errs.ErrNoDocumentProvided, http.StatusBadRequest, "invalid input"},
	{errs.ErrInvalidPaymentStatus, http.StatusBadRequest, "invalid payment status"},
	{errs.ErrDreamTrackerNotFound, http.StatusNotFound, "dream tracker not found"},
	{errs.ErrDocumentNotFound, http.StatusNotFound, "document not found"},
	{errs.ErrSubmissionNotFound, http.StatusNotFound, "submission not found"},
	{errs.ErrDreamRequirementNotFound, http.StatusNotFound, "dream requirement not found"},
	{errs.ErrPaymentNotFound, http.StatusNotFound, "payment not found"},
	{errs.ErrSubscriptionNotFound, http.StatusNotFound, "subscription not found"},
	{errs.ErrPaymentNotPending, http.StatusConflict, "payment already finalized"},
	{errs.ErrExternalService, http.StatusBadGateway, ""},
}


func writeError(ctx *gin.Context, err error) {
	for _, m := range errMappings {
		if errors.Is(err, m.target) {
			msg := m.message
			if msg == "" {
				msg = err.Error()
			}
			ctx.JSON(m.status, dto.ErrorResponse{Error: msg})
			return
		}
	}
	ctx.JSON(http.StatusInternalServerError, dto.ErrorResponse{Error: "internal server error"})
}
