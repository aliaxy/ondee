// Package discovery provides passive UDP LAN discovery on port 9092.
// It blocks on ReadFrom without timers, consuming 0.0% CPU when idle.
package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"runtime"
	"time"

	"github.com/aliaxy/ondee/server/internal/protocol"
)

const (
	maxPacketBytes = 512
	writeTimeout   = 2 * time.Second
)

// Server passively listens for ondee.discover UDP probes and replies with ondee.announce.
type Server struct {
	addr       string
	hostID     string
	fp         string
	tlsPort    int
	hostNameFn func() string
	logger     *slog.Logger
}

// NewServer creates a passive UDP discovery responder.
func NewServer(
	addr, hostID, fp string,
	tlsPort int,
	hostNameFn func() string,
	logger *slog.Logger,
) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{
		addr:       addr,
		hostID:     hostID,
		fp:         fp,
		tlsPort:    tlsPort,
		hostNameFn: hostNameFn,
		logger:     logger,
	}
}

// Listen binds the UDP socket and returns the PacketConn so callers can inspect the bound address.
func (s *Server) Listen(ctx context.Context) (net.PacketConn, error) {
	var lc net.ListenConfig
	pc, err := lc.ListenPacket(ctx, "udp4", s.addr)
	if err != nil {
		return nil, fmt.Errorf("listen udp %s: %w", s.addr, err)
	}
	return pc, nil
}

// Serve handles incoming discovery probes on pc until ctx is canceled.
func (s *Server) Serve(ctx context.Context, pc net.PacketConn) error {
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = pc.Close()
		case <-done:
		}
	}()
	defer close(done)

	buf := make([]byte, maxPacketBytes)
	for {
		n, remoteAddr, err := pc.ReadFrom(buf)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			s.logger.Warn("udp discovery read error", "err", err)
			continue
		}

		var probe protocol.DiscoverMessage
		if err := json.Unmarshal(buf[:n], &probe); err != nil {
			continue
		}
		if probe.Type != "ondee.discover" || probe.V != protocol.ProtocolVersion {
			continue
		}

		name := ""
		if s.hostNameFn != nil {
			name = s.hostNameFn()
		}
		reply := protocol.AnnounceMessage{
			Type:   "ondee.announce",
			V:      protocol.ProtocolVersion,
			HostID: s.hostID,
			Name:   name,
			OS:     runtime.GOOS,
			Port:   s.tlsPort,
			FP:     s.fp,
		}
		payload, err := json.Marshal(reply)
		if err != nil {
			continue
		}
		_ = pc.SetWriteDeadline(time.Now().Add(writeTimeout))
		if _, err := pc.WriteTo(payload, remoteAddr); err != nil && ctx.Err() == nil {
			s.logger.Debug("udp discovery write error", "remote", remoteAddr.String(), "err", err)
		}
	}
}
