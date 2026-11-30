package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/PouyaOm/Elora-shop/internal/http/response"
)

// PingFunc checks that one dependency is reachable.
type PingFunc func(ctx context.Context) error

// Health reports the status of each dependency.
func Health(checks map[string]PingFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()

		status := make(map[string]string, len(checks))
		healthy := true
		for name, ping := range checks {
			if err := ping(ctx); err != nil {
				status[name] = "down"
				healthy = false
			} else {
				status[name] = "up"
			}
		}

		if !healthy {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, response.Envelope{
				Success: false,
				Data:    status,
				Error:   &response.ErrorBody{Code: "UNHEALTHY", Message: "یکی از سرویس‌ها در دسترس نیست"},
			})
			return
		}
		response.OK(c, http.StatusOK, status)
	}
}
