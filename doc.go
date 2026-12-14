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

// Package gxnet provides TCP/UDP-based media for Gurux components.
// It implements the gxcommon.ContextMedia contract: open/close a connection,
// send/receive data (optionally framed by an EOP marker), and emit events for
// received data, errors, tracing and state changes.
//
// Configure the transport before opening it. It supports optional end-of-packet
// (EOP) framing, adjustable timeouts, and event callbacks that allow the
// caller to handle data and state changes asynchronously. Synchronous
// receive mode is also provided for callers that prefer a blocking API.
//
// Features
//
//   - Protocols: TCP and UDP (see NetworkType).
//   - Framing: optional EOP (End Of Packet) marker (byte, string or []byte).
//   - Timeouts: connection and I/O timeouts via time.Duration.
//   - Tracing: configurable trace level/mask for sent/received/error/info.
//   - Events: Received, Error, Trace and MediaState callbacks.
//   - Concurrency: safe for concurrent reads/writes; Close unblocks pending I/O.
//
// # Construction
//
// Use NewGXNet to create a connection with protocol, host and port. Additional
// options (such as timeouts, EOP, tracing, IPv6, etc.) can be configured
// through setter methods before calling Open.
//
// The following example demonstrates basic usage:
//
//	enm := gxnet.NewGXNet(gxnet.NetworkTypeTCP, "127.0.0.1", 4059)
//	enm.SetTimeout(5000) // milliseconds
//
//	enm.SetOnReceived(func(m gxcommon.Media, e gxcommon.ReceiveEventArgs) {
//		// handle incoming data
//	})
//	enm.SetOnError(func(m gxcommon.Media, err error) {
//		// handle errors
//	})
//
//	if err := enm.Open(); err != nil {
//		// handle connect error
//	}
//	defer enm.Close()
//
//	// send bytes; receive happens via the callback or via a blocking Receive.
//	_ = enm.Send([]byte{0x01, 0x02, 0x03}, "")
//
// # EOP framing
//
// When an EOP is configured, incoming bytes are buffered until the marker is
// observed. The marker can be a single byte (e.g. 0x7E), a string (e.g. "OK"),
// or an arbitrary byte slice. Disable EOP to read raw stream data.
//
// # Errors and timeouts
//
// Network and protocol errors are returned from calls or routed to Error
// handlers. Timeouts follow Go conventions (context/deadline or Duration-based
// configuration). Error messages are lowercased per Go style guidelines.
//
// # Notes
//
// Use NewGXNet to initialize timeouts and TCP keep-alive defaults.
// Long-running work in event handlers should be offloaded to a separate
// goroutine to avoid blocking I/O paths.
package gxnet

import (
	"fmt"
	"os"

	"github.com/Gurux/gxcommon-go/v2"
)

// ExampleNewGXNet demonstrates a minimal client that opens a connection,
// sends a few bytes, and then closes the media. The example is suitable for
// inclusion in godoc output and can be run with `go test`.
func ExampleNewGXNet() {
	media := NewGXNet(NetworkTypeTCP, "127.0.0.1", 4059)
	err := media.SetTimeout(5000)
	if err != nil {
		return
	}
	media.SetOnError(func(m gxcommon.Media, err error) {
		// log/handle error
		fmt.Fprintln(os.Stderr, "error:", err)
	})

	media.SetOnReceived(func(m gxcommon.Media, e gxcommon.ReceiveEventArgs) {
		fmt.Printf("Async data: %s\n", e.String())
	})
	if err := media.Open(); err != nil {
		return
	}
	//Close the connection.
	defer func() {
		if err := media.Close(); err != nil {
			fmt.Fprintln(os.Stderr, "close failed:", err)
		}
	}()
	//Data is send asynchronously. Receive happens via SetOnReceived callback.
	if err := media.Send([]byte("hello"), ""); err != nil {
		return
	}
}
