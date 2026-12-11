package server

import (
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/rodanr/tictactoe-go/internal/protocol"
)

const closeWriteReadGrace = 2 * time.Second

type connection struct {
	id           uint64
	name         string
	nc           net.Conn
	r            *protocol.Reader
	log          *slog.Logger
	writeTimeout time.Duration
	wmu          sync.Mutex
	closeOnce    sync.Once
}

func (c *connection) send(m protocol.Message) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()

	if c.writeTimeout > 0 {
		_ = c.nc.SetWriteDeadline(time.Now().Add(c.writeTimeout))
	}
	if err := protocol.Write(c.nc, m); err != nil {
		c.close()
		return err
	}
	return nil
}

func (c *connection) sendError(code protocol.Code, msg string) error {
	return c.send(protocol.Message{
		Type:  protocol.TypeError,
		Code:  code,
		Error: msg,
	})
}

func (c *connection) close() {
	c.closeOnce.Do(func() { _ = c.nc.Close() })
}

// Half-close so the client can finish reading the final message before EOF.
func (c *connection) closeWrite() {
	c.wmu.Lock()
	defer c.wmu.Unlock()

	if cw, ok := c.nc.(interface{ CloseWrite() error }); ok && cw.CloseWrite() == nil {
		_ = c.nc.SetReadDeadline(time.Now().Add(closeWriteReadGrace))
		return
	}
	c.close()
}
