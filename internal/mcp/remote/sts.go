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
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

type stsContextKey struct{}

// STSCredentialsFromContext returns the credentials resolved for this request.
func STSCredentialsFromContext(ctx context.Context) *STSCredentials {
	value, _ := ctx.Value(stsContextKey{}).(*STSCredentials)
	return value
}

func withSTSCredentials(ctx context.Context, value *STSCredentials) context.Context {
	return context.WithValue(ctx, stsContextKey{}, value)
}

var errDependencyUnavailable = errors.New("oauth dependency unavailable")

func isDependencyUnavailable(err error) bool {
	return errors.Is(err, errDependencyUnavailable)
}

// stsResolver turns an MCP access token into STS credentials, caching the result
// so concurrent tool calls on the same token do not re-exchange every time.
type stsResolver struct {
	store  Store
	signin SigninProvider
	issuer string
}

func newSTSResolver(opts HTTPOptions) stsResolver {
	return stsResolver{store: opts.OAuthStore, signin: opts.Signin, issuer: opts.Issuer}
}

// resolve returns cached credentials when they are still usable, otherwise it
// takes the distributed lock, re-checks the cache, and performs one exchange.
func (r stsResolver) resolve(ctx context.Context, accessToken string, token *Token) (*STSCredentials, error) {
	if cached, err, ok := r.cachedCredentials(ctx, accessToken); err != nil {
		return nil, err
	} else if ok {
		return cached, nil
	}
	locked, unlock, err := r.store.TryLock(ctx, "sts:"+hashSecret(accessToken), 15*time.Second)
	if err != nil {
		return nil, fmt.Errorf("%w: acquire STS lock: %v", errDependencyUnavailable, err)
	}
	if !locked {
		if cached, _, ok := r.cachedCredentials(ctx, accessToken); ok {
			return cached, nil
		}
		return nil, fmt.Errorf("%w: STS lock busy", errDependencyUnavailable)
	}
	logEvent(ctx, "sts", "resolve_credentials", "distributed_lock", "acquired", map[string]any{
		"token_hash": fingerprint(accessToken),
	})
	defer unlock()

	// Another instance may have populated the cache while we waited for the lock.
	if cached, err, ok := r.cachedCredentials(ctx, accessToken); err != nil {
		return nil, err
	} else if ok {
		return cached, nil
	}
	credentials, err := r.exchange(ctx, accessToken, token)
	if err != nil {
		return nil, err
	}
	r.cache(ctx, accessToken, credentials)
	return credentials, nil
}

// cachedCredentials reads the STS cache. Credentials expiring within 30 seconds
// are treated as absent to avoid mid-call expiry. A store failure is a
// dependency outage, not a cache miss, so callers can surface 503.
func (r stsResolver) cachedCredentials(ctx context.Context, accessToken string) (*STSCredentials, error, bool) {
	cached, ok, err := r.store.GetSTSCredentials(ctx, accessToken)
	if err != nil {
		return nil, fmt.Errorf("%w: read STS cache: %v", errDependencyUnavailable, err), false
	}
	if !ok || !cached.ExpiredTime.After(time.Now().Add(30*time.Second)) {
		logEvent(ctx, "sts", "resolve_credentials", "cache", "miss", map[string]any{
			"token_hash": fingerprint(accessToken),
		})
		return nil, nil, false
	}
	logEvent(ctx, "sts", "resolve_credentials", "cache", "hit", map[string]any{
		"token_hash":        fingerprint(accessToken),
		"remaining_seconds": int64(time.Until(cached.ExpiredTime).Seconds()),
	})
	return cached, nil, true
}

// exchange performs the Signin token exchange, optionally asserting an actor
// token so the STS provider can attribute the call to this MCP server. When the
// stored Signin access token is no longer usable it refreshes the upstream
// session and retries once, so an expired Signin token does not force the user
// through authorization again.
func (r stsResolver) exchange(ctx context.Context, accessToken string, token *Token) (*STSCredentials, error) {
	if token.SigninToken == "" {
		return nil, errors.New("MCP token has no Signin subject token")
	}
	credentials, err := r.exchangeOnce(ctx, accessToken, token)
	if err == nil {
		return credentials, nil
	}
	// Only renew the upstream session when the Signin token is actually stale.
	// Refreshing on every exchange error would turn a transient Signin failure
	// into an extra upstream request without fixing anything.
	if token.SigninRefreshToken == "" || !signinTokenStale(token, err) {
		return nil, err
	}
	refreshed, refreshErr := r.signin.Refresh(ctx, token.SigninRefreshToken)
	if refreshErr != nil {
		logEvent(ctx, "sts", "resolve_credentials", "signin_refresh", "error", map[string]any{
			"token_hash":     fingerprint(accessToken),
			"error_category": "signin_refresh",
			"error_kind":     errorKind(refreshErr),
			"error_detail":   errorDetail(refreshErr),
		})
		return nil, fmt.Errorf("%w (signin refresh also failed: %v)", err, refreshErr)
	}
	r.persistSigninTokens(ctx, accessToken, token, refreshed)
	logEvent(ctx, "sts", "resolve_credentials", "signin_refresh", "success", map[string]any{
		"token_hash": fingerprint(accessToken),
	})
	return r.exchangeOnce(ctx, accessToken, token)
}

