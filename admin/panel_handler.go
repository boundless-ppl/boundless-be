package admin

import (
	"context"
	htmltemplate "html/template"
	"log"
	"net/http"

	"boundless-be/model"
	"boundless-be/service"

	"github.com/gin-gonic/gin"
)

type PaymentPanelServicer interface {
	ListAdminPayments(ctx context.Context, query, status string, page, pageSize int) (service.AdminListPaymentsOutput, error)
	UpdatePaymentStatus(ctx context.Context, adminUserID, paymentID, status string, startDate, adminNote, proofDocumentID *string) (service.AdminUpdatePaymentStatusOutput, error)
}

type paymentPanelHandler struct {
	svc           PaymentPanelServicer
	resolveUserID func(*gin.Context) (string, bool)
	tmpl          *htmltemplate.Template
}

func newPaymentPanelHandler(svc PaymentPanelServicer, resolveUserID func(*gin.Context) (string, bool)) *paymentPanelHandler {
	return &paymentPanelHandler{
		svc:           svc,
		resolveUserID: resolveUserID,
		tmpl:          htmltemplate.Must(htmltemplate.New("payment_status_panel").Parse(paymentStatusPanelTemplate)),
	}
}

func (h *paymentPanelHandler) handleStatusPanel(ctx *gin.Context) {
	applyAdminSecurityHeaders(ctx)

	if _, ok := h.resolveUserID(ctx); !ok {
		ctx.Redirect(http.StatusFound, "/"+urlPrefix+"/login")
		return
	}

	csrfToken, err := generateCSRFToken()
	if err != nil {
		log.Printf("admin payment panel csrf generation failed: %v", err)
		ctx.String(http.StatusInternalServerError, "failed to load payment status panel")
		return
	}
	setAdminCSRFCookie(ctx, csrfToken)

	result, err := h.svc.ListAdminPayments(ctx.Request.Context(), "", string(model.PaymentStatusPending), 1, 50)
	if err != nil {
		log.Printf("admin payment panel load failed: %v", err)
		ctx.String(http.StatusInternalServerError, "failed to load payment status panel")
		return
	}

	pageData := struct {
		Title  string
		Items  []paymentStatusPanelItem
		Prefix string
		CSRF   string
	}{
		Title:  "Payment Status Panel",
		Items:  buildPanelItems(result.Items),
		Prefix: "/" + urlPrefix,
		CSRF:   csrfToken,
	}

	if err := h.tmpl.Execute(ctx.Writer, pageData); err != nil {
		log.Printf("admin payment panel render failed: %v", err)
	}
}

func (h *paymentPanelHandler) handleStatusUpdate(ctx *gin.Context) {
	applyAdminSecurityHeaders(ctx)

	adminUserID, ok := h.resolveUserID(ctx)
	if !ok {
		ctx.Redirect(http.StatusFound, "/"+urlPrefix+"/login")
		return
	}

	if !validateAdminCSRF(ctx) {
		ctx.String(http.StatusForbidden, "forbidden")
		return
	}

	paymentID, status, adminNotePtr, err := validatePaymentStatusUpdateInput(
		ctx.PostForm("payment_id"),
		ctx.PostForm("status"),
		ctx.PostForm("admin_note"),
	)
	if err != nil {
		ctx.String(http.StatusBadRequest, "invalid input")
		return
	}

	_, err = h.svc.UpdatePaymentStatus(ctx.Request.Context(), adminUserID, paymentID, status, nil, adminNotePtr, nil)
	if err != nil {
		log.Printf("admin payment status update failed (payment_id=%s): %v", paymentID, err)
		ctx.String(http.StatusBadRequest, "failed to update payment status")
		return
	}

	logAdminAudit(adminUserID, "update_payment_status", paymentID, status)
	ctx.Redirect(http.StatusFound, "/"+urlPrefix+"/payment-panel/status")
}
