package winnc

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"unicode/utf16"
)

func makeBytes(str string) []byte {
	pathUnits := utf16.Encode([]rune(str))      // Кодируем путь
	pathBytes := make([]byte, len(pathUnits)*2) // Создаем пустой массив байтов под размер закодированного пути
	for i, c := range pathUnits {               // срезами заполняем массив
		binary.LittleEndian.PutUint16(pathBytes[i*2:i*2+2], c)
	}
	return pathBytes
}

func makeFileBody(pathBytes []byte, handle, size uint32) []byte {
	body := make([]byte, 16+len(pathBytes))
	binary.LittleEndian.PutUint32(body[0:4], handle)
	binary.LittleEndian.PutUint32(body[4:8], 0)
	binary.LittleEndian.PutUint32(body[8:12], size)
	binary.LittleEndian.PutUint32(body[12:16], uint32(len(pathBytes)))
	copy(body[16:], pathBytes)
	return body
}

func makeFileBlock(pathBytes []byte, handle uint32, data []byte) []byte {
	body := make([]byte, 16+len(pathBytes)+len(data))
	binary.LittleEndian.PutUint32(body[0:4], handle)
	binary.LittleEndian.PutUint32(body[4:8], 0) // смещение первого блока
	binary.LittleEndian.PutUint32(body[8:12], uint32(len(data)))
	binary.LittleEndian.PutUint32(body[12:16], uint32(len(pathBytes)+len(data)))
	copy(body[16:], pathBytes)
	copy(body[16+len(pathBytes):], data)
	return body
}

func makeBody(pathBytes []byte, value uint32) []byte {
	body := make([]byte, 8+len(pathBytes))
	binary.LittleEndian.PutUint32(body[0:4], value)
	binary.LittleEndian.PutUint32(body[4:8], uint32(len(pathBytes)))
	copy(body[8:], pathBytes)
	return body
}

func Write(conn net.Conn, body []byte, requestType, op uint16) error {
	request := make([]byte, 14+len(body))
	binary.LittleEndian.PutUint32(request[0:4], uint32(len(request)))
	binary.LittleEndian.PutUint16(request[4:6], requestType)
	binary.LittleEndian.PutUint16(request[8:10], op)
	binary.LittleEndian.PutUint32(request[10:14], uint32(len(body)))
	copy(request[14:], body)
	var checksum uint16
	for _, b := range request {
		checksum += uint16(b)
	}
	binary.LittleEndian.PutUint16(request[6:8], checksum)
	if _, err := conn.Write(request); err != nil {
		return err
	}
	return nil
}

func Read(conn net.Conn, minBodyLen int) ([]byte, error) {
	return readReply(conn, minBodyLen, 64*1024)
}

func readReply(conn net.Conn, minBodyLen int, maxSize uint32) ([]byte, error) {
	var header [2]uint32
	if err := binary.Read(conn, binary.LittleEndian, &header); err != nil {
		return []byte{}, err
	}
	if header[0] < 8 || header[0] > maxSize {
		return []byte{}, fmt.Errorf("invalid WinNC reply size: %d", header[0])
	}
	reply := make([]byte, header[0]-8)
	if _, err := io.ReadFull(conn, reply); err != nil {
		return []byte{}, err
	}
	if header[1] != 0 {
		return nil, fmt.Errorf("WinNC status %d (reply size: %d bytes)", header[1], len(reply))
	}
	if len(reply) < minBodyLen {
		return nil, fmt.Errorf("short WinNC reply: got %d bytes, need at least %d", len(reply), minBodyLen)
	}
	return reply, nil
}
