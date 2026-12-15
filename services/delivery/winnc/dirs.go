package winnc

import (
	"encoding/binary"
	"fmt"
	"unicode/utf16"
)

func (s *Session) RootDir() (string, error) {
	if err := Write(s.Conn, nil, 3, 1); err != nil {
		return "", err
	}
	reply, err := Read(s.Conn, 4)
	if err != nil {
		return "", err
	}
	raw := reply[4:]
	chars := make([]uint16, len(raw)/2)
	for i := range chars {
		chars[i] = binary.LittleEndian.Uint16(raw[i*2:])
	}
	return string(utf16.Decode(chars)), nil
}

func (s *Session) CreateDir(path string) error {
	if err := Write(s.Conn, makeBytes(path), 0x0203, 8); err != nil {
		return fmt.Errorf("send create directory request for %q: %w", path, err)
	}
	if _, err := Read(s.Conn, 0); err != nil {
		return fmt.Errorf("create directory %q: %w", path, err)
	}
	return nil
}

func (s *Session) DirInfo(path string) error {
	if err := Write(s.Conn, makeBytes(path), 0x0003, 5); err != nil {
		return err
	}
	_, err := Read(s.Conn, 0)
	return err
}

func (s *Session) EnsureDir(path string) error {
	err := s.CreateDir(path)
	if err == nil {
		return nil
	}
	if s.DirInfo(path) == nil {
		return nil
	}
	return err
}
