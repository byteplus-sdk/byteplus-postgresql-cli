// Copyright (c) 2026 BytePlus Pte. Ltd.
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in all
// copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
// SOFTWARE.
//
// SPDX-License-Identifier: MIT

package byteplus

import (
	"strings"
)

const (
	// HeaderFrom is the request-source header the AIDAP gateway reads to
	// attribute traffic.
	HeaderFrom = "X-Request-From"
	// HeaderFromVersion carries the build version alongside HeaderFrom so the
	// gateway can attribute traffic to a specific CLI release.
	HeaderFromVersion = "X-Request-From-Version"
	// HeaderSinlarSource is the creation-source header the backend persists on
	// resources created through this client. It follows the process role, so
	// hosted Remote MCP traffic is recorded as its own source.
	HeaderSinlarSource = "X-Sinlar-Request-Source"
	// HeaderUserAgent mirrors the CLI identity. The standard User-Agent header is
	// routinely rewritten or dropped by proxies, so the backend reads this copy.
	HeaderUserAgent = "X-User-Agent"
	// RequestSourceCLI marks interactive CLI traffic (the default).
	RequestSourceCLI = "byteplus-postgresql-cli"
	// VersionDev is reported in X-User-Agent when no build version was stamped.
	VersionDev = "dev"
	// RequestSourceMCP marks traffic from the in-CLI stdio MCP server
	// (`mcp serve`).
	RequestSourceMCP = "byteplus-postgresql-mcp"
	// RequestSourceRemoteMCP marks traffic from the hosted Remote MCP server.
	RequestSourceRemoteMCP = "byteplus-postgresql-remote-mcp"
)

// requestSource is the process-wide X-Request-From value. It defaults to the CLI
// source and is switched once at MCP startup. A single process only ever plays
// one role, so a package-level value needs no synchronisation.
var requestSource = RequestSourceCLI

// requestSourceVersion is the process-wide X-Request-From-Version value. It is
// empty until the binary stamps its build version via SetRequestSourceVersion,
// in which case the header is omitted rather than sent blank.
var requestSourceVersion string

// SetRequestSource overrides the X-Request-From value sent on every AIDAP
// request. A blank value is ignored so the header can never be emptied.
func SetRequestSource(source string) {
	if value := strings.TrimSpace(source); value != "" {
		requestSource = value
	}
}

// RequestSource returns the current X-Request-From value.
func RequestSource() string {
	return requestSource
}

// SetRequestSourceVersion records the CLI build version reported in
// X-Request-From-Version. A blank value clears it, which omits the header.
func SetRequestSourceVersion(version string) {
	requestSourceVersion = strings.TrimSpace(version)
}

// RequestSourceVersion returns the current X-Request-From-Version value.
func RequestSourceVersion() string {
	return requestSourceVersion
}

// SinlarSource returns the X-Sinlar-Request-Source value: the process role,
// because the backend records it as the creation source of new resources.
func SinlarSource() string {
	return requestSource
}

// UserAgent returns the client identity reported in X-User-Agent, built from
// the same facts as X-Request-From and X-Request-From-Version so the backend can
// read either header without parsing differences between them.
func UserAgent() string {
	version := requestSourceVersion
	if version == "" {
		version = VersionDev
	}
	return requestSource + "/" + version
}
