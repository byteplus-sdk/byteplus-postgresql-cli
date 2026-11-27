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
	"fmt"
	"strings"

	"github.com/byteplus-sdk/byteplus-go-sdk-v2/byteplus/endpoints"
	"github.com/byteplus-sdk/byteplus-go-sdk-v2/service/aidap"
)

type Provider string

const (
	ProviderBytePlus Provider = "byteplus"
)

type ProviderSpec struct {
	Provider        Provider
	DisplayName     string
	DefaultRegion   string
	ConsoleEndpoint string
	ConfigDir       string
	EnvPrefix       string
	AIDAPEndpoint   func(string) string
}

var providerSpecs = map[Provider]ProviderSpec{
	ProviderBytePlus: {
		Provider:        ProviderBytePlus,
		DisplayName:     "BytePlus",
		DefaultRegion:   "ap-southeast-1",
		ConsoleEndpoint: "https://signin.byteplus.com",
		ConfigDir:       ".byteplus",
		EnvPrefix:       "BYTEPLUS",
		AIDAPEndpoint: func(region string) string {
			return "https://aidap." + strings.TrimSpace(region) + ".byteplusapi.com"
		},
	},
}

func (p Provider) String() string { return string(p) }

func ProviderSpecFor(provider Provider) (ProviderSpec, error) {
	spec, ok := providerSpecs[provider]
	if !ok {
		return ProviderSpec{}, fmt.Errorf("unsupported provider %q", provider)
	}
	return spec, nil
}

func ProviderForRegion(region string) (Provider, error) {
	region = strings.TrimSpace(region)
	if region == "" {
		return ProviderBytePlus, nil
	}
	if _, err := endpoints.NewStandardEndpointResolver().EndpointFor(aidap.ServiceName, region); err != nil {
		return "", fmt.Errorf("unsupported BytePlus region %q: %w", region, err)
	}
	return ProviderBytePlus, nil
}

func ValidateProviderRegion(provider Provider, region string) error {
	region = strings.TrimSpace(region)
	if region == "" {
		return fmt.Errorf("region cannot be empty")
	}
	switch provider {
	case ProviderBytePlus:
		if _, err := endpoints.NewStandardEndpointResolver().EndpointFor(aidap.ServiceName, region); err != nil {
			return fmt.Errorf("invalid BytePlus region %q: %w", region, err)
		}
		return nil
	default:
		return fmt.Errorf("unsupported provider %q", provider)
	}
}

func ProviderForConfig(provider, region string) (Provider, error) {
	if strings.TrimSpace(provider) != "" {
		p := Provider(strings.ToLower(strings.TrimSpace(provider)))
		if _, err := ProviderSpecFor(p); err != nil {
			return "", err
		}
		if err := ValidateProviderRegion(p, region); err != nil {
			return "", err
		}
		return p, nil
	}
	return ProviderForRegion(region)
}
