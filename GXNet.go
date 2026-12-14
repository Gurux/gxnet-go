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
	"bytes"
	"context"
	"crypto/tls"
	"encoding/xml"
	"errors"

	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"

	"sync/atomic"
	"time"

	"github.com/Gurux/gxcommon-go/v2"
)

// GXNet implements gxcommon.Media over TCP or UDP sockets.
//
// Configure connection settings (host, port, protocol, timeouts), then call
// Open. Data can be sent with Send and received either asynchronously via
// callbacks or synchronously via Receive.
type GXNet struct {
	// Protocol selects TCP or UDP transport.
	Protocol NetworkType
	// Server selects listening mode. Configure it before Open.
	Server bool
	// MaxClientCount limits concurrent TCP clients. Zero allows any count.
	MaxClientCount int
	// KeepAlive controls TCP probes for outgoing and accepted connections.
	KeepAlive net.KeepAliveConfig
	// TLS enables TCP encryption. Supply server certificates for listening mode.
	// Clients verify the configured host using Go's standard trust policy.
	TLS *tls.Config
	// ClientTimeout bounds idle reads on each accepted TCP connection.
	ClientTimeout time.Duration
	// OnConnection can reject an accepted peer before application reads begin.
	OnConnection func(*gxcommon.ConnectionEventArgs)
	server       atomic.Pointer[tcpServer]
	udp          atomic.Pointer[udpServer]
	attached     bool
	// OnClientConnected may reject a new TCP peer by returning false.
	// Configure callbacks before opening the server.
	OnClientConnected func(address string) bool
	// OnClientDisconnected runs after a peer leaves an active listener.
	OnClientDisconnected func(address string)
	// HostName is the remote DNS name or IP address.
	HostName string
	// Port is the remote TCP/UDP port number.
	Port int

	// Connection timeout in milliseconds.
	timeout time.Duration

	// UseIPv6 enables IPv6 sockets. The default is false (IPv4).
	UseIPv6 bool

	gxcommon.MediaBase
}

// NewGXNet returns a GXNet initialized with the given protocol, host, and port.
//
// The default timeout is 10 seconds.
//
// Example:
//
//	media := NewGXNet(NetworkTypeTCP, "localhost", 1000)
//	if err := media.Open(); err != nil {
//		// handle open error
//	}
//	defer media.Close()
func NewGXNet(protocol NetworkType, hostName string, port int) *GXNet {
	g := &GXNet{Protocol: protocol, HostName: hostName, Port: port,
		timeout: 10 * time.Second, KeepAlive: net.KeepAliveConfig{Enable: true, Idle: 60 * time.Second, Interval: 10 * time.Second, Count: 3}}
	return g
}

// String returns the endpoint in "host:port" format.
func (g *GXNet) String() string {
	return net.JoinHostPort(g.HostName, strconv.Itoa(g.Port))
}

// Name returns the endpoint in "host:port" format.
func (g *GXNet) Name() string {
	return net.JoinHostPort(g.HostName, strconv.Itoa(g.Port))
}

// Copy copies configurable connection settings to another media instance.
//
// The target must be *GXNet.
func (g *GXNet) Copy(target gxcommon.Media) error {
	switch dst := target.(type) {
	case *GXNet:
		dst.timeout = g.timeout
		dst.KeepAlive = g.KeepAlive
		dst.ClientTimeout = g.ClientTimeout
		dst.TLS = g.TLS
		dst.Protocol = g.Protocol
		dst.Server = g.Server
		dst.MaxClientCount = g.MaxClientCount
		dst.HostName = g.HostName
		dst.Port = g.Port
		_ = dst.SetTrace(g.Trace())
		dst.SetEOP(g.EOP())
		dst.SetConfigurableSettings(g.ConfigurableSettings())
		dst.UseIPv6 = g.UseIPv6
	default:
		return fmt.Errorf("copy: target is %T; want *GXNet", target)
	}
	return nil
}

// MediaType returns the media type identifier used by Gurux.
func (g *GXNet) MediaType() string {
	return "Net"
}

func xmlEscape(s string) string {
	var buf bytes.Buffer
	if err := xml.EscapeText(&buf, []byte(s)); err != nil {
		return s
	}
	return buf.String()
}

