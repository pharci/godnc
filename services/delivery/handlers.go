package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pharci/godnc/internal/helpers"
	"github.com/pharci/godnc/services/delivery/db/dbgen"
	"github.com/pharci/godnc/services/delivery/winnc"
	"github.com/pharci/godnc/services/program"
)

func readMachine(w http.ResponseWriter, r *http.Request) (dbgen.CreateMachineParams, bool) {
	var params dbgen.CreateMachineParams
	query := r.URL.Query()
	params.Name = strings.TrimSpace(query.Get("name"))
	params.Host = strings.TrimSpace(query.Get("host"))
	port, err := strconv.ParseUint(query.Get("port"), 10, 16)
	if params.Name == "" || params.Host == "" || err != nil || port == 0 {
		helpers.WriteError(w, http.StatusBadRequest, "Укажите название станка, адрес и номер порта от 1 до 65535.")
		return params, false
	}
	params.Port = int32(port)
	return params, true
}

func (s *Server) enabledMachine(w http.ResponseWriter, r *http.Request, id int64) (dbgen.Machine, bool) {
	machine, err := s.queries.GetMachineByID(r.Context(), id)
	switch {
	case err != nil:
		machineError(w, err, "get machine", "Не удалось загрузить данные станка.")
	case !machine.Enabled:
		helpers.WriteError(w, http.StatusConflict, "Станок отключён в настройках.")
	default:
		return machine, true
	}
	return machine, false
}

func (s *Server) machinesHandlers() {
	q := s.queries
	s.mux.HandleFunc("GET /delivery/machines", func(w http.ResponseWriter, r *http.Request) {
		machines, err := q.ListMachines(r.Context())
		if err != nil {
			helpers.InternalError(w, "list machines", "Не удалось загрузить список станков.", err)
			return
		}
		helpers.WriteJSON(w, http.StatusOK, machines)
	})
	s.mux.HandleFunc("GET /delivery/machines/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := helpers.ReadId(w, r)
		if !ok {
			return
		}
		machine, err := q.GetMachineByID(r.Context(), id)
		if err != nil {
			machineError(w, err, "get machine", "Не удалось загрузить данные станка.")
			return
		}
		helpers.WriteJSON(w, http.StatusOK, machine)
	})
	s.mux.HandleFunc("POST /delivery/machines", func(w http.ResponseWriter, r *http.Request) {
		params, ok := readMachine(w, r)
		if !ok {
			return
		}

		machine, err := q.CreateMachine(r.Context(), params)
		if err != nil {
			machineError(w, err, "create machine", "Не удалось добавить станок.")
			return
		}
		helpers.WriteJSON(w, http.StatusCreated, machine)
	})
	s.mux.HandleFunc("PATCH /delivery/machines/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := helpers.ReadId(w, r)
		if !ok {
			return
		}
		params, ok := readMachine(w, r)
		if !ok {
			return
		}

		machine, err := q.UpdateMachine(r.Context(), dbgen.UpdateMachineParams{ID: id, Name: params.Name, Host: params.Host, Port: params.Port})
		if err != nil {
			machineError(w, err, "update machine", "Не удалось сохранить настройки станка.")
			return
		}
		helpers.WriteJSON(w, http.StatusOK, machine)
	})
	s.mux.HandleFunc("DELETE /delivery/machines/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := helpers.ReadId(w, r)
		if !ok {
			return
		}
		machine, err := q.DeleteMachine(r.Context(), id)
		if err != nil {
			machineError(w, err, "delete machine", "Не удалось удалить станок.")
			return
		}
		helpers.WriteJSON(w, http.StatusOK, machine)
	})

	s.mux.HandleFunc("GET /delivery/machines/{id}/rootDir", func(w http.ResponseWriter, r *http.Request) {
		id, ok := helpers.ReadId(w, r)
		if !ok {
			return
		}

		machine, ok := s.enabledMachine(w, r, id)
		if !ok {
			return
		}

		session, err := winnc.CreateSession(machine.Host, machine.Port)
		if err != nil {
			log.Printf("connect to machine %d: %v", id, err)
			helpers.WriteError(w, http.StatusBadGateway, connectionMessage)
			return
		}
		defer session.Close()

		dir, err := session.RootDir()
		if err != nil {
			log.Printf("read root directory on machine %d: %v", id, err)
			helpers.WriteError(w, http.StatusBadGateway, "Не удалось получить корневую папку станка.")
			return
		}
		fmt.Fprintf(w, "Dir: %s\n", dir)
	})

}

type TransferRequest struct {
	ProgramID int64 `json:"program_id"`
	VersionNo int32 `json:"version_no"`
	MachineID int64 `json:"machine_id"`
}

func (s *Server) transfersHandlers() {
	q := s.queries
	s.mux.HandleFunc("POST /delivery/transfers", s.handleTransfer)
	s.mux.HandleFunc("GET /delivery/transfers", func(w http.ResponseWriter, r *http.Request) {
		transfers, err := q.ListTransfers(r.Context())
		if err != nil {
			helpers.InternalError(w, "list transfers", "Не удалось загрузить журнал передач.", err)
			return
		}

		helpers.WriteJSON(w, http.StatusOK, transfers)
	})

	s.mux.HandleFunc("GET /delivery/deployments", func(w http.ResponseWriter, r *http.Request) {
		deployments, err := q.ListDeployments(r.Context())
		if err != nil {
			helpers.InternalError(w, "list deployments", "Не удалось загрузить список размещений.", err)
			return
		}

		helpers.WriteJSON(w, http.StatusOK, deployments)
	})
}

