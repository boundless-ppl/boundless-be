package api

import (
	"boundless-be/controller"
	"boundless-be/repository"
	"boundless-be/service"

	"github.com/gin-gonic/gin"
)

func registerProgramRoutes(router *gin.Engine, repo repository.ProgramRepository) {
	svc := service.NewProgramService(repo)
	ctrl := controller.NewProgramController(svc)

	router.GET("/api/programs", ctrl.List)
	router.GET("/api/programs/:id", ctrl.GetByID)
}
