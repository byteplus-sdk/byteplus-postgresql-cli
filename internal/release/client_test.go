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

package release

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGetLatestVersion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/@byteplus-postgresql/cli/latest" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		if r.Method != http.MethodGet {
			t.Fatalf("method = %q", r.Method)
		}
		_, _ = io.WriteString(w, `{"version":"0.0.2"}`)
	}))
	defer server.Close()

	client := NewClient(Options{
		HTTPClient:  server.Client(),
		Registry:    server.URL,
		PackageName: DefaultPackageName,
	})
	got, err := client.GetLatestVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got != "v0.0.2" {
		t.Fatalf("GetLatestVersion() = %q, want v0.0.2", got)
	}
}

func TestGetLatestVersionRejectsBadResponses(t *testing.T) {
	tests := []struct {
		name         string
		status       int
		body         string
		wantContains string
	}{
		{"http error", http.StatusNotFound, `{"error":"missing"}`, "registry returned 404"},
		{"invalid json", http.StatusOK, `{`, "decoding latest release"},
		{"empty version", http.StatusOK, `{"version":" "}`, "empty latest version"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			t.Cleanup(server.Close)

			client := NewClient(Options{HTTPClient: server.Client(), Registry: server.URL})
			_, err := client.GetLatestVersion(context.Background())
			if err == nil || !strings.Contains(err.Error(), tt.wantContains) {
				t.Fatalf("error = %v, want substring %q", err, tt.wantContains)
			}
		})
	}
}

func TestNormalizeVersion(t *testing.T) {
	for input, want := range map[string]string{
		"0.0.1":    "v0.0.1",
		" v0.0.2 ": "v0.0.2",
		"v1.2.3":   "v1.2.3",
	} {
		if got := NormalizeVersion(input); got != want {
			t.Fatalf("NormalizeVersion(%q) = %q, want %q", input, got, want)
		}
	}
}
