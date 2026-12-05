package httpapi

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"moy-business/internal/config"
	"moy-business/internal/domain/models"
	"moy-business/pkg/logger/sl"
)

func NewRouter(
	cfg *config.Config,
	log *slog.Logger,
	health *HealthHandler,
	authSvc AuthService,
	employeeSvc EmployeeService,
	contentSvc ContentService,
	fileSvc FileService,
) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)

	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(requestLogger(log))
	r.Use(cors(cfg.App.CORSAllowedOrigins))

	r.GET("/health", health.Health)

	auth := NewAuthHandler(authSvc)
	employees := NewEmployeeHandler(employeeSvc)
	content := NewContentHandler(contentSvc)
	files := NewFileHandler(fileSvc)

	v1 := r.Group("/api/v1")
	{
		v1.GET("/ping", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
		})

		v1.POST("/auth/login", auth.Login)
		v1.POST("/auth/invitation", auth.InvitationLogin)

		authorized := v1.Group("")
		authorized.Use(RequireAuth(authSvc))
		{
			authorized.GET("/auth/me", auth.Me)
			authorized.POST("/auth/logout", auth.Logout)
			authorized.GET("/files/:id", files.Get)
		}

		admin := v1.Group("")
		admin.Use(RequireAuth(authSvc), RequireRole(models.RoleAdmin))
		{
			admin.GET("/positions", employees.ListPositions)
			admin.GET("/admin/employees", employees.List)
			admin.POST("/admin/employees", employees.Create)

			admin.GET("/admin/modules", content.ListModules)
			admin.GET("/admin/modules/:id", content.GetModule)
			admin.POST("/admin/modules/:id/lessons", content.CreateLesson)
			admin.PATCH("/admin/modules/:id/lessons/order", content.ReorderLessons)
			admin.PATCH("/admin/lessons/:id", content.UpdateLesson)
			admin.DELETE("/admin/lessons/:id", content.DeleteLesson)
			admin.GET("/admin/modules/:id/quiz", content.GetQuiz)
			admin.PUT("/admin/modules/:id/quiz", content.SaveQuiz)
			admin.POST("/admin/files", files.Upload)
		}
	}

	return r
}

func requestLogger(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		traceID := sl.NewTraceID()
		ctx := sl.WithTraceID(c.Request.Context(), traceID)
		c.Request = c.Request.WithContext(ctx)

		c.Next()

		log.InfoContext(ctx, "http request",
			slog.String("method", c.Request.Method),
			slog.String("path", c.Request.URL.Path),
			slog.Int("status", c.Writer.Status()),
			slog.Duration("duration", time.Since(start)),
			slog.String("trace_id", traceID),
		)
	}
}

func cors(allowed string) gin.HandlerFunc {
	origins := make(map[string]struct{})

	for _, o := range strings.Split(allowed, ",") {
		o = strings.TrimSpace(o)
		if o != "" {
			origins[o] = struct{}{}
		}
	}

	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if _, ok := origins[origin]; ok {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Credentials", "true")
			c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
		}

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)

			return
		}

		c.Next()
	}
}
