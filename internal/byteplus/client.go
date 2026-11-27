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

// Package byteplus wraps the BytePlus AIDAP OpenAPI SDK for the PostgreSQL
// engine. BytePlus's AIDAP platform hosts multiple engines (Supabase,
// PostgreSQL, veDB MySQL) behind one control-plane API; this package speaks the
// Action-based AIDAP gateway (projects / workspaces / branches), filtering every
// listing to EngineType=PostgreSQL and creating PostgreSQL_17 workspaces.
//
// Every exported method on Client corresponds to one AIDAP Action, invoked
// through the SDK's universal client so the request/response envelope
// ({"ResponseMetadata":..,"Result":..}) is signed with AK/SK and unwrapped into
// the locally-shaped, JSON-tagged structs this package defines. Errors from the
// gateway are passed through with fmt.Errorf("...: %w") so the caller prints the
// gateway's own message rather than a fabricated one (错误透传).
package byteplus

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"

	sdk "github.com/byteplus-sdk/byteplus-go-sdk-v2/byteplus"
	"github.com/byteplus-sdk/byteplus-go-sdk-v2/byteplus/byteplusquery"
	"github.com/byteplus-sdk/byteplus-go-sdk-v2/byteplus/client"
	"github.com/byteplus-sdk/byteplus-go-sdk-v2/byteplus/client/metadata"
	"github.com/byteplus-sdk/byteplus-go-sdk-v2/byteplus/corehandlers"
	"github.com/byteplus-sdk/byteplus-go-sdk-v2/byteplus/credentials"
	"github.com/byteplus-sdk/byteplus-go-sdk-v2/byteplus/custom"
	"github.com/byteplus-sdk/byteplus-go-sdk-v2/byteplus/endpoints"
	"github.com/byteplus-sdk/byteplus-go-sdk-v2/byteplus/request"
	"github.com/byteplus-sdk/byteplus-go-sdk-v2/byteplus/session"
	"github.com/byteplus-sdk/byteplus-go-sdk-v2/byteplus/signer/byteplussign"
	"github.com/byteplus-sdk/byteplus-go-sdk-v2/service/aidap"
	"github.com/byteplus-sdk/byteplus-go-sdk-v2/service/iam20210801"
	"github.com/byteplus-sdk/byteplus-go-sdk-v2/service/sts"
	"github.com/byteplus-sdk/byteplus-go-sdk-v2/service/vpc"
)

const managementAPIRequestTimeout = 60 * time.Second

// Client wraps the BytePlus AIDAP SDK. Every exported method corresponds to
// one AIDAP Action (see workspaces.go, branches.go). Actions are invoked through
// the strongly-typed aidap service client, which signs with AK/SK and decodes
// the gateway's Result envelope into the SDK's generated structs; mapXxx helpers
// then translate those into the locally-shaped, JSON-tagged structs this package
// exposes to the command layer.
type Client struct {
	cfg     Config
	aidap   *aidap.AIDAP
	iam     *iam20210801.IAM20210801
	sts     *sts.STS
	vpc     *vpc.VPC
	session *session.Session
}

