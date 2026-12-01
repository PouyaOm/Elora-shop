package domain

// Error is a business error with a stable code the frontend can rely on.
// The HTTP status for each code is decided in one place: http/response/errors.go.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code }

var (
	ErrNotFound           = &Error{Code: "NOT_FOUND", Message: "موردی پیدا نشد"}
	ErrEmailTaken         = &Error{Code: "EMAIL_TAKEN", Message: "این ایمیل قبلاً ثبت شده است"}
	ErrInvalidCredentials = &Error{Code: "INVALID_CREDENTIALS", Message: "ایمیل یا رمز عبور اشتباه است"}
	ErrUnauthorized       = &Error{Code: "UNAUTHORIZED", Message: "برای دسترسی باید وارد شوید"}
	ErrForbidden          = &Error{Code: "FORBIDDEN", Message: "شما اجازه‌ی دسترسی به این بخش را ندارید"}
	ErrTokenInvalid       = &Error{Code: "TOKEN_INVALID", Message: "نشست شما معتبر نیست. دوباره وارد شوید"}
	ErrTooManyAttempts    = &Error{Code: "TOO_MANY_ATTEMPTS", Message: "تعداد تلاش‌ها بیش از حد مجاز است. کمی بعد دوباره امتحان کنید"}
)