// Settings serializes current connection settings into XML fragments.
func (g *GXNet) Settings() string {
	var b strings.Builder
	if g.HostName != "" {
		fmt.Fprintf(&b, "<IP>%s</IP>\n", xmlEscape(g.HostName))
	}
	if g.Port != 0 {
		fmt.Fprintf(&b, "<Port>%v</Port>\n", g.Port)
	}
	v := g.settings()
	fmt.Fprintf(&b, "<Protocol>%d</Protocol>\n", v.Protocol)
	fmt.Fprintf(&b, "<Server>%d</Server>\n<IPv6>%d</IPv6>\n", boolInt(v.Server), boolInt(v.UseIPv6))
	fmt.Fprintf(&b, "<MaxClientCount>%d</MaxClientCount>\n<WaitTime>%d</WaitTime>\n", v.MaxClientCount, v.WaitTime)
	fmt.Fprintf(&b, "<EnableTcpKeepAlive>%t</EnableTcpKeepAlive>\n", v.EnableTCPKeepAlive)
	fmt.Fprintf(&b, "<TcpKeepAliveIdleSeconds>%d</TcpKeepAliveIdleSeconds>\n", v.TCPKeepAliveIdleSeconds)
	fmt.Fprintf(&b, "<TcpKeepAliveIntervalSeconds>%d</TcpKeepAliveIntervalSeconds>\n", v.TCPKeepAliveIntervalSeconds)
	fmt.Fprintf(&b, "<TcpKeepAliveRetryCount>%d</TcpKeepAliveRetryCount>\n", v.TCPKeepAliveRetryCount)
	return b.String()
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// SetSettings loads connection settings from XML fragments.
//
// Both numeric and named protocols are accepted. Parse errors leave settings intact.
func (g *GXNet) SetSettings(value string) error {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	type xmlSettings struct {
		Net                                                                          *xmlSettings
		HostName, IP                                                                 *string
		Port, MaxClientCount, WaitTime                                               *int
		Server, IPv6, UseIPv6, EnableTcpKeepAlive                                    *bool
		TcpKeepAliveIdleSeconds, TcpKeepAliveIntervalSeconds, TcpKeepAliveRetryCount *int
		Protocol                                                                     *string
	}
	var x xmlSettings
	x, err := gxcommon.DecodeSettings(value, x, false)
	if err != nil {
		return err
	}
	if x.Net != nil {
		x = *x.Net
	}
	v := g.settings()
	if x.IP == nil {
		x.IP = x.HostName
	}
	if x.IPv6 == nil {
		x.IPv6 = x.UseIPv6
	}
	if x.IP != nil {
		v.HostName = *x.IP
	}
	if x.Port != nil {
		v.Port = *x.Port
	}
	if x.Server != nil {
		v.Server = *x.Server
	}
	if x.IPv6 != nil {
		v.UseIPv6 = *x.IPv6
	}
	if x.MaxClientCount != nil {
		v.MaxClientCount = *x.MaxClientCount
	}
	if x.WaitTime != nil {
		v.WaitTime = *x.WaitTime
	}
	if x.EnableTcpKeepAlive != nil {
		v.EnableTCPKeepAlive = *x.EnableTcpKeepAlive
	}
	if x.TcpKeepAliveIdleSeconds != nil {
		v.TCPKeepAliveIdleSeconds = *x.TcpKeepAliveIdleSeconds
	}
	if x.TcpKeepAliveIntervalSeconds != nil {
		v.TCPKeepAliveIntervalSeconds = *x.TcpKeepAliveIntervalSeconds
	}
	if x.TcpKeepAliveRetryCount != nil {
		v.TCPKeepAliveRetryCount = *x.TcpKeepAliveRetryCount
	}
	if x.Protocol != nil {
		value := strings.TrimSpace(*x.Protocol)
		if n, err := strconv.Atoi(value); err == nil {
			v.Protocol = NetworkType(n)
		} else {
			p, err := ParseNetworkType(value)
			if err != nil {
				return err
			}
			v.Protocol = p
		}
	}
	return g.apply(v)
}

type netSettings struct {
	Protocol                    NetworkType
	HostName                    string
	Port                        int
	Server, UseIPv6             bool
	MaxClientCount, WaitTime    int
	EnableTCPKeepAlive          bool `json:"EnableTcpKeepAlive"`
	TCPKeepAliveIdleSeconds     int  `json:"TcpKeepAliveIdleSeconds"`
	TCPKeepAliveIntervalSeconds int  `json:"TcpKeepAliveIntervalSeconds"`
	TCPKeepAliveRetryCount      int  `json:"TcpKeepAliveRetryCount"`
}

func (g *GXNet) settings() netSettings {
	return netSettings{
		Protocol: g.Protocol, HostName: g.HostName, Port: g.Port, Server: g.Server, UseIPv6: g.UseIPv6,
		MaxClientCount: g.MaxClientCount, WaitTime: int(g.timeout / time.Millisecond),
		EnableTCPKeepAlive:          g.KeepAlive.Enable,
		TCPKeepAliveIdleSeconds:     int(g.KeepAlive.Idle / time.Second),
		TCPKeepAliveIntervalSeconds: int(g.KeepAlive.Interval / time.Second),
		TCPKeepAliveRetryCount:      g.KeepAlive.Count,
	}
}

func (g *GXNet) apply(v netSettings) error {
	if v.WaitTime < -1 || int64(v.WaitTime) > 1<<32-1 {
		return gxcommon.ErrInvalidArgument
	}
	err := g.ConfigureClosed(func() {
		g.HostName, g.Port, g.Protocol, g.Server, g.UseIPv6, g.MaxClientCount = v.HostName, v.Port, v.Protocol, v.Server, v.UseIPv6, v.MaxClientCount
		g.timeout = time.Duration(v.WaitTime) * time.Millisecond
		g.KeepAlive = net.KeepAliveConfig{Enable: v.EnableTCPKeepAlive, Idle: time.Duration(v.TCPKeepAliveIdleSeconds) * time.Second, Interval: time.Duration(v.TCPKeepAliveIntervalSeconds) * time.Second, Count: v.TCPKeepAliveRetryCount}
	})
	if err == nil {
		g.PropertyChanged(g, "Settings")
	}
	return err
}

// JSONSettings returns a configuration snapshot using C# field names.
func (g *GXNet) JSONSettings() (string, error) {
	b, err := json.Marshal(g.settings())
	return string(b), err
}

// SetJSONSettings replaces configuration while closed using C# defaults for omitted fields.
func (g *GXNet) SetJSONSettings(value string) error {
	v := NewGXNet(NetworkTypeTCP, "", 0).settings()
	v.WaitTime = 60000
	v, err := gxcommon.DecodeSettings(value, v, true)
	if err != nil {
		return err
	}
	return g.apply(v)
}

// ValidationErrors reports all invalid network fields.
func (g *GXNet) ValidationErrors() []error {
	var errs []error
	check := func(b bool, key string) {
		if b {
			errs = append(errs, gxcommon.ValidationError{PropertyName: key, Code: "InvalidValue", Cause: gxcommon.ErrInvalidArgument})
		}
	}
	check(g.KeepAlive.Enable && (g.KeepAlive.Idle <= 0 || g.KeepAlive.Interval <= 0 || g.KeepAlive.Count <= 0), "KeepAlive")
	check(g.MaxClientCount < 0, "MaxClientCount")
	check(!g.Server && strings.TrimSpace(g.HostName) == "", "HostName")
	check(g.Port < 1 || g.Port > 65535, "Port")
	check(g.Protocol != NetworkTypeTCP && g.Protocol != NetworkTypeUDP, "Protocol")
	check(g.ClientTimeout < 0, "ClientTimeout")
	check(g.TLS != nil && (g.Protocol != NetworkTypeTCP || g.Server && len(g.TLS.Certificates) == 0 && g.TLS.GetCertificate == nil && g.TLS.GetConfigForClient == nil), "TLS")
	return errs
}

// Validate joins all configuration errors for errors.Is and errors.As.
func (g *GXNet) Validate() error { return errors.Join(g.ValidationErrors()...) }

// Timeout returns the connection timeout in milliseconds.
func (g *GXNet) Timeout() uint32 {
	return uint32(max(0, g.timeout/time.Millisecond))
}

// SetTimeout sets the connection timeout in milliseconds.
func (g *GXNet) SetTimeout(value uint32) error {
	g.timeout = time.Duration(value) * time.Millisecond
	return nil
}

var _ gxcommon.ContextMedia = (*GXNet)(nil)

// Open establishes a connection until Close is called.
func (g *GXNet) Open() error { return g.OpenContext(context.Background()) }

// OpenContext acquires a fresh session. Cancellation interrupts the dial.
func (g *GXNet) OpenContext(ctx context.Context) error {
	return g.OpenTransport(ctx, g, func(ctx context.Context) (gxcommon.Transport, error) {
		if g.attached {
			return nil, gxcommon.ErrConnectionClosed
		}
		if err := g.Validate(); err != nil {
			return nil, err
		}
		network := "tcp4"
		if g.Protocol == NetworkTypeUDP {
			network = "udp4"
		}
		if g.UseIPv6 {
			network = network[:3] + "6"
		}
		if g.Server {
			return g.listen(ctx, network)
		}
		dialer := net.Dialer{Timeout: max(0, g.timeout), KeepAliveConfig: g.KeepAlive}
		if !g.KeepAlive.Enable {
			dialer.KeepAlive = -1
		}
		var conn net.Conn
		var err error
		if g.TLS != nil {
			d := tls.Dialer{NetDialer: &dialer, Config: g.TLS.Clone()}
			conn, err = d.DialContext(ctx, network, g.Name())
		} else {
			conn, err = dialer.DialContext(ctx, network, g.Name())
		}
		if err != nil {
			return nil, err
		}
		return &socket{Conn: conn, timeout: g.timeout}, nil
	})
}

type socket struct {
	net.Conn
	timeout time.Duration
	buf     [65536]byte
}

func (s *socket) ReadPacket() ([]byte, error) {
	n, err := s.Read(s.buf[:])
	return s.buf[:n], err
}

func (s *socket) WriteContext(ctx context.Context, b []byte, _ string) (int, error) {
	return writeWithDeadline(ctx, s.Conn, s.timeout, func() (int, error) { return s.Write(b) })
}

func writeWithDeadline(ctx context.Context, s net.Conn, timeout time.Duration, write func() (int, error)) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	var deadline time.Time
	if timeout > 0 {
		deadline = time.Now().Add(timeout)
	}
	if err := s.SetWriteDeadline(deadline); err != nil {
		return 0, err
	}
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { _ = s.SetWriteDeadline(time.Now()); close(done) })
	n, err := write()
	if !stop() {
		<-done
	}
	if err != nil && ctx.Err() != nil {
		return n, ctx.Err()
	}
	return n, err
}

