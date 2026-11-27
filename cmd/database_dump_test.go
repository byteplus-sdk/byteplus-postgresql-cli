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
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// writeFakePgDump installs a fake pg_dump on PATH that records its argv and
// writes a recognizable dump body, so db dump/pull can be exercised end to end
// without a PostgreSQL client or server.
func writeFakePgDump(t *testing.T) (argsFile string) {
	t.Helper()
	dir := t.TempDir()
	argsFile = filepath.Join(dir, "argv.txt")
	script := `#!/bin/sh
printf '%s\n' "$@" > "` + argsFile + `"
if [ "$1" = "--version" ]; then
  echo "pg_dump (PostgreSQL) 18.4"
  exit 0
fi
out=""
prev=""
for arg in "$@"; do
  if [ "$prev" = "--file" ]; then out="$arg"; fi
  prev="$arg"
done
if [ -n "$out" ]; then
  printf -- '-- fake dump\n' > "$out"
else
  printf -- '-- fake dump\n'
fi
`
	bin := filepath.Join(dir, "pg_dump")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return argsFile
}

func newDumpTestCmd(t *testing.T, output string) (*cobra.Command, *strings.Builder) {
	t.Helper()
	cmd := &cobra.Command{}
	var out strings.Builder
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetContext(withGlobals(context.Background(), &Globals{Output: output}))
	return cmd, &out
}

func TestDBDumpExecutesPgDumpWithTargetURL(t *testing.T) {
	argsFile := writeFakePgDump(t)
	cmd, out := newDumpTestCmd(t, "table")
	target := databaseTarget{url: "postgresql://user:pass@host:5432/aidb"}
	if err := runDBDump(cmd, target, dbDumpOptions{}); err != nil {
		t.Fatalf("db dump error = %v", err)
	}
	argv, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	got := string(argv)
	if !strings.Contains(got, "--no-password") || !strings.Contains(got, "--dbname") {
		t.Fatalf("pg_dump argv = %q", got)
	}
	if !strings.Contains(got, "postgresql://user:pass@host:5432/aidb") {
		t.Fatalf("pg_dump argv lost the target URL: %q", got)
	}
	if !strings.Contains(out.String(), "-- fake dump") {
		t.Fatalf("dump output = %q", out.String())
	}
}

func TestDBDumpPassesModeAndFileFlags(t *testing.T) {
	cases := []struct {
		name string
		opts dbDumpOptions
		want string
	}{
		{"data-only", dbDumpOptions{dataOnly: true}, "--data-only"},
		{"schema-only", dbDumpOptions{schemaOnly: true}, "--schema-only"},
		{"roles-only", dbDumpOptions{rolesOnly: true}, "--roles-only"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			argsFile := writeFakePgDump(t)
			outFile := filepath.Join(t.TempDir(), "dump.sql")
			tt.opts.file = outFile
			cmd, _ := newDumpTestCmd(t, "table")
			target := databaseTarget{url: "postgresql://user:pass@host:5432/aidb"}
			if err := runDBDump(cmd, target, tt.opts); err != nil {
				t.Fatalf("db dump error = %v", err)
			}
			argv, err := os.ReadFile(argsFile)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(argv), tt.want) {
				t.Fatalf("pg_dump argv missing %s: %q", tt.want, string(argv))
			}
			body, err := os.ReadFile(outFile)
			if err != nil {
				t.Fatalf("dump file was not written: %v", err)
			}
			if !strings.Contains(string(body), "-- fake dump") {
				t.Fatalf("dump file body = %q", string(body))
			}
		})
	}
}

func TestDBDumpDryRunDoesNotExecute(t *testing.T) {
	argsFile := writeFakePgDump(t)
	cmd, out := newDumpTestCmd(t, "table")
	target := databaseTarget{url: "postgresql://user:pass@host:5432/aidb"}
	if err := runDBDump(cmd, target, dbDumpOptions{dryRun: true}); err != nil {
		t.Fatalf("db dump --dry-run error = %v", err)
	}
	if _, err := os.Stat(argsFile); !os.IsNotExist(err) {
		t.Fatalf("--dry-run executed pg_dump; argv file exists: %v", err)
	}
	if !strings.Contains(out.String(), "pg_dump") || !strings.Contains(out.String(), "--dbname") {
		t.Fatalf("dry-run output = %q", out.String())
	}
}

