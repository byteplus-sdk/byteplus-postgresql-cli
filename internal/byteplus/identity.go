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
	"context"
	"fmt"
	"strconv"

	"github.com/byteplus-sdk/byteplus-go-sdk-v2/service/sts"
)

// CallerAccountID resolves the account that owns the current AK/SK or Console
// Login STS credentials through the BytePlus STS identity API. VPC listings are
// account-scoped, so the owner has to be resolved before the first call.
func (c *Client) CallerAccountID(ctx context.Context) (string, error) {
	if c.sts == nil {
		return "", fmt.Errorf("STS identity client is not initialized")
	}
	result, err := c.sts.GetCallerIdentityWithContext(ctx, &sts.GetCallerIdentityInput{})
	if err != nil {
		return "", fmt.Errorf("failed to get caller identity: %w", err)
	}
	if result == nil || result.AccountId == nil || *result.AccountId <= 0 {
		return "", fmt.Errorf("STS caller identity returned no account ID")
	}
	return strconv.FormatInt(*result.AccountId, 10), nil
}