func (s *Server) handleTransfer(w http.ResponseWriter, r *http.Request) {
	q := s.queries
	ctx := r.Context()
	var req TransferRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "Проверьте формат JSON и типы полей запроса на передачу.")
		return
	}

	if req.ProgramID <= 0 || req.VersionNo <= 0 || req.MachineID <= 0 {
		helpers.WriteError(w, http.StatusBadRequest, "Укажите идентификаторы программы и станка и номер версии. Все три числа должны быть больше нуля.")
		return
	}

	machine, ok := s.enabledMachine(w, r, req.MachineID)
	if !ok {
		return
	}
	unlock, err := s.lockMachine(ctx, machine.ID)
	if err != nil {
		helpers.WriteError(w, http.StatusRequestTimeout, "Ожидание доступа к станку прервано. Повторите передачу.")
		return
	}
	defer unlock()

	// Регистрация передачи
	transfer, err := q.CreateTransfer(ctx, dbgen.CreateTransferParams{
		MachineID: req.MachineID,
		ProgramID: req.ProgramID,
		VersionNo: req.VersionNo,
	})
	if err != nil {
		log.Printf("create transfer: %v", err)
		helpers.WriteError(w, http.StatusInternalServerError, "Не удалось зарегистрировать передачу. Отправка не началась.")
		return
	}

	// Доставка программы
	result, err := s.deliverProgram(ctx, machine, req)

	// Независимый контекст для сохранения результата
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	if err != nil {
		s.failTransfer(saveCtx, w, transfer.ID, err)
		return
	}
	completed, err := s.completeTransfer(saveCtx, transfer.ID, req, result)
	if err != nil {
		log.Printf("complete transfer %d: %v", transfer.ID, err)
		helpers.WriteError(w, http.StatusInternalServerError, "Программа доставлена, но результат не удалось сохранить. Проверьте журнал передач.")
		return
	}

	helpers.WriteJSON(w, http.StatusCreated, completed)
}

// Журнал и текущее размещение должны измениться вместе.
func (s *Server) completeTransfer(ctx context.Context, transferID int64, req TransferRequest, result deliveryResult) (dbgen.Transfer, error) {
	var completed dbgen.Transfer

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tq := s.queries.WithTx(tx)

		var err error

		completed, err = tq.CompleteTransfer(
			ctx,
			dbgen.CompleteTransferParams{
				ID:         transferID,
				RemotePath: result.path,
				Checksum:   result.checksum,
				Unchanged:  result.unchanged,
			},
		)
		if err != nil {
			return err
		}

		_, err = tq.UpsertDeployment(
			ctx,
			dbgen.UpsertDeploymentParams{
				MachineID:  req.MachineID,
				ProgramID:  req.ProgramID,
				VersionNo:  req.VersionNo,
				RemotePath: result.path,
				Checksum:   result.checksum,
			},
		)

		return err
	})

	return completed, err
}

func (s *Server) failTransfer(ctx context.Context, w http.ResponseWriter, transferID int64, err error) {
	log.Printf("transfer %d: %v", transferID, err)
	status, message := transferError(err)

	_, dbErr := s.queries.FailTransfer(ctx, dbgen.FailTransferParams{
		ID:           transferID,
		ErrorMessage: message,
	})
	if dbErr != nil {
		log.Printf("fail transfer %d: %v", transferID, dbErr)
	}

	helpers.WriteError(w, status, message)
}

func machineError(w http.ResponseWriter, err error, operation, message string) {
	var dbErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		helpers.WriteError(w, http.StatusNotFound, "Станок не найден.")
	case errors.As(err, &dbErr) && dbErr.Code == "23505":
		helpers.WriteError(w, http.StatusConflict, "Станок с таким адресом и портом уже зарегистрирован.")
	case errors.As(err, &dbErr) && dbErr.Code == "23503":
		helpers.WriteError(w, http.StatusConflict, "Нельзя удалить станок, для которого есть передачи или размещения.")
	default:
		helpers.InternalError(w, operation, message, err)
	}
}

const connectionMessage = "Не удалось подключиться к станку. Проверьте адрес, порт и доступность WinNC."

func transferError(err error) (int, string) {
	switch {
	case errors.Is(err, program.ErrNotFound):
		return http.StatusNotFound, program.VersionMissingMessage
	case errors.Is(err, program.ErrNotApproved):
		return http.StatusConflict, program.NotApprovedMessage
	case errors.Is(err, ErrProgramModified):
		return http.StatusConflict, "Файл изменён на станке. Чтобы сохранить правки, GoDNC отменил перезапись."
	case errors.Is(err, errProgram):
		return http.StatusBadGateway, "Не удалось получить данные программы из сервиса программ."
	case errors.Is(err, errDeployment):
		return http.StatusInternalServerError, "Не удалось проверить размещение программы."
	case errors.Is(err, errConnect):
		return http.StatusBadGateway, connectionMessage
	case errors.Is(err, errDirectory):
		return http.StatusBadGateway, "Не удалось открыть или создать папку GoDNC на станке."
	case errors.Is(err, errRead):
		return http.StatusBadGateway, "Не удалось прочитать рабочую копию. Проверьте, есть ли файл на станке."
	case errors.Is(err, errWrite):
		return http.StatusBadGateway, "Не удалось записать программу на станок. Проверьте доступность файла для записи."
	case errors.Is(err, errVerify):
		return http.StatusBadGateway, "Не удалось подтвердить содержимое файла после записи. Проверьте файл на станке."
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return http.StatusRequestTimeout, "Запрос на передачу прерван. Проверьте состояние файла на станке."
	default:
		return http.StatusBadGateway, "Не удалось доставить программу на станок."
	}
}
