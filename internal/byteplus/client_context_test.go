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
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCallAIDAPUniversalHonorsContextCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)

	client, err := NewClient(Config{
		AccessKeyID:     "test-ak",
		SecretAccessKey: "test-sk",
		Region:          DefaultRegion,
		Endpoint:        server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	err = client.callAIDAPUniversal(ctx, "DescribeDBAccountConnection", &map[string]interface{}{}, &map[string]interface{}{})
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("callAIDAPUniversal returned nil error after context cancellation")
	}
	if !strings.Contains(err.Error(), context.Canceled.Error()) &&
		!strings.Contains(err.Error(), context.DeadlineExceeded.Error()) {
		t.Fatalf("callAIDAPUniversal error = %v, want context cancellation", err)
	}
	if elapsed > time.Second {
		t.Fatalf("callAIDAPUniversal took %s after context cancellation", elapsed)
	}
}
