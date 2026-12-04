package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"livepolling/backend/internal/config"
	"livepolling/backend/internal/db"
	"livepolling/backend/internal/handlers"
	"livepolling/backend/internal/redisx"
	"livepolling/backend/internal/routes"
)

func main() {
	cfg := config.Load()

	rootCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	mongoClient, err := db.Connect(rootCtx, cfg.MongoURI)
	if err != nil {
		log.Fatalf("mongo connect: %v", err)
	}
	defer func() {
		disconnectCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = mongoClient.Disconnect(disconnectCtx)
	}()
	database := db.New(cfg.MongoDB, mongoClient)

	indexCtx, cancel := context.WithTimeout(rootCtx, 30*time.Second)
	defer cancel()
	if err := database.EnsureIndexes(indexCtx); err != nil {
		log.Fatalf("ensure indexes: %v", err)
	}

	rdb, err := redisx.New(cfg.RedisURL)
	if err != nil {
		log.Fatalf("redis connect: %v", err)
	}
	defer rdb.Close()

	h := &handlers.Handlers{DB: database, RDB: rdb, Cfg: cfg}
	router := routes.Setup(h, cfg, rdb)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("listening on :%s (mongo=%s db=%s)", cfg.Port, cfg.MongoURI, cfg.MongoDB)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	<-rootCtx.Done() // wait for SIGINT/SIGTERM
	log.Println("shutting down...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}
