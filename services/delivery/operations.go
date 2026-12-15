package delivery

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/pharci/godnc/services/delivery/db/dbgen"
	"github.com/pharci/godnc/services/delivery/winnc"
)

var (
	ErrProgramModified = errors.New("program modified on machine")
	errProgram         = errors.New("fetch program")
	errDeployment      = errors.New("get deployment")
	errConnect         = errors.New("connect to machine")
	errDirectory       = errors.New("prepare directory")
	errRead            = errors.New("read working copy")
	errWrite           = errors.New("write program")
	errVerify          = errors.New("verify written file")
)

type deliveryResult struct {
	path, checksum string
	unchanged      bool
}

type workingFiles interface {
	GetFile(string) (string, error)
	CreateFile(string, []byte) error
	WriteFile(string, []byte) error
}

func (s *Server) deliverProgram(ctx context.Context, machine dbgen.Machine, req TransferRequest) (deliveryResult, error) {

	data, err := s.program.GetVersionContent(ctx, req.ProgramID, req.VersionNo)
	if err != nil {
		return deliveryResult{}, fmt.Errorf("%w: %w", errProgram, err)
	}

	deployment, err := s.queries.GetDeployment(ctx, dbgen.GetDeploymentParams{
		MachineID: machine.ID, ProgramID: req.ProgramID,
	})
	first := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !first {
		return deliveryResult{}, fmt.Errorf("%w: %w", errDeployment, err)
	}
	var code string
	if first {
		code, err = s.program.GetCode(ctx, req.ProgramID)
		if err != nil {
			return deliveryResult{}, fmt.Errorf("%w: get code: %w", errProgram, err)
		}
	}

	session, err := winnc.CreateSession(machine.Host, machine.Port)
	if err != nil {
		return deliveryResult{}, fmt.Errorf("%w: %w", errConnect, err)
	}
	defer session.Close()

	// Для повторной доставки используем путь, зарегистрированный на этом станке.
	if !first {
		return placeFile(ctx, session, deployment.RemotePath, data, &deployment)
	}
	root, err := session.RootDir()
	if err != nil {
		return deliveryResult{}, fmt.Errorf("%w: %w", errDirectory, err)
	}
	dir := root + "/GoDNC"
	if err := session.EnsureDir(dir); err != nil {
		return deliveryResult{}, fmt.Errorf("%w: %w", errDirectory, err)
	}
	return placeFile(ctx, session, dir+"/"+code+".nc", data, nil)
}

func placeFile(ctx context.Context, session workingFiles, remotePath string, data []byte, deployment *dbgen.Deployment) (deliveryResult, error) {
	result := deliveryResult{path: remotePath, checksum: fmt.Sprintf("%x", sha256.Sum256(data))}
	write := session.CreateFile
	if deployment != nil {
		existing, err := session.GetFile(remotePath)
		if err != nil {
			return deliveryResult{}, fmt.Errorf("%w: %w", errRead, err)
		}
		actualChecksum := fmt.Sprintf("%x", sha256.Sum256([]byte(existing)))
		if actualChecksum == result.checksum {
			result.unchanged = true
			return result, nil
		}
		if actualChecksum != deployment.Checksum {
			return deliveryResult{}, ErrProgramModified
		}
		write = session.WriteFile
	}

	if err := ctx.Err(); err != nil {
		return deliveryResult{}, err
	}
	if err := write(remotePath, data); err != nil {
		return deliveryResult{}, fmt.Errorf("%w: %w", errWrite, err)
	}
	actual, err := session.GetFile(remotePath)
	if err != nil {
		return deliveryResult{}, fmt.Errorf("%w: %w", errVerify, err)
	}
	if actual != string(data) {
		return deliveryResult{}, fmt.Errorf("%w: content mismatch", errVerify)
	}
	return result, nil
}
