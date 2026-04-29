package api

import (
	"boundless-be/controller"
	"boundless-be/middleware"
	"boundless-be/repository"
	"boundless-be/service"

	"github.com/gin-gonic/gin"
)

func paymentSecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Cache-Control", "no-store")
		c.Header("Referrer-Policy", "no-referrer")
		c.Next()
	}
}

func registerPaymentRoutes(router *gin.Engine, paymentRepo repository.PaymentRepository, userRepo repository.UserRepository) {
	paymentService := service.NewPaymentService(paymentRepo)
	paymentController := controller.NewPaymentController(paymentService)
	authService := service.NewAuthService(userRepo)
	authMiddleware := middleware.NewAuthMiddleware(authService)

	router.GET("/subscriptions/packages", paymentSecurityHeaders(), paymentController.ListPackages)

	paymentGroup := router.Group("/payments")
	paymentGroup.Use(paymentSecurityHeaders())
	paymentGroup.Use(authMiddleware.RequireAuth())
	paymentGroup.POST("", paymentController.CreatePayment)
	paymentGroup.GET("/:id", paymentController.GetMyPayment)
	paymentGroup.POST("/:id/proof", paymentController.UploadPaymentProof)

	adminPayments := router.Group("/admin/payments")
	adminPayments.Use(paymentSecurityHeaders())
	adminPayments.Use(authMiddleware.RequireAuth())
	adminPayments.Use(authMiddleware.RequireRole("admin"))
	adminPayments.GET("", paymentController.ListAdminPayments)
	adminPayments.PATCH("/:id/status", paymentController.UpdatePaymentStatus)
}
