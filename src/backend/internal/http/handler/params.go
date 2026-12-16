package handler

import (
	"regexp"

	"github.com/gin-gonic/gin"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/http/response"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func uuidParam(c *gin.Context, name string) (string, bool) {
	v := c.Param(name)
	if !uuidPattern.MatchString(v) {
		response.Error(c, domain.ErrNotFound)
		return "", false
	}
	return v, true
}
