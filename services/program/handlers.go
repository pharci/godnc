package program

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pharci/godnc/internal/helpers"
	"github.com/pharci/godnc/services/program/db/dbgen"
)

func (s *Server) programsHandlers() {
	q := s.queries
	s.mux.HandleFunc("GET /programs", func(w http.ResponseWriter, r *http.Request) {
		programs, err := q.ListPrograms(r.Context())
		if err != nil {
			helpers.InternalError(w, "list programs", "Не удалось загрузить список программ.", err)
			return
		}
		helpers.WriteJSON(w, http.StatusOK, programs)
	})
	s.mux.HandleFunc("GET /programs/{id}", func(w http.ResponseWriter, r *http.Request) {
		programID, ok := helpers.ReadId(w, r)
		if !ok {
			return
		}
		programs, err := q.GetProgramByID(r.Context(), programID)
		if err != nil {
			programLookupError(w, err)
			return
		}
		helpers.WriteJSON(w, http.StatusOK, programs)
	})
	s.mux.HandleFunc("POST /programs", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimSpace(r.URL.Query().Get("name"))
		if name == "" {
			helpers.WriteError(w, http.StatusBadRequest, "Укажите название программы.")
			return
		}
		code, ok := readCode(w, r)
		if !ok {
			return
		}
		program, err := q.CreateProgram(r.Context(), dbgen.CreateProgramParams{Name: name, CustomCode: code})
		if err != nil {
			programError(w, err)
			return
		}
		helpers.WriteJSON(w, http.StatusCreated, program)
	})
	s.mux.HandleFunc("PATCH /programs/{id}", func(w http.ResponseWriter, r *http.Request) {
		programID, ok := helpers.ReadId(w, r)
		if !ok {
			return
		}
		name := strings.TrimSpace(r.URL.Query().Get("name"))
		if r.URL.Query().Has("code") {
			helpers.WriteError(w, http.StatusBadRequest, "Код программы можно задать только при создании.")
			return
		}
		if name == "" {
			helpers.WriteError(w, http.StatusBadRequest, "Укажите название программы.")
			return
		}
		updated, err := q.UpdateProgram(r.Context(), dbgen.UpdateProgramParams{ID: programID, Name: name})
		if err != nil {
			programError(w, err)
			return
		}
		helpers.WriteJSON(w, http.StatusOK, updated)
	})
	s.mux.HandleFunc("DELETE /programs/{id}", func(w http.ResponseWriter, r *http.Request) {
		programID, ok := helpers.ReadId(w, r)
		if !ok {
			return
		}

		programs, err := q.DeleteProgram(r.Context(), programID)
		if errors.Is(err, pgx.ErrNoRows) {
			if _, lookupErr := q.GetProgramByID(r.Context(), programID); lookupErr != nil {
				programLookupError(w, lookupErr)
			} else {
				helpers.WriteError(w, http.StatusConflict, "Нельзя удалить программу, у которой есть версии.")
			}
			return
		}
		if err != nil {
			helpers.InternalError(w, "delete program", "Не удалось удалить программу.", err)
			return
		}
		helpers.WriteJSON(w, http.StatusOK, programs)
	})
}

