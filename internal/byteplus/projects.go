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
	"fmt"
	"strings"

	"github.com/byteplus-sdk/byteplus-go-sdk-v2/service/iam20210801"
)

type Project struct {
	ProjectID   string `json:"ProjectId"`
	ProjectName string `json:"ProjectName"`
	ProjectDesc string `json:"ProjectDesc"`
	Owner       string `json:"Owner"`
	ByteTreeID  string `json:"ByteTreeId"`
	CreateTime  string `json:"CreateTime"`
	UpdateTime  string `json:"UpdateTime"`
}

type ListProjectsResult struct {
	Total    int       `json:"Total"`
	Projects []Project `json:"Projects"`
}

func (c *Client) ListProjects(ctx context.Context, limit, offset int, search string) (ListProjectsResult, error) {
	input := iam20210801.ListProjectsInput{}
	input.SetLimit(int32(limit))
	input.SetOffset(int32(offset))
	input.SetWithParentProject(1)
	if strings.TrimSpace(search) != "" {
		input.SetQuery(strings.TrimSpace(search))
	}
	output, err := c.iam.ListProjectsWithContext(ctx, &input)
	if err != nil {
		return ListProjectsResult{}, fmt.Errorf("listing BytePlus projects: %w", err)
	}
	projects := make([]Project, 0, len(output.Projects))
	for _, item := range output.Projects {
		if item == nil {
			continue
		}
		projects = append(projects, Project{
			ProjectID:   stringValue(item.ProjectName),
			ProjectName: stringValue(item.DisplayName),
			ProjectDesc: stringValue(item.Description),
			ByteTreeID:  stringValue(item.Path),
			CreateTime:  stringValue(item.CreateDate),
			UpdateTime:  stringValue(item.UpdateDate),
		})
	}
	total := 0
	if output.Total != nil {
		total = int(*output.Total)
	}
	return ListProjectsResult{Total: total, Projects: projects}, nil
}
