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

import "testing"

func TestProviderForRegion(t *testing.T) {
	tests := []struct {
		region   string
		provider Provider
	}{
		{region: "ap-southeast-1", provider: ProviderBytePlus},
		{region: "ap-southeast-1", provider: ProviderBytePlus},
	}
	for _, tt := range tests {
		got, err := ProviderForRegion(tt.region)
		if err != nil {
			t.Fatalf("ProviderForRegion(%q): %v", tt.region, err)
		}
		if got != tt.provider {
			t.Errorf("ProviderForRegion(%q) = %q, want %q", tt.region, got, tt.provider)
		}
	}
}

func TestBytePlusProviderSpec(t *testing.T) {
	spec, err := ProviderSpecFor(ProviderBytePlus)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := spec.AIDAPEndpoint("ap-southeast-1"), "https://aidap.ap-southeast-1.byteplusapi.com"; got != want {
		t.Fatalf("AIDAP endpoint = %q, want %q", got, want)
	}
	if got, want := spec.ConsoleEndpoint, "https://signin.byteplus.com"; got != want {
		t.Fatalf("console endpoint = %q, want %q", got, want)
	}
}