// ReceiveContext reads from a client connection or UDP endpoint. TCP servers
// deliver each client's packets through SetOnReceived.
func (g *GXNet) ReceiveContext(ctx context.Context, p *gxcommon.ReceiveParameters) (bool, error) {
	if g.Server && g.Protocol == NetworkTypeTCP {
		return false, gxcommon.ErrInvalidArgument
	}
	return g.MediaBase.ReceiveContext(ctx, p)
}

// Receive waits for a packet using the timeout in p.
func (g *GXNet) Receive(p *gxcommon.ReceiveParameters) (bool, error) {
	return g.ReceiveContext(context.Background(), p)
}

// GetName calls [GXNet.Name].
//
// Deprecated: Use [GXNet.Name] instead.
func (g *GXNet) GetName() string { return g.Name() }

// GetSettings calls [GXNet.Settings].
//
// Deprecated: Use [GXNet.Settings] instead.
func (g *GXNet) GetSettings() string { return g.Settings() }

// GetMediaType calls [GXNet.MediaType].
//
// Deprecated: Use [GXNet.MediaType] instead.
func (g *GXNet) GetMediaType() string { return g.MediaType() }

// GetTimeout calls [GXNet.Timeout].
//
// Deprecated: Use [GXNet.Timeout] instead.
func (g *GXNet) GetTimeout() uint32 { return g.Timeout() }