func (s *Server) versionsHandlers() {
	q := s.queries
	s.mux.HandleFunc("GET /programs/{id}/versions", func(w http.ResponseWriter, r *http.Request) {
		programID, ok := helpers.ReadId(w, r)
		if !ok {
			return
		}
		program, err := q.GetProgramByID(r.Context(), programID)
		if err != nil {
			programLookupError(w, err)
			return
		}
		versions, err := q.ListProgramVersions(r.Context(), program.ID)
		if err != nil {
			helpers.InternalError(w, "list versions", "Не удалось загрузить список версий.", err)
			return
		}
		helpers.WriteJSON(w, http.StatusOK, versions)
	})

	s.mux.HandleFunc("POST /programs/{id}/versions", s.uploadVersion(nil))
	s.mux.HandleFunc("POST /internal/programs/{id}/versions/{versionNo}/changes/{machineID}", func(w http.ResponseWriter, r *http.Request) {
		_, base, ok := helpers.ReadVersionPath(w, r)
		if !ok {
			return
		}
		machineID, err := strconv.ParseInt(r.PathValue("machineID"), 10, 64)
		if err != nil || machineID <= 0 {
			helpers.WriteError(w, http.StatusBadRequest, "Укажите положительный целочисленный идентификатор станка.")
			return
		}
		s.uploadVersion(&changeSource{machineID: machineID, baseVersion: base})(w, r)
	})

	s.mux.HandleFunc("GET /programs/{id}/versions/{versionNo}", func(w http.ResponseWriter, r *http.Request) {
		programID, versionNo, ok := helpers.ReadVersionPath(w, r)
		if !ok {
			return
		}
		version, err := q.GetProgramVersion(r.Context(), dbgen.GetProgramVersionParams{ProgramID: programID, VersionNo: versionNo})
		if err != nil {
			versionLookupError(w, err)
			return
		}
		helpers.WriteJSON(w, http.StatusOK, version)
	})

	content := func(approvedOnly bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			programID, versionNo, ok := helpers.ReadVersionPath(w, r)
			if !ok {
				return
			}

			version, err := q.GetProgramVersion(r.Context(), dbgen.GetProgramVersionParams{ProgramID: programID, VersionNo: versionNo})
			if err != nil {
				versionLookupError(w, err)
				return
			}

			if approvedOnly && version.Status != "approved" {
				helpers.WriteError(w, http.StatusConflict, NotApprovedMessage)
				return
			}
			path := filepath.Join(s.storagePath, filepath.FromSlash(version.StorageKey))

			data, err := os.ReadFile(path)
			if err != nil {
				helpers.InternalError(w, "read version file", "Не удалось прочитать файл версии в хранилище.", err)
				return
			}

			w.Header().Set("Content-Type", "application/octet-stream")
			w.Write(data)
		}
	}
	s.mux.HandleFunc("GET /programs/{id}/versions/{versionNo}/content", content(false))
	s.mux.HandleFunc("GET /internal/programs/{id}/versions/{versionNo}/content", content(true))

	s.mux.HandleFunc("POST /programs/{id}/versions/{versionNo}/check", func(w http.ResponseWriter, r *http.Request) {
		programID, versionNo, ok := helpers.ReadVersionPath(w, r)
		if !ok {
			return
		}
		version, err := q.CheckProgramVersion(r.Context(), dbgen.CheckProgramVersionParams{ProgramID: programID, VersionNo: versionNo})
		if err != nil {
			s.transitionError(w, r, programID, versionNo, err, "Проверить можно только черновик.")
			return
		}
		helpers.WriteJSON(w, http.StatusOK, version)
	})

	s.mux.HandleFunc("POST /programs/{id}/versions/{versionNo}/approve", func(w http.ResponseWriter, r *http.Request) {
		programID, versionNo, ok := helpers.ReadVersionPath(w, r)
		if !ok {
			return
		}
		version, err := q.ApproveProgramVersion(r.Context(), dbgen.ApproveProgramVersionParams{ProgramID: programID, VersionNo: versionNo})
		if err != nil {
			s.transitionError(w, r, programID, versionNo, err, "Допустить к производству можно только проверенную версию.")
			return
		}
		helpers.WriteJSON(w, http.StatusOK, version)
	})
}

func (s *Server) uploadVersion(source *changeSource) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		programID, ok := helpers.ReadId(w, r)
		if !ok {
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			helpers.WriteError(w, http.StatusRequestEntityTooLarge, "Размер файла превышает 1 МиБ.")
			return
		}
		if err != nil || len(data) == 0 {
			helpers.WriteError(w, http.StatusBadRequest, "Не удалось прочитать файл. Выберите непустой файл программы.")
			return
		}
		version, created, err := s.createVersion(r.Context(), programID, data, source)
		if errors.Is(err, pgx.ErrNoRows) {
			helpers.WriteError(w, http.StatusNotFound, "Программа не найдена.")
			return
		}
		if err != nil {
			var dbErr *pgconn.PgError
			if source != nil && errors.As(err, &dbErr) && dbErr.Code == "23503" {
				helpers.WriteError(w, http.StatusNotFound, "Исходная версия программы не найдена.")
				return
			}
			helpers.InternalError(w, "create version", "Не удалось сохранить новую версию программы.", err)
			return
		}
		status := http.StatusCreated
		if !created {
			status = http.StatusOK
		}
		helpers.WriteJSON(w, status, version)
	}
}

const NotApprovedMessage = "Отправить на станок можно только версию, допущенную к производству."
const VersionMissingMessage = "Версия программы не найдена."

func programLookupError(w http.ResponseWriter, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		helpers.WriteError(w, http.StatusNotFound, "Программа не найдена.")
		return
	}
	helpers.InternalError(w, "get program", "Не удалось загрузить программу.", err)
}

func versionLookupError(w http.ResponseWriter, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		helpers.WriteError(w, http.StatusNotFound, VersionMissingMessage)
		return
	}
	helpers.InternalError(w, "get version", "Не удалось загрузить версию программы.", err)
}

// UPDATE с условием по статусу не различает отсутствующую версию и неверный статус.
func (s *Server) transitionError(w http.ResponseWriter, r *http.Request, id int64, no int32, err error, conflict string) {
	if !errors.Is(err, pgx.ErrNoRows) {
		helpers.InternalError(w, "update version status", "Не удалось изменить статус версии.", err)
		return
	}
	if _, err := s.queries.GetProgramVersion(r.Context(), dbgen.GetProgramVersionParams{ProgramID: id, VersionNo: no}); err != nil {
		versionLookupError(w, err)
		return
	}
	helpers.WriteError(w, http.StatusConflict, conflict)
}
