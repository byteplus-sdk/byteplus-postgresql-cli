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

// Package local runs the MCP server over stdio for the `mcp serve` command.
// stdout carries the JSON-RPC stream only; all logs go to stderr.
package local

import (
	"context"
	"errors"
	"io"
	"os"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/mcp/tools"
)

const (
	// stdioEOFGracePeriod is the initial window after stdin EOF during which a
	// just-read request may still start.
	stdioEOFGracePeriod = 500 * time.Millisecond
	// stdioEOFQuietPeriod is how long stdout must stay idle after all in-flight
	// requests finish before the server treats the session as complete.
	stdioEOFQuietPeriod = 150 * time.Millisecond
	// stdioEOFDrainTimeout bounds the wait for in-flight requests so a hung call
	// cannot keep the process alive forever.
	stdioEOFDrainTimeout = 2 * time.Minute
)

// Serve builds the MCP server and runs it over stdio until the context is
// cancelled (Ctrl-C) or the client disconnects. A client disconnect closes stdin,
// which the transport reports as io.EOF; both that and a cancellation are
// treated as clean shutdowns so the process exits 0.
func Serve(ctx context.Context, opts tools.Options) error {
	if err := tools.ValidateOptions(opts); err != nil {
		return err
	}
	// Tag every backend request from this process as MCP traffic so the gateway
	// can attribute it separately from interactive CLI traffic, and report the
	// same build version the CLI stamps on its own traffic.
	byteplus.SetRequestSource(byteplus.RequestSourceMCP)
	byteplus.SetRequestSourceVersion(opts.Version)

	tracker := newRequestTracker()
	opts.OnToolCallBegin = tracker.begin
	opts.OnToolCallEnd = tracker.end

	server := mcp.NewServer(tools.Implementation(opts.Version), &mcp.ServerOptions{
		Instructions: tools.Instructions(),
	})
	if err := tools.RegisterTools(server, opts); err != nil {
		return err
	}
	err := server.Run(ctx, newStdioTransport(tracker))
	if isNormalStdioClose(err) || errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func isNormalStdioClose(err error) bool {
	return errors.Is(err, io.EOF) || err != nil && err.Error() == "server is closing: EOF"
}

func newStdioTransport(tracker *requestTracker) *mcp.IOTransport {
	writes := make(chan struct{}, 1)
	reader := &gracefulEOFReader{
		reader:  os.Stdin,
		writes:  writes,
		closed:  make(chan struct{}),
		tracker: tracker,
	}
	writer := &writeSignalWriter{writer: os.Stdout, writes: writes}
	return &mcp.IOTransport{Reader: reader, Writer: writer}
}

// requestTracker counts tool calls that are currently executing. The stdio
// reader uses it to decide when stdin EOF can be honoured: a fixed grace period
// is not enough because a request may legitimately take seconds.
type requestTracker struct {
	mu       sync.Mutex
	inflight int
	notify   chan struct{}
}

func newRequestTracker() *requestTracker {
	return &requestTracker{notify: make(chan struct{}, 1)}
}

func (t *requestTracker) begin() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.inflight++
	t.mu.Unlock()
	t.signal()
}

func (t *requestTracker) end() {
	if t == nil {
		return
	}
	t.mu.Lock()
	if t.inflight > 0 {
		t.inflight--
	}
	t.mu.Unlock()
	t.signal()
}

func (t *requestTracker) inFlight() int {
	if t == nil {
		return 0
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.inflight
}

func (t *requestTracker) signal() {
	select {
	case t.notify <- struct{}{}:
	default:
	}
}

// changed returns a channel signalled whenever the in-flight count changes.
func (t *requestTracker) changed() <-chan struct{} {
	if t == nil {
		return nil
	}
	return t.notify
}

type gracefulEOFReader struct {
	reader  io.Reader
	writes  <-chan struct{}
	closed  chan struct{}
	tracker *requestTracker

	closeOnce sync.Once
}

func (r *gracefulEOFReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if !errors.Is(err, io.EOF) {
		return n, err
	}
	if n > 0 {
		return n, nil
	}
	return 0, r.waitForCompletion()
}

// waitForCompletion blocks until every in-flight request has finished and stdout
// has been idle for stdioEOFQuietPeriod. Returning EOF while a request is still
// running would drop its response, which is what a fixed 500ms window does for
// any call slower than that.
func (r *gracefulEOFReader) waitForCompletion() error {
	grace := time.NewTimer(stdioEOFGracePeriod)
	defer grace.Stop()
	drain := time.NewTimer(stdioEOFDrainTimeout)
	defer drain.Stop()

	graceElapsed := false
	var quiet *time.Timer
	var quietC <-chan time.Time

	stopQuiet := func() {
		if quiet != nil && !quiet.Stop() {
			select {
			case <-quiet.C:
			default:
			}
		}
		quietC = nil
	}
	startQuiet := func() {
		if quiet == nil {
			quiet = time.NewTimer(stdioEOFQuietPeriod)
		} else {
			if !quiet.Stop() {
				select {
				case <-quiet.C:
				default:
				}
			}
			quiet.Reset(stdioEOFQuietPeriod)
		}
		quietC = quiet.C
	}

	for {
		if r.tracker.inFlight() > 0 {
			// Work is still running: hold the quiet timer so the session does not
			// look idle while a response is pending.
			stopQuiet()
		} else if graceElapsed && quietC == nil {
			startQuiet()
		}

		select {
		case <-r.closed:
			return io.EOF
		case <-r.tracker.changed():
		case <-r.writes:
			if r.tracker.inFlight() == 0 {
				startQuiet()
			}
		case <-quietC:
			return io.EOF
		case <-grace.C:
			graceElapsed = true
		case <-drain.C:
			return io.EOF
		}
	}
}

func (r *gracefulEOFReader) Close() error {
	r.closeOnce.Do(func() {
		close(r.closed)
	})
	return nil
}

type writeSignalWriter struct {
	writer io.Writer
	writes chan<- struct{}
}

func (w *writeSignalWriter) Write(p []byte) (int, error) {
	n, err := w.writer.Write(p)
	if err == nil {
		select {
		case w.writes <- struct{}{}:
		default:
		}
	}
	return n, err
}

func (w *writeSignalWriter) Close() error {
	return nil
}
