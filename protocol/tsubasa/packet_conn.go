package tsubasa

import (
	"net"
	"os"
	"sync"
	"time"

	"github.com/AFK-in-RL/tsubasa/relay"
)

type datagramPacketConn struct {
	flow   relay.DatagramFlow
	remote net.Addr

	mu            sync.Mutex
	writeDeadline time.Time
}

type datagramAddr string

func (a datagramAddr) Network() string {
	return "udp"
}

func (a datagramAddr) String() string {
	return string(a)
}

func newDatagramPacketConn(flow relay.DatagramFlow, destination string) net.PacketConn {
	return &datagramPacketConn{
		flow:   flow,
		remote: datagramAddr(destination),
	}
}

func (c *datagramPacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	packet, err := c.flow.ReadDatagram()
	if err != nil {
		return 0, nil, err
	}

	return copy(p, packet), c.remote, nil
}

func (c *datagramPacketConn) WriteTo(p []byte, _ net.Addr) (int, error) {
	c.mu.Lock()
	deadline := c.writeDeadline
	c.mu.Unlock()

	if !deadline.IsZero() && time.Now().After(deadline) {
		return 0, os.ErrDeadlineExceeded
	}

	if err := c.flow.SendDatagram(p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *datagramPacketConn) Close() error {
	return c.flow.Close()
}

func (c *datagramPacketConn) LocalAddr() net.Addr {
	return &net.UDPAddr{}
}

func (c *datagramPacketConn) SetDeadline(t time.Time) error {
	if err := c.flow.SetReadDeadline(t); err != nil {
		return err
	}

	c.mu.Lock()
	c.writeDeadline = t
	c.mu.Unlock()
	return nil
}

func (c *datagramPacketConn) SetReadDeadline(t time.Time) error {
	return c.flow.SetReadDeadline(t)
}

func (c *datagramPacketConn) SetWriteDeadline(t time.Time) error {
	c.mu.Lock()
	c.writeDeadline = t
	c.mu.Unlock()
	return nil
}

var _ net.PacketConn = (*datagramPacketConn)(nil)
