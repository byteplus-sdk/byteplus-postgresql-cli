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

package remote

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"sync/atomic"
	"time"
)

// This file holds everything that observes a request: the structured log
// envelope, request/flow correlation, error bucketing, and Prometheus counters.

const logEventName = "mcp_event"

type requestIDContextKey struct{}
type authFlowIDContextKey struct{}
type loggerContextKey struct{}

func withRequestLogContext(ctx context.Context, logger *slog.Logger) context.Context {
	if logger == nil {
		logger = slog.Default()
	}
	ctx = context.WithValue(ctx, loggerContextKey{}, logger)
	ctx = context.WithValue(ctx, requestIDContextKey{}, newRequestID())
	return ctx
}

// newRequestID mints a correlation id without pulling in a uuid dependency.
func newRequestID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

func withAuthFlowID(ctx context.Context, flowID string) context.Context {
	return context.WithValue(ctx, authFlowIDContextKey{}, flowID)
}

func authFlowID(ctx context.Context) string {
	value, _ := ctx.Value(authFlowIDContextKey{}).(string)
	return value
}

func requestID(ctx context.Context) string {
	value, _ := ctx.Value(requestIDContextKey{}).(string)
	return value
}

func loggerFromContext(ctx context.Context) *slog.Logger {
	if value, ok := ctx.Value(loggerContextKey{}).(*slog.Logger); ok && value != nil {
		return value
	}
	return slog.Default()
}

func logEvent(ctx context.Context, component, operation, stage, status string, details map[string]any) {
	attrs := []any{
		"event", logEventName,
		"component", component,
		"operation", operation,
		"stage", stage,
		"status", status,
		"request_id", requestID(ctx),
	}
	if flowID := authFlowID(ctx); flowID != "" {
		attrs = append(attrs, "auth_flow_id", flowID)
	}
	if details != nil {
		attrs = append(attrs, "details", details)
	}
	loggerFromContext(ctx).Info("mcp_event", attrs...)
}

func fingerprint(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:8])
}

// errorKind buckets a network error so the log shows whether a failure was a
// timeout, DNS problem, or connection-level issue without leaking query strings.
func errorKind(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if errors.Is(err, context.Canceled) {
		return "canceled"
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "timeout"
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return "dns"
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return "network"
	}
	return "other"
}

var urlQueryPattern = regexp.MustCompile(`\?[^\s"']*`)

func errorDetail(err error) string {
	if err == nil {
		return ""
	}
	return urlQueryPattern.ReplaceAllString(err.Error(), "?<redacted>")
}

type responseRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *responseRecorder) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		if w.status == 0 {
			w.status = http.StatusOK
		}
		flusher.Flush()
	}
}

func (w *responseRecorder) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *responseRecorder) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseRecorder) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(data)
	w.bytes += n
	return n, err
}

func accessLogContext(next http.Handler, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := withRequestLogContext(r.Context(), logger)
		recorder := &responseRecorder{ResponseWriter: w}
		started := time.Now()
		next.ServeHTTP(recorder, r.WithContext(ctx))
		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}
		logEvent(ctx, "http", "request", "complete", statusLabel(status), map[string]any{
			"method":         r.Method,
			"path":           r.URL.Path,
			"status_code":    status,
			"duration_ms":    time.Since(started).Milliseconds(),
			"response_bytes": recorder.bytes,
		})
	})
}

func statusLabel(status int) string {
	if status >= 500 {
		return "error"
	}
	if status >= 400 {
		return "rejected"
	}
	return "success"
}

type metrics struct {
	httpRequests atomic.Uint64
	authFailures atomic.Uint64
	storeErrors  atomic.Uint64
}

var remoteMetrics metrics

func metricsHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintf(w, "# TYPE byteplus_remote_mcp_http_requests_total counter\nbyteplus_remote_mcp_http_requests_total %d\n", remoteMetrics.httpRequests.Load())
	fmt.Fprintf(w, "# TYPE byteplus_remote_mcp_auth_failures_total counter\nbyteplus_remote_mcp_auth_failures_total %d\n", remoteMetrics.authFailures.Load())
	fmt.Fprintf(w, "# TYPE byteplus_remote_mcp_store_errors_total counter\nbyteplus_remote_mcp_store_errors_total %d\n", remoteMetrics.storeErrors.Load())
}

func observeRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remoteMetrics.httpRequests.Add(1)
		next.ServeHTTP(w, r)
	})
}
