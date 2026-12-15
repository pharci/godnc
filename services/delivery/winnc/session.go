package winnc

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
)

type Session struct {
	Conn      net.Conn
	AsyncConn net.Conn
}

func CreateSession(host string, port int32) (*Session, error) {
	s := &Session{}
	ready := false
	defer func() {
		if !ready {
			s.Close()
		}
	}()

	conn, err := connect(net.JoinHostPort(host, strconv.Itoa(int(port))))
	if err != nil {
		return nil, err
	}
	s.Conn = conn

	var response [2]uint32
	if err := binary.Read(conn, binary.LittleEndian, &response); err != nil {
		return nil, fmt.Errorf("read WinNC handshake: %w", err)
	}

	asyncConn, err := connect(net.JoinHostPort(host, strconv.FormatUint(uint64(response[1]), 10)))
	if err != nil {
		return nil, fmt.Errorf("connect to WinNC event stream: %w", err)
	}
	s.AsyncConn = asyncConn

	var udpPort uint32
	if err := binary.Read(conn, binary.LittleEndian, &udpPort); err != nil {
		return nil, fmt.Errorf("read UDP port: %w", err)
	}

	buffer := make([]byte, 512)
	_, err = io.ReadFull(conn, buffer)
	if err != nil {
		return nil, err
	}

	var eventLen uint32
	if err := binary.Read(asyncConn, binary.LittleEndian, &eventLen); err != nil {
		return nil, fmt.Errorf("read event header: %w", err)
	}
	if eventLen < 4 || eventLen > 64*1024 {
		return nil, fmt.Errorf("invalid initial event size: %d", eventLen)
	}
	eventBuffer := make([]byte, eventLen-4)
	_, err = io.ReadFull(asyncConn, eventBuffer)
	if err != nil {
		return nil, err
	}
	ready = true
	return s, nil
}

func (s *Session) Close() {
	if s.Conn != nil {
		s.Conn.Close()
	}
	if s.AsyncConn != nil {
		s.AsyncConn.Close()
	}
}
