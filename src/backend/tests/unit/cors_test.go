package unit

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/PouyaOm/Elora-shop/internal/http/middleware"
)

func corsRouter(origins ...string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.CORS(origins))
	r.GET("/x", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	return r
}

func corsCall(r *gin.Engine, method, origin string, extra map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/x", nil)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestCORSAllowsListedOrigin(t *testing.T) {
	rec := corsCall(corsRouter("http://localhost:4200"), http.MethodGet, "http://localhost:4200", nil)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "http://localhost:4200", rec.Header().Get("Access-Control-Allow-Origin"))
	assert.Equal(t, "Origin", rec.Header().Get("Vary"))
	assert.Equal(t, "X-Cart-Token", rec.Header().Get("Access-Control-Expose-Headers"))
}

func TestCORSIgnoresOtherOrigins(t *testing.T) {
	rec := corsCall(corsRouter("http://localhost:4200"), http.MethodGet, "https://evil.example", nil)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))
}

func TestCORSWithoutOriginHeaderChangesNothing(t *testing.T) {
	rec := corsCall(corsRouter("http://localhost:4200"), http.MethodGet, "", nil)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))
}

func TestCORSPreflightIsAnsweredWithAllowedMethodsAndHeaders(t *testing.T) {
	rec := corsCall(corsRouter("http://localhost:4200"), http.MethodOptions, "http://localhost:4200", map[string]string{
		"Access-Control-Request-Method":  "POST",
		"Access-Control-Request-Headers": "authorization",
	})

	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Contains(t, rec.Header().Get("Access-Control-Allow-Methods"), "POST")
	assert.Contains(t, rec.Header().Get("Access-Control-Allow-Headers"), "Authorization")
	assert.Contains(t, rec.Header().Get("Access-Control-Allow-Headers"), "X-Cart-Token")
	assert.Equal(t, "http://localhost:4200", rec.Header().Get("Access-Control-Allow-Origin"))
}

func TestCORSPreflightFromUnknownOriginGetsNoAllowHeaders(t *testing.T) {
	rec := corsCall(corsRouter("http://localhost:4200"), http.MethodOptions, "https://evil.example", map[string]string{
		"Access-Control-Request-Method": "POST",
	})

	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))
	assert.Empty(t, rec.Header().Get("Access-Control-Allow-Methods"))
}

func TestCORSWildcardAllowsEveryOrigin(t *testing.T) {
	rec := corsCall(corsRouter("*"), http.MethodGet, "https://anything.example", nil)

	assert.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))
}
