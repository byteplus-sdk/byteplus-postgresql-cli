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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const (
	DefaultRegistry    = "https://registry.npmjs.org"
	DefaultPackageName = "@byteplus-postgresql/cli"
)

type Options struct {
	HTTPClient  *http.Client
	Registry    string
	PackageName string
}

type Client struct {
	httpClient  *http.Client
	registry    string
	packageName string
}

func NewClient(options Options) *Client {
	httpClient := options.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	registry := strings.TrimRight(strings.TrimSpace(options.Registry), "/")
	if registry == "" {
		registry = DefaultRegistry
	}
	packageName := strings.TrimSpace(options.PackageName)
	if packageName == "" {
		packageName = DefaultPackageName
	}
	return &Client{
		httpClient:  httpClient,
		registry:    registry,
		packageName: packageName,
	}
}

func (c *Client) GetLatestVersion(ctx context.Context) (string, error) {
	if c == nil || c.httpClient == nil {
		return "", errors.New("release client is not configured")
	}
	endpoint := c.registry + "/" + url.PathEscape(c.packageName) + "/latest"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("creating release request: %w", err)
	}
	response, err := c.httpClient.Do(request)
	if err != nil {
		return "", fmt.Errorf("checking latest release: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("checking latest release: registry returned %s", response.Status)
	}

	var payload struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return "", fmt.Errorf("decoding latest release: %w", err)
	}
	version := strings.TrimSpace(payload.Version)
	if version == "" {
		return "", errors.New("registry returned an empty latest version")
	}
	return NormalizeVersion(version), nil
}
