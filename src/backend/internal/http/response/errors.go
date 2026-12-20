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
	"INVALID_CREDENTIALS": http.StatusUnauthorized,
	"UNAUTHORIZED":        http.StatusUnauthorized,
	"TOKEN_INVALID":       http.StatusUnauthorized,
	"FORBIDDEN":           http.StatusForbidden,
	"TOO_MANY_ATTEMPTS":   http.StatusTooManyRequests,

	"EMAIL_TAKEN":     http.StatusConflict,
	"SLUG_TAKEN":      http.StatusConflict,
	"CATEGORY_IN_USE": http.StatusConflict,
	"VARIANT_EXISTS":  http.StatusConflict,
	"SKU_TAKEN":       http.StatusConflict,

	"COUPON_CODE_TAKEN":     http.StatusConflict,
	"OUT_OF_STOCK":          http.StatusConflict,
	"CART_FULL":             http.StatusConflict,
	"INVALID_QUANTITY":      http.StatusBadRequest,
	"ALREADY_REVIEWED":      http.StatusConflict,
	"INVALID_STATUS_CHANGE": http.StatusConflict,

	"INVALID_PRICE_RANGE": http.StatusBadRequest,
	"COUPON_INVALID":      http.StatusBadRequest,
	"COUPON_EXPIRED":      http.StatusBadRequest,
	"COUPON_MIN_PURCHASE": http.StatusBadRequest,
	"COUPON_EXHAUSTED":    http.StatusBadRequest,

	"INVALID_PARENT":   http.StatusBadRequest,
	"INVALID_CATEGORY": http.StatusBadRequest,
	"INVALID_FILE":     http.StatusBadRequest,
	"FILE_TOO_LARGE":   http.StatusRequestEntityTooLarge,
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
	case "gt", "gte", "lt", "lte":
		return "عدد وارد شده خارج از بازه‌ی مجاز است"
	case "oneof":
		return "مقدار انتخاب‌شده مجاز نیست"
	case "uuid":
		return "شناسه معتبر نیست"
	case "slug":
		return "فقط حروف کوچک انگلیسی، عدد و خط تیره مجاز است"
	default:
		return "مقدار وارد شده معتبر نیست"
	}
}
