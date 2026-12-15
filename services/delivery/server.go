package delivery

import (
	"context"
	"log"
	"net/http"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pharci/godnc/internal/helpers"
	"github.com/pharci/godnc/services/delivery/db/dbgen"
	"github.com/pharci/godnc/services/program"
)

type Server struct {
	mux          *http.ServeMux
	pool         *pgxpool.Pool
	queries      *dbgen.Queries
	program      *program.Client
	machineLocks sync.Map
}

// Событие собственной записи должно проверяться после фиксации размещения.
func (s *Server) lockMachine(ctx context.Context, id int64) (func(), error) {
	value, _ := s.machineLocks.LoadOrStore(id, make(chan struct{}, 1))
	lock := value.(chan struct{})
	select {
	case lock <- struct{}{}:
		return func() { <-lock }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func New(pool *pgxpool.Pool, program *program.Client) *Server {
	s := &Server{
		mux:     http.NewServeMux(),
		pool:    pool,
		queries: dbgen.New(pool),
		program: program,
	}

	s.machinesHandlers()
	s.transfersHandlers()

	s.mux.HandleFunc("GET /delivery/health", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("OK"))
	})
	return s
}

func (s *Server) Start(address string) {
	log.Println("Starting Delivery Server")
	if err := http.ListenAndServe(address, helpers.API(s.mux)); err != nil {
		log.Fatal(err)
	}
}
