package program

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jackc/pgx/v5"
	"github.com/pharci/godnc/services/program/db/dbgen"
)

type changeSource struct {
	machineID   int64
	baseVersion int32
}

// Блокировка строки программы сериализует выдачу номеров для всех экземпляров Program.
func (s *Server) createVersion(ctx context.Context, programID int64, data []byte, source *changeSource) (dbgen.ProgramVersion, bool, error) {
	var v dbgen.ProgramVersion
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return v, false, err
	}
	defer tx.Rollback(context.Background())
	q := s.queries.WithTx(tx)
	if _, err = q.LockProgram(ctx, programID); err != nil {
		return v, false, err
	}
	var key dbgen.FindMachineImportParams
	if source != nil {
		key = dbgen.FindMachineImportParams{ProgramID: programID, BaseVersionNo: source.baseVersion, MachineID: source.machineID, Checksum: fmt.Sprintf("%x", sha256.Sum256(data))}
		v, err = q.FindMachineImport(ctx, key)
		if err == nil {
			return v, false, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return v, false, err
		}
	}
	no, err := q.GetNextVersionNo(ctx, programID)
	if err != nil {
		return v, false, err
	}
	dir := fmt.Sprintf("%d", programID)
	storageKey, err := s.storeVersion(dir, no, data)
	if err != nil {
		return v, false, err
	}
	v, err = q.CreateVersion(ctx, dbgen.CreateVersionParams{ProgramID: programID, VersionNo: no, StorageKey: storageKey})
	if err == nil && source != nil {
		err = q.SaveMachineImport(ctx, dbgen.SaveMachineImportParams{ProgramID: key.ProgramID, BaseVersionNo: key.BaseVersionNo, MachineID: key.MachineID, Checksum: key.Checksum, VersionID: v.ID})
	}
	if err != nil {
		_ = os.Remove(filepath.Join(s.storagePath, filepath.FromSlash(storageKey)))
		return v, false, err
	}
	// При сетевой ошибке COMMIT мог пройти. Нельзя удалять файл вслепую.
	if err = tx.Commit(ctx); err != nil {
		return v, false, err
	}
	return v, true, nil
}

func (s *Server) storeVersion(dir string, no int32, data []byte) (string, error) {
	folder := filepath.Join(s.storagePath, dir)
	if err := os.MkdirAll(folder, 0755); err != nil {
		return "", err
	}
	file, err := os.OpenFile(filepath.Join(folder, fmt.Sprintf("%d.nc", no)), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if errors.Is(err, os.ErrExist) {
		// В томе мог остаться файл от старой базы или прерванной загрузки.
		file, err = os.CreateTemp(folder, fmt.Sprintf("%d-*.nc", no))
	}
	if err != nil {
		return "", err
	}
	_, writeErr := file.Write(data)
	if err = errors.Join(writeErr, file.Close()); err != nil {
		_ = os.Remove(file.Name())
		return "", err
	}
	return dir + "/" + filepath.Base(file.Name()), nil
}
