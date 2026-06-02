package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"

	"report-share/internal/config"
	"report-share/internal/middleware"
	"report-share/internal/repository"
	"report-share/internal/service"
)

// AuthHandler handles authentication-related HTTP requests.
type AuthHandler struct {
	queries *repository.Queries
	authSvc *service.AuthService
	cfg     *config.Config
}

// NewAuthHandler creates a new AuthHandler.
func NewAuthHandler(q *repository.Queries, authSvc *service.AuthService, cfg *config.Config) *AuthHandler {
	return &AuthHandler{
		queries: q,
		authSvc: authSvc,
		cfg:     cfg,
	}
}

type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// setTokenCookie sets the JWT token as an HTTP-only cookie on the response.
func (h *AuthHandler) setTokenCookie(c *gin.Context, token string) {
	sameSite := http.SameSiteLaxMode
	if h.cfg.IsProduction() {
		sameSite = http.SameSiteStrictMode
	}

	c.SetSameSite(sameSite)
	c.SetCookie(
		"token",
		token,
		int(config.JWTExpiration.Seconds()),
		"/",
		"",
		h.cfg.CookieSecure(),
		true, // HttpOnly
	)
}

// Register handles POST /api/auth/register.
func (h *AuthHandler) Register(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	req.Email = strings.ToLower(req.Email)

	if !h.authSvc.IsSchoolEmail(req.Email) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "email must be a school email address"})
		return
	}

	if len(req.Password) < 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "password must be at least 8 characters"})
		return
	}

	hashedPassword, err := h.authSvc.HashPassword(req.Password)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	user, err := h.queries.CreateUser(c.Request.Context(), repository.CreateUserParams{
		Lower:    req.Email,
		Password: hashedPassword,
		IsAdmin:  false,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			c.JSON(http.StatusConflict, gin.H{"error": "email already registered"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	token, err := h.authSvc.GenerateToken(user.ID, user.IsAdmin)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	h.setTokenCookie(c, token)
	c.JSON(http.StatusCreated, gin.H{"message": "registered"})
}

// Login handles POST /api/auth/login.
func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	req.Email = strings.ToLower(req.Email)

	user, err := h.queries.GetUserByEmail(c.Request.Context(), req.Email)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid email or password"})
		return
	}

	if !h.authSvc.CheckPassword(user.Password, req.Password) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid email or password"})
		return
	}

	token, err := h.authSvc.GenerateToken(user.ID, user.IsAdmin)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	h.setTokenCookie(c, token)
	c.JSON(http.StatusOK, gin.H{"message": "logged in"})
}

// Me handles GET /api/auth/me and returns the current user's ID and admin flag.
func (h *AuthHandler) Me(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	isAdmin := middleware.GetCurrentUserIsAdmin(c)
	c.JSON(http.StatusOK, gin.H{"id": userID, "is_admin": isAdmin})
}

// Logout handles POST /api/auth/logout.
func (h *AuthHandler) Logout(c *gin.Context) {
	sameSite := http.SameSiteLaxMode
	if h.cfg.IsProduction() {
		sameSite = http.SameSiteStrictMode
	}

	c.SetSameSite(sameSite)
	c.SetCookie(
		"token",
		"",
		-1,
		"/",
		"",
		h.cfg.CookieSecure(),
		true, // HttpOnly
	)
	c.JSON(http.StatusOK, gin.H{"message": "logged out"})
}
