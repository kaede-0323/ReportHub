package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"report-share/internal/middleware"
	"report-share/internal/service"

	"github.com/gin-gonic/gin"
)

func newTestAuthService(t *testing.T) *service.AuthService {
	t.Helper()
	svc, err := service.NewAuthService("test-secret-key-for-middleware")
	if err != nil {
		t.Fatalf("failed to create AuthService: %v", err)
	}
	return svc
}

func setupRouter(authSvc *service.AuthService, handler gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/protected", middleware.AuthRequired(authSvc), handler)
	return r
}

func TestAuthRequired_MissingCookie(t *testing.T) {
	authSvc := newTestAuthService(t)
	r := setupRouter(authSvc, func(c *gin.Context) {
		c.Status(200)
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestAuthRequired_InvalidToken(t *testing.T) {
	authSvc := newTestAuthService(t)
	r := setupRouter(authSvc, func(c *gin.Context) {
		c.Status(200)
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.AddCookie(&http.Cookie{Name: "token", Value: "this-is-not-a-valid-jwt"})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestAuthRequired_ValidToken_SetsContextValues(t *testing.T) {
	authSvc := newTestAuthService(t)

	var (
		capturedUserID  int32
		capturedIsAdmin bool
	)

	r := setupRouter(authSvc, func(c *gin.Context) {
		capturedUserID = middleware.GetCurrentUserID(c)
		capturedIsAdmin = middleware.GetCurrentUserIsAdmin(c)
		c.Status(200)
	})

	token, err := authSvc.GenerateToken(42, true)
	if err != nil {
		t.Fatalf("failed to generate token: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.AddCookie(&http.Cookie{Name: "token", Value: token})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	if capturedUserID != 42 {
		t.Errorf("expected user_id=42, got %d", capturedUserID)
	}
	if !capturedIsAdmin {
		t.Errorf("expected is_admin=true, got false")
	}
}

func TestAuthRequired_ValidToken_NonAdmin(t *testing.T) {
	authSvc := newTestAuthService(t)

	var capturedIsAdmin bool

	r := setupRouter(authSvc, func(c *gin.Context) {
		capturedIsAdmin = middleware.GetCurrentUserIsAdmin(c)
		c.Status(200)
	})

	token, err := authSvc.GenerateToken(10, false)
	if err != nil {
		t.Fatalf("failed to generate token: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.AddCookie(&http.Cookie{Name: "token", Value: token})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	if capturedIsAdmin {
		t.Errorf("expected is_admin=false, got true")
	}
}

func TestGetCurrentUserID_NotSet(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	if id := middleware.GetCurrentUserID(c); id != 0 {
		t.Errorf("expected 0 for missing user_id, got %d", id)
	}
}

func TestGetCurrentUserIsAdmin_NotSet(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	if isAdmin := middleware.GetCurrentUserIsAdmin(c); isAdmin {
		t.Errorf("expected false for missing is_admin, got true")
	}
}
