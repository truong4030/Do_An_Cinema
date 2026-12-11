package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"worker-service/internal/container"
	"worker-service/internal/jobs/summarize"

	"github.com/joho/godotenv"
)

func init() {
	godotenv.Load(".env")
}

func main() {
	ctn := container.New()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	worker, err := summarize.NewWorker(ctn)
	if err != nil {
		log.Fatal("Failed to create summarization worker:", err)
	}

	if err = worker.Start(ctx); err != nil {
		log.Fatal("Failed to start summarization worker:", err)
	}

	log.Println("Summarization worker started...")

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	cancel()
	time.Sleep(2 * time.Second)
}
