package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"report-share/internal/config"
	"report-share/internal/repository"
	"report-share/internal/service"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// newAuthServiceForTest creates an AuthService with hakodate-ct.ac.jp as a valid school domain.
func newAuthServiceForTest(t *testing.T) *service.AuthService {
	t.Helper()
	content := `{"version":1,"schools":{"hakodate-ct.ac.jp":{}}}`
	path := t.TempDir() + "/test_domains.json"
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	svc, err := service.NewAuthService("test-secret-key-at-least-32-chars!!", path)
	require.NoError(t, err)
	return svc
}

func newTestConfig(production bool) *config.Config {
	env := "development"
	if production {
		env = "production"
	}
	return &config.Config{AppEnv: env}
}

// newTestEngine registers all auth routes on a new gin engine.
func newTestEngine(h *AuthHandler) *gin.Engine {
	r := gin.New()
	r.POST("/api/auth/register", h.Register)
	r.POST("/api/auth/login", h.Login)
	r.POST("/api/auth/logout", h.Logout)
	return r
}

func postJSON(r *gin.Engine, path string, body interface{}) *httptest.ResponseRecorder {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, path, bytes.NewBuffer(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// --- Register: validation tests (no DB required) ---

func TestRegister_NonSchoolEmail_Returns400(t *testing.T) {
	svc := newAuthServiceForTest(t)
	h := NewAuthHandler(nil, svc, newTestConfig(false))
	r := newTestEngine(h)

	w := postJSON(r, "/api/auth/register", map[string]string{
		"email":    "user@gmail.com",
		"password": "password123",
	})

	assert.Equal(t, http.StatusBadRequest, w.Code)
	var resp map[string]string
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.NotEmpty(t, resp["error"])
}

func TestRegister_ShortPassword_Returns400(t *testing.T) {
	svc := newAuthServiceForTest(t)
	h := NewAuthHandler(nil, svc, newTestConfig(false))
	r := newTestEngine(h)

	w := postJSON(r, "/api/auth/register", map[string]string{
		"email":    "student@hakodate-ct.ac.jp",
		"password": "short",
	})

	assert.Equal(t, http.StatusBadRequest, w.Code)
	var resp map[string]string
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.NotEmpty(t, resp["error"])
}

func TestRegister_SevenCharPassword_Returns400(t *testing.T) {
	svc := newAuthServiceForTest(t)
	h := NewAuthHandler(nil, svc, newTestConfig(false))
	r := newTestEngine(h)

	w := postJSON(r, "/api/auth/register", map[string]string{
		"email":    "student@hakodate-ct.ac.jp",
		"password": "1234567",
	})

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestRegister_EightCharPassword_Succeeds(t *testing.T) {
	svc := newAuthServiceForTest(t)
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return &mockRow{scanFn: func(dest ...any) error {
				*(dest[0].(*int32)) = 1
				*(dest[1].(*string)) = "student@hakodate-ct.ac.jp"
				*(dest[2].(*string)) = "$2a$12$fakehash"
				*(dest[3].(*bool)) = false
				return nil
			}}
		},
	}
	h := NewAuthHandler(repository.New(db), svc, newTestConfig(false))
	r := newTestEngine(h)

	w := postJSON(r, "/api/auth/register", map[string]string{
		"email":    "student@hakodate-ct.ac.jp",
		"password": "12345678",
	})

	assert.Equal(t, http.StatusCreated, w.Code)
}

func TestRegister_ValidCredentials_Returns201AndSetsCookie(t *testing.T) {
	svc := newAuthServiceForTest(t)
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return &mockRow{scanFn: func(dest ...any) error {
				*(dest[0].(*int32)) = 42
				*(dest[1].(*string)) = "student@hakodate-ct.ac.jp"
				*(dest[2].(*string)) = "$2a$12$fakehash"
				*(dest[3].(*bool)) = false
				return nil
			}}
		},
	}
	h := NewAuthHandler(repository.New(db), svc, newTestConfig(false))
	r := newTestEngine(h)

	w := postJSON(r, "/api/auth/register", map[string]string{
		"email":    "student@hakodate-ct.ac.jp",
		"password": "password123",
	})

	assert.Equal(t, http.StatusCreated, w.Code)
	var resp map[string]string
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "registered", resp["message"])

	var tokenCookie *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == "token" {
			tokenCookie = c
			break
		}
	}
	require.NotNil(t, tokenCookie, "token cookie should be set on successful register")
	assert.True(t, tokenCookie.HttpOnly, "token cookie should be HttpOnly")
	assert.NotEmpty(t, tokenCookie.Value)
}

