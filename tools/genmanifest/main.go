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

// Command genmanifest regenerates capability-manifest.json from the CLI
// command tree. Run it via `make manifest` after adding or changing a command.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	cli "github.com/byteplus-sdk/byteplus-postgresql-cli/cmd"
)

func main() {
	root := cli.NewRootCommand(cli.DefaultProviderContext())
	manifest := cli.BuildManifest(root)
	body, err := cli.EncodeManifest(manifest)
	if err != nil {
		fmt.Fprintln(os.Stderr, "encode manifest:", err)
		os.Exit(1)
	}

	path, err := manifestPath()
	if err != nil {
		fmt.Fprintln(os.Stderr, "locate manifest:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "write manifest:", err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s (%d commands)\n", path, len(manifest.Commands))
}

// manifestPath resolves capability-manifest.json relative to this source file,
// so the generator works from any working directory.
func manifestPath() (string, error) {
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("cannot locate generator source")
	}
	return filepath.Join(filepath.Dir(source), "..", "..", cli.ManifestPathHint), nil
}
