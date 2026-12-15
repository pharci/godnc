package main

import (
	"context"
	"log"
	"time"

	"github.com/joho/godotenv"
	"github.com/pharci/godnc/internal/db"
	"github.com/pharci/godnc/services/program"
	programDB "github.com/pharci/godnc/services/program/db"
)

func main() {
	_ = godotenv.Load()
	cfg, err := program.LoadConfig()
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
	err = db.InitSchema(ctx, pool, programDB.SchemaSQL)
	if err != nil {
		log.Fatal(err)
	}

	s := program.New(pool, cfg.StoragePath)
	s.Start(cfg.Addr)
}