func TestRegister_EmailIsLowercased(t *testing.T) {
	svc := newAuthServiceForTest(t)
	var capturedEmail string
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, _ string, args ...any) pgx.Row {
			// args[0] is the email passed to lower($1) in CreateUser
			if len(args) > 0 {
				if s, ok := args[0].(string); ok {
					capturedEmail = s
				}
			}
			return &mockRow{scanFn: func(dest ...any) error {
				*(dest[0].(*int32)) = 1
				*(dest[1].(*string)) = "student@hakodate-ct.ac.jp"
				*(dest[2].(*string)) = "$2a$12$fakehash"
				*(dest[3].(*bool)) = false
				return nil
			}}
		},
	}
	h := NewAuthHandler(repository.New(db), svc, newTestConfig(false))
	r := newTestEngine(h)

	// Submit mixed-case email
	postJSON(r, "/api/auth/register", map[string]string{
		"email":    "Student@HAKODATE-CT.AC.JP",
		"password": "password123",
	})

	assert.Equal(t, "student@hakodate-ct.ac.jp", capturedEmail,
		"email should be lowercased before being passed to CreateUser")
}

func TestRegister_InvalidJSON_Returns400(t *testing.T) {
	svc := newAuthServiceForTest(t)
	h := NewAuthHandler(nil, svc, newTestConfig(false))
	r := newTestEngine(h)

	req, _ := http.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewBufferString("not-json"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// --- Logout: no DB required ---

func TestLogout_Returns200WithMessage(t *testing.T) {
	svc := newAuthServiceForTest(t)
	h := NewAuthHandler(nil, svc, newTestConfig(false))
	r := newTestEngine(h)

	req, _ := http.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	var resp map[string]string
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "logged out", resp["message"])
}

func TestLogout_ClearsTokenCookie(t *testing.T) {
	svc := newAuthServiceForTest(t)
	h := NewAuthHandler(nil, svc, newTestConfig(false))
	r := newTestEngine(h)

	req, _ := http.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	cookies := w.Result().Cookies()
	var tokenCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == "token" {
			tokenCookie = c
			break
		}
	}
	require.NotNil(t, tokenCookie, "token cookie should be set on logout")
	assert.Equal(t, "", tokenCookie.Value)
	assert.Equal(t, -1, tokenCookie.MaxAge)
}

func TestLogout_DevMode_CookieIsNotSecure(t *testing.T) {
	svc := newAuthServiceForTest(t)
	h := NewAuthHandler(nil, svc, newTestConfig(false))
	r := newTestEngine(h)

	req, _ := http.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	for _, c := range w.Result().Cookies() {
		if c.Name == "token" {
			assert.False(t, c.Secure, "Secure flag should be false in development mode")
			return
		}
	}
	t.Fatal("token cookie not found in response")
}

func TestLogout_ProdMode_CookieIsSecure(t *testing.T) {
	svc := newAuthServiceForTest(t)
	h := NewAuthHandler(nil, svc, newTestConfig(true))
	r := newTestEngine(h)

	req, _ := http.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	for _, c := range w.Result().Cookies() {
		if c.Name == "token" {
			assert.True(t, c.Secure, "Secure flag should be true in production mode")
			return
		}
	}
	t.Fatal("token cookie not found in response")
}

