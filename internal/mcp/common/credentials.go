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

// Package common holds the single bridge between an MCP transport and the
// BytePlus client layer: the request-scoped credentials a transport resolved.
// The stdio server leaves this empty so tools fall back to local AK/SK or the
// cached console-login profile; the hosted server fills it with the STS
// credentials it exchanged for the caller's OAuth token.
package common

import "context"

// RequestCredentials are the temporary AK/SK + session token used for one MCP
// request. They are never persisted by this package.
type RequestCredentials struct {
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
	Region          string
}

type requestCredentialsKey struct{}

func WithRequestCredentials(ctx context.Context, credentials RequestCredentials) context.Context {
	return context.WithValue(ctx, requestCredentialsKey{}, credentials)
}

// RequestCredentialsFromContext returns the request-scoped credentials and
// whether they were present. A zero-value entry is treated as absent so a
// transport cannot accidentally blank out local credentials.
func RequestCredentialsFromContext(ctx context.Context) (RequestCredentials, bool) {
	credentials, ok := ctx.Value(requestCredentialsKey{}).(RequestCredentials)
	if !ok || (credentials.AccessKeyID == "" && credentials.SecretAccessKey == "") {
		return RequestCredentials{}, false
	}
	return credentials, true
}
