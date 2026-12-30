package main

import (
	"context"
	"embed"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"turgunov-queue/internal/config"
	"turgunov-queue/internal/db"
	"turgunov-queue/internal/handlers"
	"turgunov-queue/internal/middleware"
	"turgunov-queue/internal/service"
	"turgunov-queue/internal/worker"
	"turgunov-queue/internal/ws"
)

//go:embed web/*
var files embed.FS

func main() {
	cfg := config.MustLoad()

	database, err := db.New(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db connection failed: %v", err)
	}
	defer database.Close()

	hub := ws.NewHub()
	go hub.Run()

	appCtx, appCancel := context.WithCancel(context.Background())
	defer appCancel()

	bus, err := ws.NewRedisBus(cfg.RedisURL, hub)
	if err != nil {
		log.Fatalf("redis connection failed: %v", err)
	}
	go bus.Run(appCtx)

	queueService := &service.QueueService{DB: database}
	handler := &handlers.Handler{Service: queueService, Hub: hub, Publisher: bus}

	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())

	router.GET("/", func(c *gin.Context) {
		page, _ := files.ReadFile("web/index.html")
		c.Data(200, "text/html; charset=utf-8", page)
	})
	router.StaticFS("/assets", http.FS(files))
	auth := middleware.AuthMiddleware(cfg.JWTSecret)
	requireMaster := middleware.RequireRole("master")
	requireAdmin := middleware.RequireRole("admin")

	handler.RegisterRoutes(router, auth, requireMaster, requireAdmin)

	workerCtx, workerCancel := context.WithCancel(appCtx)
	noShowWorker := &worker.NoShowWorker{
		Service:       queueService,
		Interval:      time.Duration(cfg.CallTimeoutIntervalSeconds) * time.Second,
		NoShowMinutes: cfg.NoShowMinutes,
		OnUpdated: func(branchID int64) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			queue, err := queueService.GetBranchQueue(ctx, branchID)
			if err != nil {
				log.Printf("queue update failed: %v", err)
				return
			}
			event := ws.Event{Type: "queue_updated", BranchID: branchID, Payload: map[string]interface{}{"queue": queue}}
			hub.Broadcast(event)
			_ = bus.Publish(ctx, event)
		},
	}
	go noShowWorker.Start(workerCtx)

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Printf("server listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server failed: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	workerCancel()
	appCancel()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("server shutdown error: %v", err)
	}
	_ = bus.Publish(ctx, ws.Event{Type: "server_shutdown", BranchID: 0, Payload: map[string]interface{}{"status": "shutdown"}})
}