// NewClient builds a client from a resolved AK/SK Config. It returns an error
// rather than panicking so callers on the command path can surface a friendly
// message.
func NewClient(cfg Config) (*Client, error) {
	creds := credentials.NewStaticCredentials(cfg.AccessKeyID, cfg.SecretAccessKey, cfg.SessionToken)
	region := cfg.Region
	if region == "" {
		region = DefaultRegion
	}
	sdkConfig := sdk.NewConfig().
		WithCredentials(creds).
		WithRegion(region).
		WithHTTPClient(&http.Client{Timeout: managementAPIRequestTimeout, Transport: newTransport()})
	if cfg.Endpoint != "" {
		sdkConfig.WithEndpoint(cfg.Endpoint)
	} else {
		sdkConfig.WithEndpointResolver(endpoints.NewStandardEndpointResolver())
	}
	applyRequestHooks(sdkConfig, cfg)
	sess, err := session.NewSession(sdkConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to build BytePlus AIDAP client: %w", err)
	}
	// IAM is a global service (iam.byteplusapi.com) reached over its own host.
	// Sharing the AIDAP session would send ListProjects to the AIDAP gateway,
	// which only serves AIDAP Actions.
	iamSession, err := serviceSession(creds, region, cfg.IAMEndpoint, cfg.Endpoint, "IAM", func(c *sdk.Config) {
		applyRequestHooks(c, cfg)
	})
	if err != nil {
		return nil, err
	}
	vpcSession, err := serviceSession(creds, region, cfg.VPCEndpoint, cfg.Endpoint, "VPC")
	if err != nil {
		return nil, err
	}
	stsSession, err := serviceSession(creds, region, cfg.STSEndpoint, cfg.Endpoint, "STS")
	if err != nil {
		return nil, err
	}
	return &Client{
		cfg:     cfg,
		aidap:   aidap.New(sess),
		iam:     iam20210801.New(iamSession),
		sts:     sts.New(stsSession),
		vpc:     vpc.New(vpcSession),
		session: sess,
	}, nil
}

// applyRequestHooks installs the cross-cutting request decorations every AIDAP
// call needs: the traffic-source header and, for Signin-issued STS, the
// callerService body field the gateway matches against the token's scope.
func applyRequestHooks(sdkConfig *sdk.Config, cfg Config) {
	applyRequestSourceHook(sdkConfig)
	if cfg.CallerService == "" {
		return
	}
	callerService := cfg.CallerService
	sdkConfig.WithExtraHttpJsonBody(func(_ context.Context, input *map[string]interface{}, _ custom.RequestMetadata) {
		if *input == nil {
			*input = map[string]interface{}{}
		}
		(*input)["callerService"] = callerService
	})
}

// applyRequestSourceHook stamps the attribution headers. It applies to every
// service this client talks to, so IAM traffic is attributable too.
func applyRequestSourceHook(sdkConfig *sdk.Config) {
	source := requestSource
	version := requestSourceVersion
	userAgent := UserAgent()
	sdkConfig.WithExtendHttpRequest(func(_ context.Context, req *http.Request) {
		req.Header.Set(HeaderFrom, source)
		if version != "" {
			req.Header.Set(HeaderFromVersion, version)
		}
		req.Header.Set(HeaderSinlarSource, SinlarSource())
		req.Header.Set(HeaderUserAgent, userAgent)
	})
}

// serviceSession builds a session for a service that has its own host (iam,
// vpc, sts). Each service accepts its own explicit endpoint. The AIDAP endpoint
// is only reused when it is loopback, which keeps local all-service test stubs
// possible without guessing production or BOE hostnames.
func serviceSession(creds *credentials.Credentials, region, endpoint, aidapEndpoint, name string, configure ...func(*sdk.Config)) (*session.Session, error) {
	sdkConfig := sdk.NewConfig().
		WithCredentials(creds).
		WithRegion(region).
		WithHTTPClient(&http.Client{Timeout: managementAPIRequestTimeout, Transport: newTransport()})
	if endpoint = strings.TrimSpace(endpoint); endpoint != "" {
		sdkConfig.WithEndpoint(endpoint)
	} else if local := localServiceEndpoint(aidapEndpoint); local != "" {
		sdkConfig.WithEndpoint(local)
	} else {
		sdkConfig.WithEndpointResolver(endpoints.NewStandardEndpointResolver())
	}
	for _, apply := range configure {
		apply(sdkConfig)
	}
	sess, err := session.NewSession(sdkConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to build BytePlus %s client: %w", name, err)
	}
	return sess, nil
}

// localServiceEndpoint keeps local all-service stubs usable in tests.
// Config.Endpoint and configure set --endpoint otherwise mean an AIDAP
// endpoint, including private and BOE gateways, and must not be reused by IAM,
// VPC, or STS.
func localServiceEndpoint(endpoint string) string {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return ""
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	host := parsed.Hostname()
	ip := net.ParseIP(host)
	if host == "localhost" || ip != nil && ip.IsLoopback() {
		return endpoint
	}
	return ""
}

