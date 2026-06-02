package middleware

import (
	"report-share/internal/service"

	"github.com/gin-gonic/gin"
)

// AuthRequired returns a Gin middleware that validates the JWT stored in the
// HTTP-only "token" cookie. On success it sets "user_id" (int32) and
// "is_admin" (bool) into the Gin context and calls c.Next(). On failure it
// aborts with HTTP 401.
func AuthRequired(authSvc *service.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenString, err := c.Cookie("token")
		if err != nil {
			c.AbortWithStatusJSON(401, gin.H{"error": "unauthorized"})
			return
		}

		claims, err := authSvc.ValidateToken(tokenString)
		if err != nil {
			c.AbortWithStatusJSON(401, gin.H{"error": "unauthorized"})
			return
		}

		c.Set("user_id", claims.UserID)
		c.Set("is_admin", claims.IsAdmin)
		c.Next()
	}
}

// GetCurrentUserID returns the authenticated user's ID from the Gin context.
// It returns 0 if the value is not present or has an unexpected type.
func GetCurrentUserID(c *gin.Context) int32 {
	val, exists := c.Get("user_id")
	if !exists {
		return 0
	}
	id, ok := val.(int32)
	if !ok {
		return 0
	}
	return id
}

// GetCurrentUserIsAdmin returns the authenticated user's admin flag from the
// Gin context. It returns false if the value is not present or has an
// unexpected type.
func GetCurrentUserIsAdmin(c *gin.Context) bool {
	val, exists := c.Get("is_admin")
	if !exists {
		return false
	}
	isAdmin, ok := val.(bool)
	if !ok {
		return false
	}
	return isAdmin
}
