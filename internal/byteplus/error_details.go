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
	"errors"
	"fmt"
	"strings"
)

// ErrorDetails is the safe, non-secret subset of an AIDAP failure that a caller
// may log or quote back to the user. The upstream request id is the only handle
// BytePlus support has for one call, so it is preserved verbatim.
type ErrorDetails struct {
	RequestID  string
	StatusCode string
	ErrorCode  string
	Message    string
}

// Empty reports whether no detail was extracted.
func (d ErrorDetails) Empty() bool {
	return d.RequestID == "" && d.StatusCode == "" && d.ErrorCode == "" && d.Message == ""
}

// String renders the details as an indented, human-readable suffix.
func (d ErrorDetails) String() string {
	var b strings.Builder
	if d.RequestID != "" {
		fmt.Fprintf(&b, "\nRequest ID: %s", d.RequestID)
	}
	if d.StatusCode != "" {
		fmt.Fprintf(&b, "\nStatus Code: %s", d.StatusCode)
	}
	if d.ErrorCode != "" {
		fmt.Fprintf(&b, "\nError Code: %s", d.ErrorCode)
	}
	if d.Message != "" {
		fmt.Fprintf(&b, "\nMessage: %s", d.Message)
	}
	return b.String()
}

// errorDetailer is satisfied by the SDK's bytepluserr.RequestFailure and by the
// local console-login error, so this package does not need to import either.
type errorDetailer interface {
	Error() string
	Code() string
	Message() string
	StatusCode() int
	RequestID() string
}

// BytePlusErrorDetailsFromErr extracts request diagnostics from an AIDAP error.
// Errors that are not SDK request failures yield zero details.
func BytePlusErrorDetailsFromErr(err error) ErrorDetails {
	var failure errorDetailer
	if !errors.As(err, &failure) {
		return ErrorDetails{}
	}
	details := ErrorDetails{
		RequestID: strings.TrimSpace(failure.RequestID()),
		ErrorCode: strings.TrimSpace(failure.Code()),
		Message:   strings.TrimSpace(failure.Message()),
	}
	if status := failure.StatusCode(); status > 0 {
		details.StatusCode = fmt.Sprintf("%d", status)
	}
	return details
}
