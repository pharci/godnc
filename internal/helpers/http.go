package helpers

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
)

func ReadId(w http.ResponseWriter, r *http.Request) (int64, bool) {
	programID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || programID <= 0 {
		WriteError(w, http.StatusBadRequest, "Идентификатор должен быть целым числом больше нуля.")
		return 0, false
	}
	return programID, true
}

func ReadVersionPath(w http.ResponseWriter, r *http.Request) (int64, int32, bool) {
	programID, ok := ReadId(w, r)
	if !ok {
		return 0, 0, false
	}
	versionNo, err := strconv.ParseInt(r.PathValue("versionNo"), 10, 32)
	if err != nil || versionNo <= 0 {
		WriteError(w, http.StatusBadRequest, "Номер версии должен быть целым числом больше нуля.")
		return 0, 0, false
	}
	return programID, int32(versionNo), true
}

func WriteJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}

func WriteError(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, map[string]string{"error": message})
}

func InternalError(w http.ResponseWriter, operation, message string, err error) {
	log.Printf("%s: %v", operation, err)
	WriteError(w, http.StatusInternalServerError, message)
}

// Стандартные ответы ServeMux для неизвестного пути и метода тоже отдаём в JSON.
// Сам ServeMux формирует заголовок Allow для 405.
type routeError struct{ http.ResponseWriter }

func (w routeError) WriteHeader(status int) {
	message := "Такого адреса в API нет."
	if status == http.StatusMethodNotAllowed {
		message = "Этот метод HTTP не поддерживается для указанного адреса."
	}
	WriteError(w.ResponseWriter, status, message)
}
func (w routeError) Write(p []byte) (int, error) { return len(p), nil }

func API(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if handler, pattern := mux.Handler(r); pattern == "" {
			handler.ServeHTTP(routeError{w}, r)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
