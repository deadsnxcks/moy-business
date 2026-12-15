package router

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"moy-business/internal/config"
	"moy-business/internal/domain/models"
	adminhandler "moy-business/internal/handler/admin"
	authhandler "moy-business/internal/handler/auth"
	buddyhandler "moy-business/internal/handler/buddy"
	contenthandler "moy-business/internal/handler/content"
	employeehandler "moy-business/internal/handler/employee"
	filehandler "moy-business/internal/handler/file"
	"moy-business/internal/handler/health"
	learninghandler "moy-business/internal/handler/learning"
	"moy-business/internal/handler/middleware"
	onboardinghandler "moy-business/internal/handler/onboarding"
	quizhandler "moy-business/internal/handler/quiz"
	adminsvc "moy-business/internal/service/admin"
	authsvc "moy-business/internal/service/auth"
	buddysvc "moy-business/internal/service/buddy"
	contentsvc "moy-business/internal/service/content"
	employeesvc "moy-business/internal/service/employee"
	filesvc "moy-business/internal/service/file"
	learningsvc "moy-business/internal/service/learning"
	quizsvc "moy-business/internal/service/quiz"
	"moy-business/pkg/logger/sl"
)

func New(
	cfg *config.Config,
	log *slog.Logger,
	pinger health.Pinger,
	authSvc *authsvc.Service,
	employeeSvc *employeesvc.Service,
	contentSvc *contentsvc.Service,
	fileSvc *filesvc.Service,
	learningSvc *learningsvc.Service,
	quizSvc *quizsvc.Service,
	adminSvc *adminsvc.Service,
	buddySvc *buddysvc.Service,
) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)

	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(requestLogger(log))
	r.Use(cors(cfg.App.CORSAllowedOrigins))

	healthHandler := health.New(pinger)
	authHandler := authhandler.New(authSvc)
	employeeHandler := employeehandler.New(employeeSvc)
	contentHandler := contenthandler.New(contentSvc)
	fileHandler := filehandler.New(fileSvc)
	learningHandler := learninghandler.New(learningSvc)
	onboardingHandler := onboardinghandler.New(learningSvc)
	quizHandler := quizhandler.New(quizSvc)
	adminHandler := adminhandler.New(adminSvc)
	buddyHandler := buddyhandler.New(buddySvc)

	r.GET("/health", healthHandler.Health)

	v1 := r.Group("/api/v1")
	{
		v1.GET("/ping", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
		})

		v1.POST("/auth/login", authHandler.Login)
		v1.POST("/auth/invitation", authHandler.InvitationLogin)

		authorized := v1.Group("")
		authorized.Use(middleware.RequireAuth(authSvc))
		{
			authorized.GET("/auth/me", authHandler.Me)
			authorized.POST("/auth/logout", authHandler.Logout)
			authorized.GET("/files/:id", fileHandler.Get)
		}

		employee := v1.Group("")
		employee.Use(middleware.RequireAuth(authSvc), middleware.RequireRole(models.RoleEmployee))
		{
			employee.GET("/learning/route", learningHandler.Route)
			employee.GET("/learning/progress", learningHandler.Progress)
			employee.GET("/learning/lessons/:id", learningHandler.Lesson)
			employee.POST("/learning/lessons/:id/complete", learningHandler.Complete)
			employee.POST("/learning/lessons/:id/acknowledge", learningHandler.Acknowledge)
			employee.GET("/contacts", learningHandler.Contacts)
			employee.GET("/learning/decisions", learningHandler.Decisions)
			employee.GET("/buddy/messages", buddyHandler.Messages)
			employee.POST("/buddy/messages", buddyHandler.Chat)
			employee.GET("/onboarding/access", onboardingHandler.Access)
			employee.POST("/onboarding/credentials", onboardingHandler.Credentials)

			employee.POST("/quizzes/:id/attempts", quizHandler.Start)
			employee.POST("/attempts/:id/answers", quizHandler.Answer)
			employee.POST("/attempts/:id/complete", quizHandler.Complete)
			employee.GET("/attempts/:id/result", quizHandler.Result)
		}

		admin := v1.Group("")
		admin.Use(middleware.RequireAuth(authSvc), middleware.RequireRole(models.RoleAdmin))
		{
			admin.GET("/positions", employeeHandler.ListPositions)
			admin.GET("/admin/employees", employeeHandler.List)
			admin.POST("/admin/employees", employeeHandler.Create)
			admin.POST("/admin/employees/:id/invitation", employeeHandler.ReissueInvitation)
			admin.GET("/admin/employees/:id", adminHandler.Employee)
			admin.GET("/admin/employees/:id/attempts", adminHandler.Attempts)
			admin.POST("/admin/employees/:id/decisions", adminHandler.Decide)
			admin.DELETE("/admin/employees/:id", adminHandler.Delete)

			admin.GET("/admin/modules", contentHandler.ListModules)
			admin.POST("/admin/modules", contentHandler.CreateModule)
			admin.PATCH("/admin/modules/order", contentHandler.ReorderModules)
			admin.PATCH("/admin/modules/:id", contentHandler.UpdateModule)
			admin.DELETE("/admin/modules/:id", contentHandler.DeleteModule)
			admin.GET("/admin/modules/:id", contentHandler.GetModule)
			admin.POST("/admin/modules/:id/lessons", contentHandler.CreateLesson)
			admin.PATCH("/admin/modules/:id/lessons/order", contentHandler.ReorderLessons)
			admin.PATCH("/admin/lessons/:id", contentHandler.UpdateLesson)
			admin.DELETE("/admin/lessons/:id", contentHandler.DeleteLesson)
			admin.GET("/admin/modules/:id/quiz", contentHandler.GetQuiz)
			admin.PUT("/admin/modules/:id/quiz", contentHandler.SaveQuiz)
			admin.POST("/admin/files", fileHandler.Upload)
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
