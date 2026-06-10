package service

import (
	"github.com/CodingFervor/ecommerce-data-platform/internal/repository"
	"github.com/CodingFervor/ecommerce-data-platform/pkg/logger"
)

type Context struct {
	Repo *repository.Base
}

func NewContext() *Context { return &Context{Repo: &repository.Base{}} }

func (c *Context) HealthCheck() map[string]string {
	status := map[string]string{}
	if err := c.Repo.DB().Ping(); err != nil {
		status["database"] = "unhealthy"
		logger.Error("database health check failed", "error", err)
	} else { status["database"] = "healthy" }
	status["server"] = "healthy"
	return status
}
