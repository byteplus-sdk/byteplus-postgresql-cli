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
	"testing"

	"github.com/byteplus-sdk/byteplus-go-sdk-v2/service/iam20210801"
)

func TestListProjectsInputUsesIAMContract(t *testing.T) {
	input := iam20210801.ListProjectsInput{}
	input.SetLimit(10)
	input.SetOffset(20)
	input.SetWithParentProject(1)
	input.SetQuery("demo")

	if input.Limit == nil || *input.Limit != 10 {
		t.Fatalf("limit = %v, want 10", input.Limit)
	}
	if input.Offset == nil || *input.Offset != 20 {
		t.Fatalf("offset = %v, want 20", input.Offset)
	}
	if input.WithParentProject == nil || *input.WithParentProject != 1 {
		t.Fatalf("with parent project = %v, want 1", input.WithParentProject)
	}
	if input.Query == nil || *input.Query != "demo" {
		t.Fatalf("query = %v, want demo", input.Query)
	}
}