func NewClientFromContext(ctx context.Context) (*Client, error) {
	cfg, err := ResolveConfig(ctx)
	if err != nil {
		return nil, err
	}
	return NewClient(cfg)
}

func (c *Client) callAIDAPUniversal(ctx context.Context, action string, input, output interface{}) error {
	if input == nil {
		input = &map[string]interface{}{}
	} else if reflect.TypeOf(input).Kind() != reflect.Ptr {
		return fmt.Errorf("input is not pointer")
	}
	if output == nil {
		output = &map[string]interface{}{}
	} else if reflect.TypeOf(output).Kind() != reflect.Ptr {
		return fmt.Errorf("output is not pointer")
	}

	config := c.session.ClientConfig(aidap.ServiceName)
	sdkClient := client.New(
		*config.Config,
		metadata.ClientInfo{
			SigningName:   config.SigningName,
			SigningRegion: config.SigningRegion,
			Endpoint:      config.Endpoint,
			APIVersion:    "2025-10-01",
			ServiceName:   aidap.ServiceName,
			ServiceID:     aidap.ServiceName,
		},
		config.Handlers,
	)
	sdkClient.Handlers.Build.PushBackNamed(corehandlers.SDKVersionUserAgentHandler)
	sdkClient.Handlers.Sign.PushBackNamed(byteplussign.SignRequestHandler)
	sdkClient.Handlers.Build.PushBackNamed(byteplusquery.BuildHandler)
	sdkClient.Handlers.Unmarshal.PushBackNamed(byteplusquery.UnmarshalHandler)
	sdkClient.Handlers.UnmarshalMeta.PushBackNamed(byteplusquery.UnmarshalMetaHandler)
	sdkClient.Handlers.UnmarshalError.PushBackNamed(byteplusquery.UnmarshalErrorHandler)

	req := sdkClient.NewRequest(&request.Operation{
		HTTPMethod: "POST",
		HTTPPath:   "/",
		Name:       action,
	}, input, output)
	req.HTTPRequest.Header.Set("Content-Type", "application/json")
	req.SetContext(ctx)
	return req.Send()
}

// GatewayKnowsRegion reports whether the aidap service resolves for a region.
func GatewayKnowsRegion(region string) bool {
	return ValidateRegion(region) == nil
}

func newTransport() http.RoundTripper {
	return &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialIPv4First,
		ForceAttemptHTTP2:     false,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: managementAPIRequestTimeout,
		ExpectContinueTimeout: 1 * time.Second,
	}
}

func dialIPv4First(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("failed to split address %q: %w", address, err)
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil {
		return nil, fmt.Errorf("invalid port %q: %w", port, err)
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	addrs = sortIPv4First(addrs)
	dialer := net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	var lastErr error
	for _, addr := range addrs {
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(addr.IP.String(), strconv.Itoa(portNumber)))
		if err == nil {
			return conn, nil
		}
		lastErr = err
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return dialer.DialContext(ctx, network, address)
}

func sortIPv4First(addrs []net.IPAddr) []net.IPAddr {
	sorted := append([]net.IPAddr(nil), addrs...)
	for i := 0; i < len(sorted); i++ {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[i].IP.To4() == nil && sorted[j].IP.To4() != nil {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}
	return sorted
}

// Pointer/value helpers bridge between the SDK's pointer-heavy request and
// response structs and the plain-value structs this package exposes.

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func intValue(value *int32) int {
	if value == nil {
		return 0
	}
	return int(*value)
}

func int64Value(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

func floatValue(value *float64) float64 {
	if value == nil {
		return 0
	}
	return *value
}

func boolValue(value *bool) bool {
	return value != nil && *value
}

func stringSlicePointers(values []string) []*string {
	result := make([]*string, len(values))
	for i := range values {
		result[i] = &values[i]
	}
	return result
}

func stringPointersValue(values []*string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value != nil {
			result = append(result, *value)
		}
	}
	return result
}
