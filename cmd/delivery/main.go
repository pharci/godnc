package main

import (
	"context"
	"log"
	"time"

	"github.com/joho/godotenv"
	"github.com/pharci/godnc/internal/db"
	"github.com/pharci/godnc/services/delivery"
	deliveryDB "github.com/pharci/godnc/services/delivery/db"
	"github.com/pharci/godnc/services/program"
)

func main() {
	_ = godotenv.Load()
	cfg, err := delivery.LoadConfig()
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	err = db.InitSchema(ctx, pool, deliveryDB.SchemaSQL)
	if err != nil {
		log.Fatal(err)
	}

	program := program.NewClient(cfg.ProgramServiceURL)
	s := delivery.New(pool, program)
	// У слушателей отдельный контекст без таймаута инициализации БД.
	monitorCtx, stop := context.WithCancel(context.Background())
	defer stop()
	go s.ListenMachines(monitorCtx)
	s.Start(cfg.Addr)
}
