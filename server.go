// --------------------------------------------------------------------------
// Gurux Ltd
//
// Copyright (c) Gurux Ltd.
//
// This file is part of Gurux Device Framework.
//
// Commit: $Format:%H$
// Date:   $Format:%cI$
//
// This software is available under either of the following licenses:
//
// 1. GNU General Public License, version 2 only (GPL-2.0-only).
//    See the LICENSE file included with this distribution.
//
// 2. A commercial license granted by Gurux Ltd under a separate written
//    agreement. Use under this option requires a valid commercial license
//    and is governed by the terms of that agreement.
//
// If you have not obtained a commercial license from Gurux Ltd,
// use of this software is governed by GPL-2.0-only.
//
// Commercial licensing: https://www.gurux.fi/
//
// SPDX-License-Identifier: GPL-2.0-only OR LicenseRef-Gurux-Commercial
// --------------------------------------------------------------------------

package gxnet

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Gurux/gxcommon-go/v2"
)

type peer struct {
	*socket
	address        string
	events         *gxcommon.SynchronousMediaBase
	child          *GXNet
	writes         chan struct{}
	sent, received atomic.Uint64
	idle           atomic.Int64
	admitted       atomic.Bool
}

type tcpServer struct {
	net.Listener
	owner   *GXNet
	mu      sync.Mutex
	clients map[string]*peer
	limit   int
	timeout time.Duration
	done    chan struct{}
}

