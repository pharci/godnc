package program

import (
	"log"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pharci/godnc/internal/helpers"
	"github.com/pharci/godnc/services/program/db/dbgen"
)

type Server struct {
	storagePath string
	pool        *pgxpool.Pool
	mux         *http.ServeMux
	queries     *dbgen.Queries
}

func New(pool *pgxpool.Pool, storagePath string) *Server {
	s := &Server{
		storagePath: storagePath,
		pool:        pool,
		mux:         http.NewServeMux(),
		queries:     dbgen.New(pool),
	}

	s.programsHandlers()
	s.versionsHandlers()

	s.mux.HandleFunc("GET /programs/health", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("OK"))
	})
	return s
}

func (s *Server) Start(address string) {
	log.Println("Starting Program Service")
	if err := http.ListenAndServe(address, helpers.API(s.mux)); err != nil {
		log.Fatal(err)
	}
}
