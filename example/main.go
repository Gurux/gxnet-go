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

package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/Gurux/gxcommon-go/v2"
	"github.com/Gurux/gxnet-go/v2"
	"golang.org/x/text/language"
)

var (
	host    = flag.String("h", "", "Host name")
	port    = flag.Int("p", 0, "Host port")
	message = flag.String("m", "", "Send message")
	t       = flag.String("t", "", "Trace level.")
	w       = flag.Int("w", 1000, "WaitTime in milliseconds.")
	lang    = flag.String("lang", "", "Used language.")
)

// main parses command‑line arguments, configures a GXNet media instance,
// establishes a connection, sends a message and optionally waits for a
// response. It is not used by library consumers but serves as a runnable
// example in the repository.
func main() {
	flag.Parse()
	if *host == "" || *port == 0 || *message == "" {
		flag.PrintDefaults()
		return
	}
	//Used language.
	if *lang != "" {
		tag, err := language.Parse(*lang)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error parsing language:", err)
			return
		}
		gxcommon.SetLanguage(tag)
	} else {
		gxcommon.SetLanguage(gxcommon.CurrentLanguage())
	}

	media := gxnet.NewGXNet(gxnet.NetworkTypeTCP, *host, *port)

	media.SetOnError(func(m gxcommon.Media, err error) {
		// log/handle error
		fmt.Fprintln(os.Stderr, "error:", err)
	})

	media.SetOnReceived(func(m gxcommon.Media, e gxcommon.ReceiveEventArgs) {
		fmt.Printf("Async data: %s\n", e.String())
	})

	media.SetOnMediaStateChange(func(m gxcommon.Media, e gxcommon.MediaStateEventArgs) {
		fmt.Printf("Media state change : %s\n", e.State().String())
	})

	media.SetOnTrace(func(m gxcommon.Media, e gxcommon.TraceEventArgs) {
		fmt.Printf("Trace: %s\n", e.String())
	})

	err := media.Validate()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return
	}

	if *t != "" {
		tl, err := gxcommon.ParseTraceLevel(*t)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return
		}
		err = media.SetTrace(tl)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return
		}
	}
	fmt.Printf("Host name: %s\n", *host)
	fmt.Printf("Host port: %d\n", *port)
	fmt.Printf("Message: '%s'\n", *message)
	fmt.Printf("Trace level %s\n", media.Trace().String())

	err = media.Open()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error returned:", err)
		return
	}
	//Close the connection.
	defer func() {
		if err := media.Close(); err != nil {
			fmt.Fprintln(os.Stderr, "close failed:", err)
		}
	}()

	// Enable buffering before sending so fast replies are retained.
	func() {
		scope := media.BeginSynchronous()
		defer func() {
			if err := scope.Close(); err != nil {
				fmt.Fprintln(os.Stderr, "closing synchronous scope failed:", err)
			}
		}()
		err = media.Send(*message+"\n", "")
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return
		}
		r := gxcommon.NewReceiveParameters[string]()
		r.EOP = "\n"
		r.WaitTime = *w
		r.Count = 0
		ret, err := media.Receive(r)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error returned:", err)
			return
		}
		if ret {
			fmt.Printf("Sync data: %s\n", r.Reply)
		}
	}()
	fmt.Printf("Exit\n")
}