func (g *GXNet) listen(ctx context.Context, network string) (gxcommon.Transport, error) {
	lc := net.ListenConfig{KeepAliveConfig: g.KeepAlive}
	if !g.KeepAlive.Enable {
		lc.KeepAlive = -1
	}
	addr := net.JoinHostPort(g.HostName, strconv.Itoa(g.Port))
	if g.Protocol == NetworkTypeUDP {
		c, err := lc.ListenPacket(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		s := &udpServer{UDPConn: c.(*net.UDPConn), timeout: g.timeout, owner: g, peers: make(map[netip.AddrPort]*gxcommon.SynchronousMediaBase)}
		g.udp.Store(s)
		return s, nil
	}
	l, err := lc.Listen(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	if g.TLS != nil {
		l = tls.NewListener(l, g.TLS.Clone())
	}
	s := &tcpServer{owner: g, Listener: l, clients: make(map[string]*peer), limit: g.MaxClientCount, timeout: g.timeout, done: make(chan struct{})}
	g.server.Store(s)

	return s, nil
}

// ActiveClients returns a sorted snapshot of connected TCP client addresses.
// Pass one address to SendContext to reply to that client.
func (g *GXNet) ActiveClients() []string {
	s := g.server.Load()
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	names := make([]string, 0, len(s.clients))
	for name, p := range s.clients {
		if p.admitted.Load() {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// ConcurrentWrites allows independently serialized writes to different clients.
func (s *tcpServer) ConcurrentWrites() bool { return true }

// ReadPacket runs the accept loop. Each peer owns its reader, callbacks and
// write gate. Closing the listener and sockets interrupts all pending I/O.
func (s *tcpServer) ReadPacket() ([]byte, error) {
	for {
		c, err := s.Accept()
		if err != nil {
			return nil, err
		}
		s.mu.Lock()
		select {
		case <-s.done:
			s.mu.Unlock()
			_ = c.Close()
			return nil, net.ErrClosed
		default:
		}
		if s.limit > 0 && len(s.clients) >= s.limit {
			s.mu.Unlock()
			_ = c.Close()
			continue
		}
		limit := s.owner.ReceiveLimit()
		events, _ := gxcommon.NewSynchronousMediaBase(min(4096, limit), limit)
		p := &peer{socket: &socket{Conn: c, timeout: s.timeout}, address: c.RemoteAddr().String(), events: events, writes: make(chan struct{}, 1)}
		p.idle.Store(int64(s.owner.ClientTimeout))
		s.clients[p.address] = p
		s.mu.Unlock()
		go s.readPeer(p)
	}
}

func (s *tcpServer) readPeer(p *peer) {
	defer func() {
		_ = p.Close()
		s.mu.Lock()
		active := s.clients[p.address] == p
		if active {
			delete(s.clients, p.address)
		}
		child := p.child
		s.mu.Unlock()
		if child != nil {
			_ = child.Close()
		}
		if cb := s.owner.OnClientDisconnected; active && p.admitted.Load() && cb != nil {
			cb(p.address)
		}
	}()
	if conn, ok := p.Conn.(*tls.Conn); ok {
		timeout := s.timeout
		if timeout <= 0 {
			timeout = 10 * time.Second
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		err := conn.HandshakeContext(ctx)
		cancel()
		if err != nil {
			return
		}
	}
	args := gxcommon.ConnectionEventArgs{Address: p.address, Accept: true}
	select {
	case <-s.done:
		return
	default:
	}
	if cb := s.owner.OnConnection; cb != nil {
		cb(&args)
	}
	if !args.Accept {
		return
	}
	if cb := s.owner.OnClientConnected; cb != nil && !cb(p.address) {
		return
	}
	p.admitted.Store(true)
	for {
		if err := p.refreshDeadline(); err != nil {
			return
		}
		b, err := p.ReadPacket()
		if len(b) > 0 {
			p.received.Add(uint64(len(b)))
			s.mu.Lock()
			var target *gxcommon.MediaBase
			if p.child != nil {
				target = &p.child.MediaBase
			}
			s.mu.Unlock()
			if e := s.owner.DeliverPeer(s, b, p.address, p.events, target); e != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func (p *peer) refreshDeadline() error {
	var deadline time.Time
	if d := time.Duration(p.idle.Load()); d > 0 {
		deadline = time.Now().Add(d)
	}
	return p.SetReadDeadline(deadline)
}

// ClientStats contains cumulative traffic for one active TCP session.
type ClientStats struct{ BytesSent, BytesReceived uint64 }

func (g *GXNet) lookup(address string) *peer {
	s := g.server.Load()
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.clients[address]
}

// ClientCounters returns false for a disconnected client.
func (g *GXNet) ClientCounters(address string) (ClientStats, bool) {
	p := g.lookup(address)
	if p == nil {
		return ClientStats{}, false
	}
	return ClientStats{p.sent.Load(), p.received.Load()}, true
}

// SetClientTimeout resets the client's idle read deadline. Zero disables it.
func (g *GXNet) SetClientTimeout(address string, d time.Duration) error {
	p := g.lookup(address)
	if p == nil || d < 0 {
		return gxcommon.ErrInvalidArgument
	}
	p.idle.Store(int64(d))
	return p.refreshDeadline()
}

func (s *tcpServer) WriteContext(ctx context.Context, b []byte, address string) (int, error) {
	s.mu.Lock()
	p := s.clients[address]
	s.mu.Unlock()
	if p == nil || !p.admitted.Load() {
		return 0, gxcommon.ErrInvalidArgument
	}
	select {
	case p.writes <- struct{}{}:
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-s.done:
		return 0, net.ErrClosed
	}
	defer func() { <-p.writes }()
	n, err := p.WriteContext(ctx, b, address)
	p.sent.Add(uint64(n))
	return n, err
}

func (s *tcpServer) Close() error {
	close(s.done)
	s.owner.server.CompareAndSwap(s, nil)
	err := s.Listener.Close()
	s.mu.Lock()
	clients := s.clients
	s.clients = make(map[string]*peer)
	s.mu.Unlock()
	for _, p := range clients {
		_ = p.Close()
		if p.child != nil {
			_ = p.child.Close()
		}
	}

	return err
}

// Attach binds a media instance to an accepted TCP peer. Repeated calls return
// the same instance. Closing the child disconnects the peer. The child cannot
// reconnect. Subsequent packets use its own callbacks and receive buffer.
func (g *GXNet) Attach(address string) (*GXNet, error) {
	s := g.server.Load()
	if s == nil || !g.IsOpen() {
		return nil, gxcommon.ErrConnectionClosed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.clients[address]
	if p == nil {
		return nil, gxcommon.ErrInvalidArgument
	}
	if p.child != nil {
		return p.child, nil
	}
	child := NewGXNet(NetworkTypeTCP, g.HostName, g.Port)
	child.attached = true
	_ = child.SetReceiveLimit(g.ReceiveLimit())
	child.KeepAlive = g.KeepAlive
	child.timeout = g.timeout
	err := child.OpenTransport(context.Background(), child, func(context.Context) (gxcommon.Transport, error) {
		return &attachedStream{parent: g, peer: p, done: make(chan struct{})}, nil
	})
	if err != nil {
		return nil, err
	}
	p.child = child
	return child, nil
}

// The listener owns the socket reader. Child writes share the parent's queue.
type attachedStream struct {
	parent *GXNet
	peer   *peer
	done   chan struct{}
}

func (a *attachedStream) ReadPacket() ([]byte, error) { <-a.done; return nil, net.ErrClosed }
func (a *attachedStream) WriteContext(ctx context.Context, b []byte, _ string) (int, error) {
	if err := a.parent.SendContext(ctx, b, a.peer.address); err != nil {
		return 0, err
	}
	return len(b), nil
}
func (a *attachedStream) Close() error {
	close(a.done)
	err := a.peer.Close()
	if errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

type udpServer struct {
	*net.UDPConn
	timeout  time.Duration
	buf      [65536]byte
	sender   netip.AddrPort
	owner    *GXNet
	peers    map[netip.AddrPort]*gxcommon.SynchronousMediaBase
	syncPeer netip.AddrPort
	mu       sync.Mutex
}

func (s *udpServer) Close() error {
	s.owner.udp.CompareAndSwap(s, nil)
	return s.UDPConn.Close()
}

func (s *udpServer) ReadPacket() ([]byte, error) {
	n, addr, err := s.ReadFromUDPAddrPort(s.buf[:])
	s.sender = addr
	return s.buf[:n], err
}

func (s *udpServer) PacketSource() (string, *gxcommon.SynchronousMediaBase) {
	if s.owner.IsSynchronous() {
		s.mu.Lock()
		if !s.syncPeer.IsValid() {
			s.syncPeer = s.sender
		}
		same := s.syncPeer == s.sender
		s.mu.Unlock()
		if same {
			return s.sender.String(), nil
		}
	}
	if s.owner.EOP() == nil {
		return s.sender.String(), &gxcommon.SynchronousMediaBase{}
	}
	b := s.peers[s.sender]
	if b == nil {
		// Bound incomplete UDP frames, including spoofed source addresses.
		if len(s.peers) >= 128 {
			for addr := range s.peers {
				delete(s.peers, addr)
				break
			}
		}
		limit := min(65536, s.owner.ReceiveLimit())
		b, _ = gxcommon.NewSynchronousMediaBase(min(512, limit), limit)
		s.peers[s.sender] = b
	}
	return s.sender.String(), b
}

// ResetSynchronousBuffer releases the UDP sender selected for this exchange.
func (g *GXNet) ResetSynchronousBuffer() {
	if s := g.udp.Load(); s != nil {
		s.mu.Lock()
		s.syncPeer = netip.AddrPort{}
		s.mu.Unlock()
	}
	g.MediaBase.ResetSynchronousBuffer()
}

func (s *udpServer) WriteContext(ctx context.Context, b []byte, address string) (int, error) {
	addr, err := netip.ParseAddrPort(address)
	if err != nil {
		return 0, err
	}
	return writeWithDeadline(ctx, s.UDPConn, s.timeout, func() (int, error) { return s.WriteToUDPAddrPort(b, addr) })
}
