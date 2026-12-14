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
	"fmt"
	"strings"

	"github.com/Gurux/gxcommon-go/v2"
)

// NetworkType identifies which transport protocol GXNet uses.
type NetworkType int

const (
	// NetworkTypeUDP selects UDP datagram transport.
	NetworkTypeUDP NetworkType = iota
	// NetworkTypeTCP selects TCP stream transport.
	NetworkTypeTCP
)

// ParseNetworkType parses a protocol name into a NetworkType value.
//
// Accepted values are "TCP" and "UDP" (case-insensitive). If the string
// does not match one of those names an error wrapping gxcommon.ErrUnknownEnum
// is returned.
func ParseNetworkType(value string) (NetworkType, error) {
	var ret NetworkType
	var err error
	switch strings.ToUpper(value) {
	case "UDP":
		ret = NetworkTypeUDP
	case "TCP":
		ret = NetworkTypeTCP
	default:
		err = fmt.Errorf("%w: %q", gxcommon.ErrUnknownEnum, value)
	}
	return ret, err
}

// NetworkTypeParse parses a protocol name.
//
// Deprecated: Use [ParseNetworkType] instead.
func NetworkTypeParse(value string) (NetworkType, error) { return ParseNetworkType(value) }

// ExampleNetworkTypeParse demonstrates parsing valid and invalid values.
func ExampleNetworkTypeParse() {
	if _, err := ParseNetworkType("tcp"); err != nil {
		return
	}
	if _, err := ParseNetworkType("bogus"); err == nil {
		return
	}
	// Output:
}

// String returns the name of the network type.
// It satisfies fmt.Stringer.
func (g NetworkType) String() string {
	var ret string
	switch g {
	case NetworkTypeUDP:
		ret = "UDP"
	case NetworkTypeTCP:
		ret = "TCP"
	}
	return ret
}