func TestDBDumpRejectsConflictingModes(t *testing.T) {
	cmd, _ := newDumpTestCmd(t, "table")
	target := databaseTarget{url: "postgresql://user:pass@host:5432/aidb"}
	err := runDBDump(cmd, target, dbDumpOptions{dataOnly: true, schemaOnly: true})
	if err == nil || !strings.Contains(err.Error(), "mutually exclusive") {
		t.Fatalf("error = %v, want a mode conflict error", err)
	}
}

func TestDBPullWritesSchemaOnlyDump(t *testing.T) {
	argsFile := writeFakePgDump(t)
	outFile := filepath.Join(t.TempDir(), "schema.sql")
	cmd, _ := newDumpTestCmd(t, "table")
	target := databaseTarget{url: "postgresql://user:pass@host:5432/aidb"}
	if err := runDBPull(cmd, target, outFile); err != nil {
		t.Fatalf("db pull error = %v", err)
	}
	argv, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(argv), "--schema-only") {
		t.Fatalf("pg_dump argv missing --schema-only: %q", string(argv))
	}
	body, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("schema file was not written: %v", err)
	}
	if !strings.Contains(string(body), "-- fake dump") {
		t.Fatalf("schema file body = %q", string(body))
	}
}

func TestDBDumpDryRunMasksPasswordByDefault(t *testing.T) {
	cmd, out := newDumpTestCmd(t, "table")
	target := databaseTarget{url: "postgresql://user:sup3rs3cret@host:5432/aidb"}
	if err := runDBDump(cmd, target, dbDumpOptions{dryRun: true}); err != nil {
		t.Fatalf("db dump --dry-run error = %v", err)
	}
	if strings.Contains(out.String(), "sup3rs3cret") {
		t.Fatalf("dry-run output leaked the password: %q", out.String())
	}
	if !strings.Contains(out.String(), "*****") {
		t.Fatalf("dry-run output should carry a masked password: %q", out.String())
	}
}

func TestDBDumpDryRunRevealPrintsPassword(t *testing.T) {
	cmd, out := newDumpTestCmd(t, "table")
	target := databaseTarget{url: "postgresql://user:sup3rs3cret@host:5432/aidb"}
	if err := runDBDump(cmd, target, dbDumpOptions{dryRun: true, reveal: true}); err != nil {
		t.Fatalf("db dump --dry-run --reveal error = %v", err)
	}
	if !strings.Contains(out.String(), "sup3rs3cret") {
		t.Fatalf("--reveal must print the real password: %q", out.String())
	}
}

func TestDBDumpRejectsMaskingFlagsWithoutDryRun(t *testing.T) {
	for _, opts := range []dbDumpOptions{{reveal: true}, {masked: true}} {
		cmd, _ := newDumpTestCmd(t, "table")
		target := databaseTarget{url: "postgresql://user:pass@host:5432/aidb"}
		err := runDBDump(cmd, target, opts)
		if err == nil || !strings.Contains(err.Error(), "can only be used with --dry-run") {
			t.Fatalf("error = %v, want dry-run requirement", err)
		}
	}
}

func TestDBDumpRejectsRevealAndMaskedTogether(t *testing.T) {
	cmd, _ := newDumpTestCmd(t, "table")
	target := databaseTarget{url: "postgresql://user:pass@host:5432/aidb"}
	err := runDBDump(cmd, target, dbDumpOptions{dryRun: true, reveal: true, masked: true})
	if err == nil || !strings.Contains(err.Error(), "cannot be combined") {
		t.Fatalf("error = %v, want conflict error", err)
	}
}
