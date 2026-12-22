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

	ErrSlugTaken       = &Error{Code: "SLUG_TAKEN", Message: "این نشانه‌ی انگلیسی (slug) قبلاً استفاده شده است"}
	ErrInvalidParent   = &Error{Code: "INVALID_PARENT", Message: "دسته‌ی والد معتبر نیست. فقط یک سطح زیردسته مجاز است"}
	ErrCategoryInUse   = &Error{Code: "CATEGORY_IN_USE", Message: "این دسته زیردسته یا محصول دارد و حذف نمی‌شود"}
	ErrInvalidCategory = &Error{Code: "INVALID_CATEGORY", Message: "دسته‌ی انتخاب‌شده وجود ندارد"}
	ErrVariantExists   = &Error{Code: "VARIANT_EXISTS", Message: "این سایز و رنگ برای محصول قبلاً ثبت شده است"}
	ErrSKUTaken        = &Error{Code: "SKU_TAKEN", Message: "این کد کالا (SKU) قبلاً استفاده شده است"}
	ErrInvalidFile     = &Error{Code: "INVALID_FILE", Message: "فایل ارسال‌شده تصویر معتبر نیست (فقط JPG، PNG و WebP)"}
	ErrFileTooLarge    = &Error{Code: "FILE_TOO_LARGE", Message: "حجم فایل بیشتر از حد مجاز است"}

	ErrCouponCodeTaken  = &Error{Code: "COUPON_CODE_TAKEN", Message: "این کد تخفیف قبلاً ثبت شده است"}
	ErrCouponInvalid	= &Error{Code: "COUPON_INVALID", Message: "کد تخفیف معتبر نیست"}
	ErrCouponExpired	= &Error{Code: "COUPON_EXPIRED", Message: "مهلت استفاده از این کد تخفیف تمام شده است"}
	ErrCouponMinPurchase = &Error{Code: "COUPON_MIN_PURCHASE", Message: "مبلغ سفارش کمتر از حداقل خرید این کد تخفیف است"}
	ErrCouponExhausted  = &Error{Code: "COUPON_EXHAUSTED", Message: "سقف استفاده از این کد تخفیف پر شده است"}
	ErrOutOfStock	   = &Error{Code: "OUT_OF_STOCK", Message: "موجودی این کالا کافی نیست"}
	ErrAlreadyReviewed  = &Error{Code: "ALREADY_REVIEWED", Message: "شما قبلاً برای این محصول نظر ثبت کرده‌اید"}
	ErrInvalidPriceRange = &Error{Code: "INVALID_PRICE_RANGE", Message: "بازه‌ی قیمت معتبر نیست"}
	ErrInvalidStatusChange = &Error{Code: "INVALID_STATUS_CHANGE", Message: "تغییر وضعیت سفارش به این حالت مجاز نیست"}
	ErrInvalidQuantity = &Error{Code: "INVALID_QUANTITY", Message: "تعداد باید بین ۱ تا ۱۰۰ باشد"}
	ErrCartFull = &Error{Code: "CART_FULL", Message: "سبد خرید پر است. ابتدا چند کالا را حذف کنید"}
	ErrEmptyCart = &Error{Code: "EMPTY_CART", Message: "سبد خرید شما خالی است"}
)
