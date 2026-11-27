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

	"github.com/spf13/cobra"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/diagnose"
)

type advisorFinding = diagnose.Finding
type advisorReport = diagnose.Report
type advisorSummary = diagnose.Summary
type advisorCheck = diagnose.Check

var advisorChecks = diagnose.AdvisorChecks

func runDatabaseAdvisors(cmd *cobra.Command, target databaseTarget, format string) error {
	connectionURL, _, err := resolveDatabaseTarget(cmd, target)
	if err != nil {
		return err
	}
	db, err := openPostgresDB("pgx", connectionURL)
	if err != nil {
		return fmt.Errorf("open PostgreSQL connection: %w", err)
	}
	defer db.Close()
	if err := db.PingContext(cmd.Context()); err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	return writeAdvisorReport(cmd, diagnose.RunAdvisors(cmd.Context(), db), format)
}

func writeAdvisorReport(cmd *cobra.Command, report advisorReport, format string) error {
	writer := fromCtx(cmd).Writer()
	writer.Out = cmd.OutOrStdout()
	if format == "unaligned" {
		for _, finding := range report.Findings {
			fmt.Fprintf(cmd.OutOrStdout(), "%s|%s|%s|%s|%s\n",
				finding.Severity, finding.Category, finding.Object, finding.Message, finding.Remediation)
		}
		return nil
	}
	if format == "json" || format == "yaml" {
		return writer.WriteItem(report, nil)
	}
	fields := []string{"Severity", "Category", "Object", "Message", "Remediation"}
	return writer.WriteList(report.Findings, fields)
}
