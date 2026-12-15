package delivery

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pharci/godnc/services/delivery/db/dbgen"
	"github.com/pharci/godnc/services/delivery/winnc"
)

type listener struct {
	machine dbgen.Machine
	stop    context.CancelFunc
}

func (s *Server) ListenMachines(ctx context.Context) {
	active := make(map[int64]listener)
	defer func() {
		for _, l := range active {
			l.stop()
		}
	}()
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for ctx.Err() == nil {
		queryCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		machines, err := s.queries.ListEnabledMachines(queryCtx)
		cancel()
		if err != nil {
			log.Printf("refresh machine list: %v", err)
		} else {
			reconcileMachines(ctx, active, machines, s.watchMachine)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// Только этот цикл владеет списком подписок. Переименование станка не рвёт TCP.
func reconcileMachines(ctx context.Context, active map[int64]listener, machines []dbgen.Machine, watch func(context.Context, dbgen.Machine)) {
	wanted := make(map[int64]dbgen.Machine, len(machines))
	for _, m := range machines {
		wanted[m.ID] = m
	}
	for id, l := range active {
		m, exists := wanted[id]
		if !exists || m.Host != l.machine.Host || m.Port != l.machine.Port {
			l.stop()
			delete(active, id)
		}
	}
	for id, m := range wanted {
		if _, ok := active[id]; ok {
			continue
		}
		child, stop := context.WithCancel(ctx)
		active[id] = listener{machine: m, stop: stop}
		go watch(child, m)
	}
}

func (s *Server) watchMachine(ctx context.Context, m dbgen.Machine) {
	const delay = 2 * time.Second
	for ctx.Err() == nil {
		err := s.listenMachine(ctx, m)
		if ctx.Err() != nil {
			return
		}
		log.Printf("machine %d: %v; retry in %s", m.ID, err, delay)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func (s *Server) listenMachine(ctx context.Context, m dbgen.Machine) error {
	session, err := winnc.CreateSession(m.Host, m.Port)
	if err != nil {
		return err
	}
	defer session.Close()
	stop := context.AfterFunc(ctx, session.Close)
	defer stop()
	if err := session.AsyncConn.SetReadDeadline(time.Time{}); err != nil {
		return err
	}
	log.Printf("machine %d: listener connected", m.ID)

	// За время разрыва могло пропасть уведомление. Проверяем только известные пути.
	queryCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	paths, err := s.queries.ListMachinePaths(queryCtx, m.ID)
	cancel()
	if err != nil {
		return err
	}
	for _, path := range paths {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		s.processChange(ctx, m, path)
	}
	for {
		event, err := session.ReadFileEvent()
		if err != nil {
			return err
		}
		if event.Kind == winnc.FileChanged {
			s.processChange(ctx, m, event.Path)
		}
	}
}

var errImport = errors.New("import machine change")

func (s *Server) processChange(parent context.Context, m dbgen.Machine, path string) {
	// Перед повтором перечитываем файл и размещение. В ожидании станок свободен.
	for attempt := 0; parent.Err() == nil; attempt++ {
		ctx, cancel := context.WithTimeout(parent, 15*time.Second)
		err := s.handleFileChanged(ctx, m, path)
		cancel()
		if err == nil || parent.Err() != nil {
			return
		}
		log.Printf("machine %d, file %q: %v", m.ID, path, err)
		if !errors.Is(err, errImport) || attempt >= 3 {
			return
		}
		select {
		case <-parent.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (s *Server) handleFileChanged(
	ctx context.Context,
	machine dbgen.Machine,
	path string,
) error {
	unlock, err := s.lockMachine(ctx, machine.ID)
	if err != nil {
		return err
	}
	defer unlock()

	// Получаем текущее размещение программы
	deployment, err := s.queries.GetDeploymentByPath(
		ctx,
		dbgen.GetDeploymentByPathParams{
			MachineID:  machine.ID,
			RemotePath: path, Host: machine.Host, Port: machine.Port,
		},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find deployment: %w", err)
	}

	// Подключаемся к станку
	session, err := winnc.CreateSession(machine.Host, machine.Port)
	if err != nil {
		return fmt.Errorf("connect to machine: %w", err)
	}
	defer session.Close()

	// Получаем содержимое файла
	content, err := session.GetFile(path)
	if err != nil {
		return fmt.Errorf("read file: %w", err)
	}

	data := []byte(content)
	checksum := fmt.Sprintf("%x", sha256.Sum256(data))

	status := "deployed"
	if checksum != deployment.Checksum {
		status = "modified"
	}
	if status != deployment.Status {
		_, err = s.queries.UpdateDeploymentStatus(ctx, dbgen.UpdateDeploymentStatusParams{ID: deployment.ID, Status: status})
		if err != nil {
			return fmt.Errorf("update deployment status: %w", err)
		}
	}
	if status == "deployed" {
		return nil
	}
	// Повторный импорт безопасен, Program распознаёт дубли по хешу.
	if err := s.program.ImportChange(ctx, deployment.ProgramID, deployment.VersionNo, machine.ID, data); err != nil {
		return fmt.Errorf("%w: %w", errImport, err)
	}

	log.Printf(
		"machine %d: imported program %d based on version %d",
		machine.ID,
		deployment.ProgramID,
		deployment.VersionNo,
	)

	return nil
}
