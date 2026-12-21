package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

const defaultSecret = "ideaops-development-secret"

func main() {
	_ = godotenv.Load(".env")
	if mode := os.Getenv("GIN_MODE"); mode != "" {
		gin.SetMode(mode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}
	dbPath := envOr("IDEAOPS_DB", "data/ideaops.db")
	uploadDir := envOr("IDEAOPS_UPLOAD_DIR", "data/uploads")
	if err := ensureUploadDir(uploadDir); err != nil {
		log.Fatal(err)
	}
	db, err := openStore(dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	server := &Server{
		db:          db,
		secret:      []byte(envOr("IDEAOPS_JWT_SECRET", defaultSecret)),
		uploadDir:   uploadDir,
		webhookSeen: map[string]time.Time{},
		loginGuard:  newLoginGuard(),
	}
	if os.Getenv("IDEAOPS_JWT_SECRET") == "" {
		log.Printf("警告：未设置 IDEAOPS_JWT_SECRET，正在使用内置开发密钥；生产环境请务必配置独立密钥")
	}
	if err := server.migrate(); err != nil {
		log.Fatal(err)
	}
	server.startDocumentScheduler()

	router := gin.New()
	router.Use(gin.Recovery())
	wrap := func(handler http.HandlerFunc) gin.HandlerFunc { return gin.WrapH(handler) }
	router.GET("/api/health", wrap(server.health))
	router.POST("/api/auth/login", wrap(server.login))
	router.GET("/api/auth/captcha", wrap(server.serveCaptcha))
	router.POST("/api/auth/register", wrap(server.register))
	router.POST("/api/auth/password", wrap(server.withAuth(server.changePassword)))
	router.GET("/api/bootstrap", wrap(server.withAuth(server.bootstrap)))
	router.Any("/api/projects", wrap(server.withAuth(server.projectRoute)))
	router.Any("/api/projects/*path", wrap(server.withAuth(server.projectRoute)))
	router.Any("/api/teams", wrap(server.withAuth(server.teamRoute)))
	router.Any("/api/teams/*path", wrap(server.withAuth(server.teamRoute)))
	router.POST("/api/notifications/read", wrap(server.withAuth(server.markNotificationsRead)))
	router.GET("/api/acceptance", wrap(server.withAuth(server.acceptanceWorkbench)))
	router.POST("/api/uploads", wrap(server.withAuth(server.upload)))
	router.PUT("/api/settings/webhook", wrap(server.withAdmin(server.updateWebhook)))
	router.POST("/api/settings/webhook/test", wrap(server.withAdmin(server.testWebhook)))
	router.PUT("/api/settings/workspace", wrap(server.withAdmin(server.updateWorkspace)))
	router.PUT("/api/settings/ai", wrap(server.withAdmin(server.updateAISettings)))
	router.POST("/api/settings/ai/test", wrap(server.withAdmin(server.testAISettings)))
	router.POST("/api/settings/ai/models", wrap(server.withAdmin(server.listAISettingsModels)))
	router.GET("/api/admin/users", wrap(server.withAdmin(server.listUsers)))
	router.POST("/api/admin/users", wrap(server.withAdmin(server.createUser)))
	router.PATCH("/api/admin/users/*path", wrap(server.withAdmin(server.updateUser)))
	router.DELETE("/api/admin/users/*path", wrap(server.withAdmin(server.deleteUser)))
	router.GET("/api/admin/logs", wrap(server.withAdmin(server.listLogs)))
	router.POST("/api/admin/jobs/documents", wrap(server.withAdmin(server.runDocumentJobs)))
	router.Any("/uploads/*path", wrap(http.StripPrefix("/uploads/", http.FileServer(http.Dir(uploadDir))).ServeHTTP))
	router.NoRoute(gin.WrapH(staticHandler()))

	handler := cors(router)
	httpServer := &http.Server{Addr: ":" + envOr("PORT", "8080"), Handler: handler, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 190 * time.Second}
	go func() {
		log.Printf("IdeaOps listening on http://localhost%s", httpServer.Addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	stop, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	<-stop.Done()
	ctx, shutdown := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdown()
	_ = httpServer.Shutdown(ctx)
}

func cors(next http.Handler) http.Handler {
	origin := envOr("CORS_ORIGIN", "*")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
