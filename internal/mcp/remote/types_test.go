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
	"time"
)

// fakeSignin is the shared SigninProvider stub used by AS and RS tests.
type fakeSignin struct{}

func (fakeSignin) AuthorizeURL(_, state, _ string) string {
	return "https://signin.example/authorize?state=" + state
}
func (fakeSignin) ExchangeCode(context.Context, string, string, string) (SigninTokens, error) {
	return SigninTokens{AccessToken: "signin-token", Subject: "user-1", ExpiresAt: time.Now().Add(time.Hour)}, nil
}
func (fakeSignin) Refresh(context.Context, string) (SigninTokens, error) { return SigninTokens{}, nil }
func (fakeSignin) ExchangeSTS(context.Context, string, string) (*STSCredentials, error) {
	return nil, nil
}
func (fakeSignin) Ready(context.Context) error { return nil }

// countingSignin counts STS exchanges so tests can assert cache reuse. It can
// also fail the first exchange and serve a Signin refresh, which models an
// expired upstream Signin access token.
type countingSignin struct {
	fakeSignin
	exchanges int
	refreshes int

	// exchangeErr, when set, is returned by ExchangeSTS until a refresh happens.
	exchangeErr error
	refreshed   SigninTokens
	refreshErr  error
}

func (s *countingSignin) ExchangeSTS(_ context.Context, subject string, _ string) (*STSCredentials, error) {
	s.exchanges++
	if s.exchangeErr != nil && subject != s.refreshed.AccessToken {
		return nil, s.exchangeErr
	}
	return &STSCredentials{
		AccessKeyID:     "ak",
		SecretAccessKey: "sk",
		SessionToken:    "session",
		ExpiredTime:     time.Now().Add(time.Hour),
	}, nil
}

func (s *countingSignin) Refresh(context.Context, string) (SigninTokens, error) {
	s.refreshes++
	if s.refreshErr != nil {
		return SigninTokens{}, s.refreshErr
	}
	return s.refreshed, nil
}
