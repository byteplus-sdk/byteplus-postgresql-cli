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

package remote

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

// Tests for the Signin client, the Actor JWT signer, and the JWKS endpoint.

func actorPrivateKeyPEM(t *testing.T, pkcs8 bool) []byte {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	var block pem.Block
	if pkcs8 {
		encoded, err := x509.MarshalPKCS8PrivateKey(key)
		require.NoError(t, err)
		block = pem.Block{Type: "PRIVATE KEY", Bytes: encoded}
	} else {
		block = pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}
	}
	return pem.EncodeToMemory(&block)
}

func TestActorSignerSupportsPKCS1AndPKCS8(t *testing.T) {
	for _, pkcs8 := range []bool{false, true} {
		signer, err := newActorSigner("https://actor.example", "mcp-agent", actorPrivateKeyPEM(t, pkcs8))
		require.NoError(t, err)
		token, err := signer.sign("https://signin.example/oauth/token")
		require.NoError(t, err)
		parsed, err := jwt.Parse(token, func(token *jwt.Token) (any, error) {
			require.Equal(t, "RS256", token.Method.Alg())
			require.Equal(t, actorKeyID, token.Header["kid"])
			return &signer.key.PublicKey, nil
		})
		require.NoError(t, err)
		require.True(t, parsed.Valid)
	}
}

func TestActorJWKSExposesSignerPublicKey(t *testing.T) {
	keyPEM := actorPrivateKeyPEM(t, true)
	signin, err := NewHTTPSignin("https://signin.example", "client", "secret", "openapi",
		"https://actor.example", "mcp-agent", keyPEM)
	require.NoError(t, err)

	auth := NewAuthorizationServer(HTTPOptions{
		Issuer: "https://mcp.example", OAuthStore: NewMemoryStore(), Signin: signin,
	})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/oauth/jwks", nil)
	auth.JWKS(recorder, request)
	require.Equal(t, http.StatusOK, recorder.Code)

	var payload struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			Use string `json:"use"`
			Alg string `json:"alg"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
	require.Len(t, payload.Keys, 1)
	key := payload.Keys[0]
	require.Equal(t, "RSA", key.Kty)
	require.Equal(t, actorKeyID, key.Kid)
	require.Equal(t, "sig", key.Use)
	require.Equal(t, "RS256", key.Alg)
	require.NotEmpty(t, key.N)
	require.NotEmpty(t, key.E)
	_, err = base64.RawURLEncoding.DecodeString(key.N)
	require.NoError(t, err)
	_, err = base64.RawURLEncoding.DecodeString(key.E)
	require.NoError(t, err)
}

// A successful token call must record the same upstream correlation id, so a
// working exchange can be traced on the Signin side too.
func TestSigninSuccessCapturesUpstreamRequestID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Tt-Logid", "20261104093420SUCCESSLOGID")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"{\"access_key_id\":\"AK\",\"secret_access_key\":\"SK\",\"session_token\":\"ST\"}","expires_in":900}`))
	}))
	defer server.Close()

	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	signin, err := NewHTTPSignin(server.URL, "client", "secret", "openapi", "https://actor.example", "mcp-agent", nil)
	require.NoError(t, err)

	ctx := withRequestLogContext(context.Background(), logger)
	credentials, err := signin.ExchangeSTS(ctx, "subject", "")
	require.NoError(t, err)
	require.Equal(t, "AK", credentials.AccessKeyID)

	var record map[string]any
	require.NoError(t, json.Unmarshal(output.Bytes(), &record))
	require.Equal(t, "success", record["status"])
	require.Equal(t, "signin_token", record["operation"])
	details, ok := record["details"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "20261104093420SUCCESSLOGID", details["upstream_request_id"])
	require.Equal(t, float64(900), details["expires_in_seconds"])
	require.Equal(t, "urn:ietf:params:oauth:grant-type:token-exchange", details["grant_type"])
}

// Signin returns its own correlation id on the response; it must reach both the
// returned error and a dedicated log field so upstream 500s can be traced.
func TestSigninFailureCapturesUpstreamRequestID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Tt-Logid", "20261104162150ABC123")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"server_error","error_description":"unexpected condition"}`))
	}))
	defer server.Close()

	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	signin, err := NewHTTPSignin(server.URL, "client", "secret", "openapi", "https://actor.example", "mcp-agent", nil)
	require.NoError(t, err)

	ctx := withRequestLogContext(context.Background(), logger)
	_, err = signin.ExchangeSTS(ctx, "subject", "")
	require.Error(t, err)
	require.Contains(t, err.Error(), "20261104162150ABC123")

	var record map[string]any
	require.NoError(t, json.Unmarshal(output.Bytes(), &record))
	require.Equal(t, "signin_token", record["operation"])
	details, ok := record["details"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "20261104162150ABC123", details["upstream_request_id"])
	require.Equal(t, float64(http.StatusInternalServerError), details["status_code"])
}

func TestActorTokenAudienceTargetsSigninTokenEndpoint(t *testing.T) {
	keyPEM := actorPrivateKeyPEM(t, true)
	signin, err := NewHTTPSignin("https://signin.example", "client", "secret", "openapi",
		"https://actor.example", "mcp-agent", keyPEM)
	require.NoError(t, err)
	require.Equal(t, "https://signin.example"+SigninTokenPath, signin.ActorAudience())

	resolver := newSTSResolver(HTTPOptions{Issuer: "https://mcp.example", Signin: signin})
	token, err := resolver.actorToken()
	require.NoError(t, err)

	claims := jwt.MapClaims{}
	_, _, err = jwt.NewParser().ParseUnverified(token, claims)
	require.NoError(t, err)
	require.Equal(t, "https://signin.example"+SigninTokenPath, claims["aud"])
}

func TestSigninAuthorizeURLUsesPKCEAndScope(t *testing.T) {
	signin, err := NewHTTPSignin("https://signin.example", "client", "secret", "openapi",
		"https://actor.example", "mcp-agent", nil)
	require.NoError(t, err)

	raw := signin.AuthorizeURL("https://mcp.example/signin/oauth/callback", "state-1", "challenge-1")
	require.Contains(t, raw, "https://signin.example"+SigninAuthorizePath+"?")
	require.Contains(t, raw, "code_challenge_method=S256")
	require.Contains(t, raw, "code_challenge=challenge-1")
	require.Contains(t, raw, "state=state-1")
	require.Contains(t, raw, "scope=openapi")
	require.Contains(t, raw, "client_id=client")
}
