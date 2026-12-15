package winnc

import (
	"encoding/binary"
	"fmt"
	"io"
	"unicode/utf16"
)

type FileEvent struct {
	Kind      uint32
	Path      string
	InfoType  int32
	Value     int32
	Timestamp uint32
}

const (
	ChangeUseCounter = 1
	ChangeType       = 2
	FileCreated      = 3
	DirCreated       = 4
	FileRemoved      = 5
	DirRemoved       = 6
	FileChanged      = 7
	DirChanged       = 8
)

func (s *Session) ReadEvent() ([]byte, error) {
	var size uint32

	if err := binary.Read(s.AsyncConn, binary.LittleEndian, &size); err != nil {
		return nil, err
	}
	if size < 5 || size > 64*1024 {
		return nil, fmt.Errorf("invalid event size: %d", size)
	}

	data := make([]byte, size-4)
	if _, err := io.ReadFull(s.AsyncConn, data); err != nil {
		return nil, err
	}
	return data, nil
}

func (s *Session) ReadFileEvent() (*FileEvent, error) {
	for {
		data, err := s.ReadEvent()
		if err != nil {
			return nil, err
		}

		// Пропускаем события, не относящиеся к файлам
		if len(data) < 23 || data[0] != 3 {
			continue
		}

		if binary.LittleEndian.Uint16(data[1:3]) != 1 {
			continue
		}

		pathLen := binary.LittleEndian.Uint32(data[3:7])

		if pathLen%2 != 0 || pathLen > uint32(len(data)-23) {
			return nil, fmt.Errorf("invalid file path length")
		}

		pathBytes := data[23 : 23+pathLen]
		chars := make([]uint16, len(pathBytes)/2)

		for i := range chars {
			chars[i] = binary.LittleEndian.Uint16(pathBytes[i*2:])
		}

		return &FileEvent{
			Kind:      binary.LittleEndian.Uint32(data[7:11]),
			InfoType:  int32(binary.LittleEndian.Uint32(data[11:15])),
			Value:     int32(binary.LittleEndian.Uint32(data[15:19])),
			Timestamp: binary.LittleEndian.Uint32(data[19:23]),
			Path:      string(utf16.Decode(chars)),
		}, nil
	}
}
