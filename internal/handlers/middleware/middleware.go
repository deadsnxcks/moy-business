package middleware

import (
	"context"
	"strings"

	"github.com/gin-gonic/gin"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
	"moy-business/internal/handlers/httpx"
)

const authContextKey = "auth_context"

type Authenticator interface {
	Authenticate(ctx context.Context, token string) (models.AuthContext, error)
}

func RequireAuth(svc Authenticator, scopes ...models.Scope) gin.HandlerFunc {
	return func(c *gin.Context) {
		authCtx, err := svc.Authenticate(c.Request.Context(), bearerToken(c))
		if err != nil {
			httpx.RespondError(c, err)
			c.Abort()

			return
		}

		if len(scopes) > 0 && !hasScope(authCtx.Scope, scopes) {
			httpx.RespondError(c, domain.ErrForbidden)
			c.Abort()

			return
		}

		c.Set(authContextKey, authCtx)
		c.Next()
	}
}

func RequireRole(role models.Role) gin.HandlerFunc {
	return func(c *gin.Context) {
		authCtx, ok := AuthContext(c)
		if !ok {
			httpx.RespondError(c, domain.ErrUnauthorized)
			c.Abort()

			return
		}

		if authCtx.User.Role != role {
			httpx.RespondError(c, domain.ErrForbidden)
			c.Abort()

			return
		}

		c.Next()
	}
}

func AuthContext(c *gin.Context) (models.AuthContext, bool) {
	value, ok := c.Get(authContextKey)
	if !ok {
		return models.AuthContext{}, false
	}

	authCtx, ok := value.(models.AuthContext)

	return authCtx, ok
}

func bearerToken(c *gin.Context) string {
	const prefix = "Bearer "

	header := c.GetHeader("Authorization")
	if !strings.HasPrefix(header, prefix) {
		return ""
	}

	return strings.TrimSpace(strings.TrimPrefix(header, prefix))
}

func hasScope(scope models.Scope, allowed []models.Scope) bool {
	for _, s := range allowed {
		if s == scope {
			return true
		}
	}

	return false
}
