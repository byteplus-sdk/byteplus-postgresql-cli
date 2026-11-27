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
	"fmt"
	"reflect"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/pagination"
)

type listPagination struct {
	limit  int
	offset int
}

func (p *listPagination) bind(cmd *cobra.Command, noun string) {
	cmd.Flags().IntVar(&p.limit, "limit", 0,
		fmt.Sprintf("Maximum number of %s to return (default %d, 0=%d, max %d)", noun, pagination.DefaultLimit, pagination.MaxLimit, pagination.MaxLimit))
	cmd.Flags().IntVar(&p.offset, "offset", 0,
		fmt.Sprintf("Number of %s to skip", noun))
}

func (p *listPagination) args(cmd *cobra.Command, args []string) error {
	return parseListPaginationArgs(cmd, args, &p.limit, &p.offset)
}

func (p listPagination) page(cmd *cobra.Command) (pagination.Page, error) {
	limit := p.limit
	if limit == 0 && cmd.Flags().Changed("limit") {
		limit = pagination.MaxLimit
	}
	return pagination.DefaultPolicy.Normalize(limit, p.offset)
}

func (p listPagination) write(cmd *cobra.Command, g *Globals, items any, fields []string, total int, noun string) error {
	page, err := p.page(cmd)
	if err != nil {
		return err
	}
	return writeListPage(cmd, g, items, fields, total, page.Limit, page.Offset, noun)
}

func paginateLocal[T any](p listPagination, cmd *cobra.Command, items []T) ([]T, int, error) {
	page, err := p.page(cmd)
	if err != nil {
		return nil, 0, err
	}
	total := len(items)
	start := page.Offset
	if start > total {
		start = total
	}
	end := start + page.Limit
	if end > total {
		end = total
	}
	return items[start:end], total, nil
}

func parseListPaginationArgs(cmd *cobra.Command, args []string, limit, offset *int) error {
	if len(args) == 0 {
		return nil
	}
	if len(args)%2 != 0 {
		return fmt.Errorf("unexpected list argument %q; use --limit/--offset or `limit <n>`/`offset <n>`", args[len(args)-1])
	}
	for i := 0; i < len(args); i += 2 {
		name := args[i]
		value, err := strconv.Atoi(args[i+1])
		if err != nil {
			return fmt.Errorf("%s must be an integer, got %q", name, args[i+1])
		}
		switch name {
		case "limit":
			if cmd.Flags().Changed("limit") {
				return fmt.Errorf("limit specified more than once")
			}
			*limit = value
		case "offset":
			if cmd.Flags().Changed("offset") {
				return fmt.Errorf("offset specified more than once")
			}
			*offset = value
		default:
			return fmt.Errorf("unknown list argument %q; use --limit/--offset or `limit <n>`/`offset <n>`", name)
		}
	}
	return nil
}

type listPageOutput struct {
	Items      any  `json:"items" yaml:"items"`
	Count      int  `json:"count" yaml:"count"`
	Total      int  `json:"total" yaml:"total"`
	Limit      int  `json:"limit" yaml:"limit"`
	Offset     int  `json:"offset" yaml:"offset"`
	NextOffset *int `json:"next_offset,omitempty" yaml:"next_offset,omitempty"`
}

func writeListPage(cmd *cobra.Command, g *Globals, items any, fields []string, total, limit, offset int, noun string) error {
	shown := listLength(items)
	if limit <= 0 {
		limit = byteplus.DefaultListLimit
	}
	metadata := (pagination.Page{Limit: limit, Offset: offset}).Metadata(shown, total)
	if g.Writer().Format == "json" || g.Writer().Format == "yaml" {
		return g.Writer().WriteItem(listPageOutput{
			Items: items, Count: shown, Total: total, Limit: limit, Offset: offset, NextOffset: metadata.NextOffset,
		}, nil)
	}
	if err := g.Writer().WriteList(items, fields); err != nil {
		return err
	}
	if g.Writer().Format == "csv" || g.Writer().Format == "tsv" {
		return nil
	}
	if metadata.NextOffset == nil {
		return nil
	}
	remaining := total - offset - shown
	summary := fmt.Sprintf("Showing %d of %d %s (offset=%d, limit=%d). %d remaining; use --offset %d --limit %d to fetch the next page",
		shown, total, noun, offset, limit, remaining, *metadata.NextOffset, limit)
	fmt.Fprintln(cmd.OutOrStdout(), summary+".")
	return nil
}

func writeListSummary(cmd *cobra.Command, g *Globals, items any, fields []string, total *int, noun string) error {
	count := listLength(items)
	if g.Writer().Format == "json" || g.Writer().Format == "yaml" {
		return g.Writer().WriteItem(struct {
			Items any  `json:"items" yaml:"items"`
			Count int  `json:"count" yaml:"count"`
			Total *int `json:"total,omitempty" yaml:"total,omitempty"`
		}{Items: items, Count: count, Total: total}, nil)
	}
	if g.Writer().Format == "csv" || g.Writer().Format == "tsv" {
		return g.Writer().WriteList(items, fields)
	}
	if total == nil {
		fmt.Fprintf(cmd.OutOrStdout(), "Showing %d %s.\n", count, noun)
	} else {
		fmt.Fprintf(cmd.OutOrStdout(), "Showing %d of %d %s.\n", count, *total, noun)
	}
	return g.Writer().WriteList(items, fields)
}

func listLength(items any) int {
	value := reflect.ValueOf(items)
	if value.IsValid() && (value.Kind() == reflect.Slice || value.Kind() == reflect.Array) {
		return value.Len()
	}
	return 0
}
