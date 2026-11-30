package middleware

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PouyaOm/Elora-shop/internal/http/response"
)

// Recovery turns panics into a 500 response in the standard envelope.
func Recovery(log *slog.Logger) gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered any) {
		log.Error("panic recovered", "error", recovered)
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "خطای داخلی سرور رخ داد")
	})
}