// --- Login: validation tests (no DB required) ---

func TestLogin_InvalidJSON_Returns400(t *testing.T) {
	svc := newAuthServiceForTest(t)
	h := NewAuthHandler(nil, svc, newTestConfig(false))
	r := newTestEngine(h)

	req, _ := http.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString("bad-json"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// --- Login: DB-backed tests ---

func makeUserRow(email, password string, isAdmin bool) func(_ context.Context, _ string, _ ...any) pgx.Row {
	// Use low bcrypt cost so the test is fast.
	hash, _ := bcrypt.GenerateFromPassword([]byte(password), 4)
	return func(_ context.Context, _ string, _ ...any) pgx.Row {
		return &mockRow{scanFn: func(dest ...any) error {
			*(dest[0].(*int32)) = 1
			*(dest[1].(*string)) = email
			*(dest[2].(*string)) = string(hash)
			*(dest[3].(*bool)) = isAdmin
			return nil
		}}
	}
}

func TestLogin_CorrectCredentials_Returns200AndSetsCookie(t *testing.T) {
	svc := newAuthServiceForTest(t)
	db := &mockDbtx{queryRowFn: makeUserRow("student@hakodate-ct.ac.jp", "password123", false)}
	h := NewAuthHandler(repository.New(db), svc, newTestConfig(false))
	r := newTestEngine(h)

	w := postJSON(r, "/api/auth/login", map[string]string{
		"email":    "student@hakodate-ct.ac.jp",
		"password": "password123",
	})

	assert.Equal(t, http.StatusOK, w.Code)
	var resp map[string]string
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "logged in", resp["message"])

	var tokenCookie *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == "token" {
			tokenCookie = c
			break
		}
	}
	require.NotNil(t, tokenCookie, "token cookie should be set on successful login")
	assert.True(t, tokenCookie.HttpOnly)
	assert.NotEmpty(t, tokenCookie.Value)
}

func TestLogin_WrongPassword_Returns401(t *testing.T) {
	svc := newAuthServiceForTest(t)
	db := &mockDbtx{queryRowFn: makeUserRow("student@hakodate-ct.ac.jp", "correctpass", false)}
	h := NewAuthHandler(repository.New(db), svc, newTestConfig(false))
	r := newTestEngine(h)

	w := postJSON(r, "/api/auth/login", map[string]string{
		"email":    "student@hakodate-ct.ac.jp",
		"password": "wrongpass",
	})

	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestLogin_UnknownEmail_Returns401(t *testing.T) {
	svc := newAuthServiceForTest(t)
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return &mockRow{scanFn: func(dest ...any) error { return pgx.ErrNoRows }}
		},
	}
	h := NewAuthHandler(repository.New(db), svc, newTestConfig(false))
	r := newTestEngine(h)

	w := postJSON(r, "/api/auth/login", map[string]string{
		"email":    "nobody@hakodate-ct.ac.jp",
		"password": "anypassword",
	})

	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestLogin_EmailLowercasedBeforeQuery(t *testing.T) {
	svc := newAuthServiceForTest(t)
	var capturedEmailArg string
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, _ string, args ...any) pgx.Row {
			if len(args) > 0 {
				if s, ok := args[0].(string); ok {
					capturedEmailArg = s
				}
			}
			return &mockRow{scanFn: func(dest ...any) error { return pgx.ErrNoRows }}
		},
	}
	h := NewAuthHandler(repository.New(db), svc, newTestConfig(false))
	r := newTestEngine(h)

	postJSON(r, "/api/auth/login", map[string]string{
		"email":    "Student@HAKODATE-CT.AC.JP",
		"password": "anypassword",
	})

	assert.Equal(t, "student@hakodate-ct.ac.jp", capturedEmailArg,
		"email should be lowercased before being passed to GetUserByEmail")
}
