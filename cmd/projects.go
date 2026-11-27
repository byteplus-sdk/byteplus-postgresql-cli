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

package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
)

var projectFields = []string{"ProjectId", "ProjectName", "ProjectDesc", "Owner", "ByteTreeId", "CreateTime", "UpdateTime"}

func newProjectsCmd(ctx ProviderContext) *cobra.Command {
	var paging listPagination
	var search string
	cmd := &cobra.Command{
		Use:   "projects",
		Short: "List projects visible to the current user",
	}
	list := &cobra.Command{
		Use:   "list",
		Short: "List projects",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			client, err := byteplus.NewClientFromContext(cmd.Context())
			if err != nil {
				return err
			}
			page, err := paging.page(cmd)
			if err != nil {
				return err
			}
			result, err := client.ListProjects(cmd.Context(), page.Limit, page.Offset, strings.TrimSpace(search))
			if err != nil {
				return err
			}
			return paging.write(cmd, g, result.Projects, projectFields, result.Total, "projects")
		},
	}
	paging.bind(list, "projects")
	list.Flags().StringVar(&search, "search", "", "Filter projects by name.")
	ApplyCommandSpec(list, CommandSpec{Plane: PlaneControl, Mutation: MutationReadOnly})
	cmd.AddCommand(list)
	return cmd
}
