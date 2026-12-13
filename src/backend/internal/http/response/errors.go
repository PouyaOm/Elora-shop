package response

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

var statusByCode = map[string]int{
	"NOT_FOUND":           http.StatusNotFound,
	"EMAIL_TAKEN":         http.StatusConflict,
	"INVALID_CREDENTIALS": http.StatusUnauthorized,
	"UNAUTHORIZED":        http.StatusUnauthorized,
	"TOKEN_INVALID":       http.StatusUnauthorized,
	"FORBIDDEN":           http.StatusForbidden,
	"TOO_MANY_ATTEMPTS":   http.StatusTooManyRequests,
}

func Error(c *gin.Context, err error) {
	var de *domain.Error
	if errors.As(err, &de) {
		status, ok := statusByCode[de.Code]
		if !ok {
			status = http.StatusInternalServerError
		}
		Fail(c, status, de.Code, de.Message)
		return
	}
	_ = c.Error(err)
	Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "خطای داخلی سرور رخ داد")
}

func ValidationFailed(c *gin.Context, err error) {
	var ve validator.ValidationErrors
	if errors.As(err, &ve) {
		details := make(map[string]string, len(ve))
		for _, fe := range ve {
			details[lowerFirst(fe.Field())] = validationMessage(fe.Tag())
		}
		c.AbortWithStatusJSON(http.StatusBadRequest, Envelope{
			Success: false,
			Error: &ErrorBody{
				Code:    "VALIDATION_ERROR",
				Message: "اطلاعات ارسال‌شده معتبر نیست",
				Details: details,
			},
		})
		return
	}
	Fail(c, http.StatusBadRequest, "INVALID_JSON", "قالب درخواست معتبر نیست")
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func validationMessage(tag string) string {
	switch tag {
	case "required":
		return "این فیلد الزامی است"
	case "email":
		return "ایمیل معتبر نیست"
	case "min":
		return "مقدار وارد شده کوتاه‌تر از حد مجاز است"
	case "max":
		return "مقدار وارد شده بلندتر از حد مجاز است"
	default:
		return "مقدار وارد شده معتبر نیست"
	}
}
