package winnc

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"log"
)

func (s *Session) GetFile(path string) (string, error) {
	pathBytes := makeBytes(path)
	if err := Write(s.Conn, pathBytes, 0x0203, 18); err != nil {
		return "", err
	}

	reply, err := Read(s.Conn, 8)
	if err != nil {
		return "", err
	}
	handle := binary.LittleEndian.Uint32(reply[0:4])
	size := binary.LittleEndian.Uint32(reply[4:8])

	if err := Write(s.Conn, makeFileBody(pathBytes, handle, size), 0x0003, 19); err != nil {
		return "", err
	}

	reply, err = readReply(s.Conn, 4, (1<<20)+12)
	if err != nil {
		return "", err
	}

	count := binary.LittleEndian.Uint32(reply[:4])
	data := reply[4:]
	if uint32(len(data)) != count || count != size {
		return "", fmt.Errorf("incomplete read: got %d of %d bytes", len(data), size)
	}

	if err := Write(s.Conn, makeBody(pathBytes, handle), 0x0203, 20); err != nil {
		return "", err
	}
	reply, err = Read(s.Conn, 0)
	if err != nil {
		return "", err
	}

	log.Printf("read %d bytes, SHA-256: %x", count, sha256.Sum256(data))
	return string(data), nil
}

func (s *Session) RemoveFile(path string) error {
	if err := Write(s.Conn, makeBytes(path), 0x0203, 11); err != nil {
		return err
	}
	_, err := Read(s.Conn, 0)
	return err
}

func (s *Session) CreateFile(path string, data []byte) error {
	if err := Write(s.Conn, makeBytes(path), 0x0203, 10); err != nil {
		return fmt.Errorf("create file: %w", err)
	}
	if _, err := Read(s.Conn, 0); err != nil {
		return fmt.Errorf("create file: %w", err)
	}
	return s.WriteFile(path, data)
}

// WriteFile записывает содержимое уже существующего файла без удаления.
func (s *Session) WriteFile(path string, data []byte) error {
	pathBytes := makeBytes(path)
	if err := Write(s.Conn, makeBody(pathBytes, uint32(len(data))), 0x0203, 15); err != nil {
		return err
	}
	reply, err := Read(s.Conn, 4)
	if err != nil {
		return fmt.Errorf("open file for writing: %w", err)
	}
	handle := binary.LittleEndian.Uint32(reply[:4])

	if err := Write(s.Conn, makeFileBlock(pathBytes, handle, data), 0x0103, 16); err != nil {
		return err
	}
	reply, err = Read(s.Conn, 4)
	if err != nil {
		return err
	}
	if binary.LittleEndian.Uint32(reply[:4]) != uint32(len(data)) {
		return fmt.Errorf("incomplete write")
	}

	if err := Write(s.Conn, makeBody(pathBytes, handle), 0x0203, 17); err != nil {
		return err
	}
	if _, err := Read(s.Conn, 0); err != nil {
		return err
	}

	log.Printf("write complete, SHA-256: %x", sha256.Sum256(data))
	return nil
}
