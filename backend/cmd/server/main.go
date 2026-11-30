package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"bolobhai/internal/adapter"
	"bolobhai/internal/domain"
	"bolobhai/internal/handler"
	"bolobhai/internal/repository"
	"bolobhai/internal/service"

	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load(".env", "../.env")

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	var repo domain.Repository
	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dsn != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		pgRepo, err := repository.NewPostgresRepo(ctx, dsn)
		cancel()
		if err != nil {
			log.Printf("WARN: PostgreSQL connection failed (%v), falling back to memory store", err)
			repo = repository.NewMemoryRepo()
		} else {
			defer pgRepo.Close()
			repo = pgRepo
		}
	} else {
		repo = repository.NewMemoryRepo()
	}

	transcriber := adapter.NewSarvamTranscriber()
	parser := adapter.NewHybridIntentParser()
	speaker := adapter.NewSarvamSpeaker()
	planner := service.NewDeterministicPlanner()
	billing := service.NewBillingService(repo)
	engine := service.NewDialogueEngine(repo, billing, transcriber, parser, planner)
	srv := handler.NewServer(repo, billing, engine, speaker)

	log.Printf("BoloBhai backend listening on :%s (db=%s, groq_configured=%v, sarvam_configured=%v)",
		port, repo.BackendKind(), parser.IsConfigured(), speaker.IsConfigured())
	if err := http.ListenAndServe(":"+port, srv.Routes()); err != nil {
		log.Fatal(err)
	}
}
