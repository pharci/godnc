package gateway

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"

	"github.com/pharci/godnc/internal/helpers"
	"github.com/pharci/godnc/web"
)

type Server struct {
	mux *http.ServeMux
}

func New(programURL, deliveryURL string) (*Server, error) {
	s := &Server{
		mux: http.NewServeMux(),
	}

	// Точные пути оставляют неизвестные адреса и ошибки методов за API.
	panel := http.FileServerFS(web.Files)
	for _, path := range []string{"/{$}", "/index.html", "/app.js", "/styles.css"} {
		s.mux.Handle("GET "+path, panel)
	}

	s.mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("OK"))
	})

	programTarget, err := url.Parse(programURL)
	if err != nil {
		return nil, err
	}

	deliveryTarget, err := url.Parse(deliveryURL)
	if err != nil {
		return nil, err
	}

	programProxy := httputil.NewSingleHostReverseProxy(programTarget)
	deliveryProxy := httputil.NewSingleHostReverseProxy(deliveryTarget)

	for _, proxy := range []*httputil.ReverseProxy{programProxy, deliveryProxy} {
		proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("proxy %s %s: %v", r.Method, r.URL.Path, err)
			helpers.WriteError(w, http.StatusBadGateway, "Сервис временно недоступен. Повторите запрос позже.")
		}
	}
	s.mux.Handle("/programs", programProxy)
	s.mux.Handle("/programs/", programProxy)

	s.mux.Handle("/delivery", deliveryProxy)
	s.mux.Handle("/delivery/", deliveryProxy)
	return s, nil
}

func (s *Server) handler() http.Handler {
	protection := http.NewCrossOriginProtection()
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		helpers.WriteError(w, http.StatusForbidden, "Запрос с другого сайта запрещён.")
	}))
	return protection.Handler(helpers.API(s.mux))
}

func (s *Server) Start(address string) {
	log.Println("Starting Gateway")
	if err := http.ListenAndServe(address, s.handler()); err != nil {
		log.Fatal(err)
	}
}