// persistSigninTokens stores the renewed upstream session on the MCP token so
// later tool calls reuse it instead of refreshing again.
func (r stsResolver) persistSigninTokens(ctx context.Context, accessToken string, token *Token, refreshed SigninTokens) {
	token.SigninToken = refreshed.AccessToken
	if refreshed.RefreshToken != "" {
		token.SigninRefreshToken = refreshed.RefreshToken
	}
	token.SigninExpiresAt = refreshed.ExpiresAt
	if err := r.store.UpdateSigninSession(ctx, token); err != nil {
		logEvent(ctx, "sts", "resolve_credentials", "signin_refresh", "persist_error", map[string]any{
			"token_hash":     fingerprint(accessToken),
			"error_category": "store",
		})
	}
}

func (r stsResolver) exchangeOnce(ctx context.Context, accessToken string, token *Token) (*STSCredentials, error) {
	actorToken, err := r.actorToken()
	if err != nil {
		return nil, err
	}
	credentials, err := r.signin.ExchangeSTS(ctx, token.SigninToken, actorToken)
	if err != nil {
		logEvent(ctx, "sts", "resolve_credentials", "token_exchange", "error", map[string]any{
			"token_hash":     fingerprint(accessToken),
			"error_category": "signin_token_exchange",
			"error_kind":     errorKind(err),
			"error_detail":   errorDetail(err),
		})
		return nil, err
	}
	if credentials == nil || credentials.AccessKeyID == "" || credentials.SecretAccessKey == "" {
		return nil, errors.New("STS exchange returned incomplete credentials")
	}
	if credentials.ExpiredTime.IsZero() {
		credentials.ExpiredTime = time.Now().Add(15 * time.Minute)
	}
	return credentials, nil
}

func (r stsResolver) actorToken() (string, error) {
	actor, ok := r.signin.(ActorTokenProvider)
	if !ok {
		return "", nil
	}
	// Signin verifies the actor JWT at its token endpoint, so that endpoint is
	// the audience. Our own issuer is the MCP AS URL and would be rejected.
	audience := r.issuer + "/oauth/token"
	if provider, ok := r.signin.(ActorAudienceProvider); ok {
		audience = provider.ActorAudience()
	}
	return actor.ActorToken(audience)
}

// signinTokenStale reports whether the exchange failure can be explained by an
// expired upstream Signin session, either from the recorded expiry or from an
// error the Signin token endpoint classifies as an expired grant.
func signinTokenStale(token *Token, err error) bool {
	if !token.SigninExpiresAt.IsZero() && time.Now().After(token.SigninExpiresAt) {
		return true
	}
	detail := strings.ToLower(errorDetail(err))
	for _, marker := range []string{"expired", "invalid_grant", "invalid_token"} {
		if strings.Contains(detail, marker) {
			return true
		}
	}
	return false
}

// cache stores credentials only when they still have usable lifetime left.
func (r stsResolver) cache(ctx context.Context, accessToken string, credentials *STSCredentials) {
	logEvent(ctx, "sts", "resolve_credentials", "token_exchange", "success", map[string]any{
		"token_hash":        fingerprint(accessToken),
		"remaining_seconds": int64(time.Until(credentials.ExpiredTime).Seconds()),
	})
	ttl := time.Until(credentials.ExpiredTime.Add(-30 * time.Second))
	if ttl <= 0 {
		return
	}
	if err := r.store.SaveSTSCredentials(ctx, accessToken, credentials, ttl); err != nil {
		logEvent(ctx, "sts", "resolve_credentials", "cache_write", "error", map[string]any{
			"token_hash":     fingerprint(accessToken),
			"error_category": "store",
		})
	}
}
