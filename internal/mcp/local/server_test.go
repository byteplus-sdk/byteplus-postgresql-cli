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

package local

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestIsNormalStdioClose(t *testing.T) {
	require.True(t, isNormalStdioClose(io.EOF))
	require.True(t, isNormalStdioClose(errors.New("server is closing: EOF")))
	require.False(t, isNormalStdioClose(errors.New("server is closing: broken pipe")))
	require.False(t, isNormalStdioClose(errors.New("invalid JSON")))
}

// TestGracefulEOFReaderWaitsForResponseWrite guards the response-drain contract:
// stdin EOF must not be honoured until the pending response has been written.
func TestGracefulEOFReaderWaitsForResponseWrite(t *testing.T) {
	writes := make(chan struct{}, 1)
	reader := &gracefulEOFReader{
		reader:  bytes.NewReader(nil),
		writes:  writes,
		closed:  make(chan struct{}),
		tracker: newRequestTracker(),
	}
	writerOutput := new(bytes.Buffer)
	writer := &writeSignalWriter{writer: writerOutput, writes: writes}

	result := make(chan error, 1)
	go func() {
		_, err := reader.Read(make([]byte, 1))
		result <- err
	}()

	select {
	case err := <-result:
		t.Fatalf("reader returned before the response was written: %v", err)
	case <-time.After(stdioEOFQuietPeriod / 2):
	}

	_, err := writer.Write([]byte(`{"jsonrpc":"2.0","id":1}`))
	require.NoError(t, err)
	require.ErrorIs(t, <-result, io.EOF)
	require.Equal(t, `{"jsonrpc":"2.0","id":1}`, writerOutput.String())
}

// TestGracefulEOFReaderWaitsForInFlightRequest reproduces the dropped-response
// bug: a tool call slower than a fixed grace window returned EOF before the
// handler finished, so the client never saw the result.
func TestGracefulEOFReaderWaitsForInFlightRequest(t *testing.T) {
	writes := make(chan struct{}, 1)
	tracker := newRequestTracker()
	reader := &gracefulEOFReader{
		reader:  bytes.NewReader(nil),
		writes:  writes,
		closed:  make(chan struct{}),
		tracker: tracker,
	}

	tracker.begin()

	result := make(chan error, 1)
	go func() {
		_, err := reader.Read(make([]byte, 1))
		result <- err
	}()

	// Well past the grace period the reader must still be waiting.
	select {
	case err := <-result:
		t.Fatalf("reader returned while a request was in flight: %v", err)
	case <-time.After(stdioEOFGracePeriod + 200*time.Millisecond):
	}

	// Completing the request and writing its response releases the reader.
	tracker.end()
	_, err := (&writeSignalWriter{writer: new(bytes.Buffer), writes: writes}).Write([]byte(`{}`))
	require.NoError(t, err)
	require.ErrorIs(t, <-result, io.EOF)
}

// TestGracefulEOFReaderDrainsMultipleRequests covers concurrent calls.
func TestGracefulEOFReaderDrainsMultipleRequests(t *testing.T) {
	tracker := newRequestTracker()
	reader := &gracefulEOFReader{
		reader:  bytes.NewReader(nil),
		writes:  make(chan struct{}, 1),
		closed:  make(chan struct{}),
		tracker: tracker,
	}

	tracker.begin()
	tracker.begin()

	result := make(chan error, 1)
	go func() {
		_, err := reader.Read(make([]byte, 1))
		result <- err
	}()

	tracker.end()
	select {
	case err := <-result:
		t.Fatalf("reader returned with one request still in flight: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	tracker.end()
	require.ErrorIs(t, <-result, io.EOF)
}
