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
	"net/url"
	"strings"
)

// ResolveConnectionParams selects the branch, database, and role whose
// connection URL should be resolved.
type ResolveConnectionParams struct {
	WorkspaceID  string
	BranchID     string
	ComputeID    string
	DatabaseName string
	AccountName  string
}

// ResolveConnection resolves a branch's primary Database compute and asks the
// gateway for a ready-to-use libpq connection URL for the given account and
// database. When BranchID is empty the workspace's default branch is used.
// BytePlus AIDAP requires explicit database/account values, so omitted values
// are resolved locally from the branch before requesting the connection.
func (c *Client) ResolveConnection(ctx context.Context, params ResolveConnectionParams) (DBAccountConnection, error) {
	resolvedBranch, computeID, err := c.ResolveDatabaseComputeID(ctx, params.WorkspaceID, params.BranchID, params.ComputeID)
	if err != nil {
		return DBAccountConnection{}, err
	}
	database, account := params.DatabaseName, params.AccountName
	databases, err := c.describeAllDatabases(ctx, params.WorkspaceID, resolvedBranch)
	if err != nil {
		return DBAccountConnection{}, err
	}
	database, account, err = SelectDatabaseAndAccount(databases, database, account)
	if err != nil {
		return DBAccountConnection{}, err
	}
	if account == "" {
		accounts, err := c.DescribeDBAccounts(ctx, DescribeDBAccountsParams{
			WorkspaceID: params.WorkspaceID,
			BranchID:    resolvedBranch,
		})
		if err != nil {
			return DBAccountConnection{}, err
		}
		account, err = SelectSingleAccount(accounts.Accounts)
		if err != nil {
			return DBAccountConnection{}, err
		}
	}
	workspace, err := c.DescribeWorkspaceDetail(ctx, params.WorkspaceID)
	if err != nil {
		return DBAccountConnection{}, err
	}
	endpoints, err := c.DescribeWorkspaceEndpoints(ctx, DescribeWorkspaceEndpointsParams{
		WorkspaceID: params.WorkspaceID,
		BranchID:    resolvedBranch,
		ComputeID:   computeID,
	})
	if err != nil {
		return DBAccountConnection{}, err
	}
	addressID := ""
	for _, endpoint := range endpoints.Endpoints {
		for _, address := range endpoint.Addresses {
			if address.AddressType == "Public" || addressID == "" {
				addressID = address.AddressID
			}
			if address.AddressType == "Public" {
				break
			}
		}
		if addressID != "" {
			break
		}
	}
	return c.DescribeDBAccountConnection(ctx, DescribeDBAccountConnectionParams{
		WorkspaceID:  params.WorkspaceID,
		ProjectName:  workspace.ProjectName,
		BranchID:     resolvedBranch,
		ComputeID:    computeID,
		AccountName:  account,
		DatabaseName: database,
		AddressID:    addressID,
	})
}

func (c *Client) describeAllDatabases(ctx context.Context, workspaceID, branchID string) ([]Database, error) {
	var databases []Database
	for offset := 0; ; {
		page, err := c.DescribeDatabases(ctx, DescribeDatabasesParams{
			WorkspaceID: workspaceID,
			BranchID:    branchID,
			Limit:       DefaultListLimit,
			Offset:      offset,
		})
		if err != nil {
			return nil, err
		}
		databases = append(databases, page.Databases...)
		if len(databases) >= page.Total || len(page.Databases) == 0 {
			return databases, nil
		}
		offset += len(page.Databases)
	}
}

// ResolveDatabaseComputeID resolves an explicit database compute or falls back
// to the branch's primary database compute. Explicit selections are validated
// against the target branch before endpoint and connection resolution.
func (c *Client) ResolveDatabaseComputeID(ctx context.Context, workspaceID, branchID, computeID string) (resolvedBranchID, resolvedComputeID string, err error) {
	resolvedBranchID, err = c.ResolveDefaultBranchID(ctx, workspaceID, branchID)
	if err != nil {
		return "", "", err
	}
	if strings.TrimSpace(computeID) == "" {
		_, resolvedComputeID, err = c.ResolvePrimaryDatabaseComputeID(ctx, workspaceID, resolvedBranchID)
		return resolvedBranchID, resolvedComputeID, err
	}

	computes, err := c.DescribeComputes(ctx, workspaceID, resolvedBranchID, ServiceTypeDatabase)
	if err != nil {
		return "", "", err
	}
	for _, compute := range computes.Computes {
		if compute.ComputeID == computeID {
			return resolvedBranchID, computeID, nil
		}
	}
	return "", "", fmt.Errorf("compute %q not found on branch %s; run `byteplus-postgresql-cli computes list --workspace-id %s --branch-id %s` to inspect available computes", computeID, resolvedBranchID, workspaceID, resolvedBranchID)
}

// SelectDatabaseAndAccount picks a database and role from a branch's databases.
// It only infers values when the branch has a single unambiguous candidate.
func SelectDatabaseAndAccount(databases []Database, database, account string) (string, string, error) {
	if database == "" {
		switch len(databases) {
		case 0:
			return "", "", fmt.Errorf("branch has no databases")
		case 1:
			database = databases[0].DatabaseName
			if account == "" {
				account = databases[0].DatabaseOwner
			}
		default:
			return "", "", fmt.Errorf(
				"branch has multiple databases (%s); pass --database-name",
				joinDatabaseNames(databases),
			)
		}
		return database, account, nil
	}

	for _, candidate := range databases {
		if candidate.DatabaseName == database {
			if account != "" {
				return database, account, nil
			}
			return database, candidate.DatabaseOwner, nil
		}
	}
	return "", "", fmt.Errorf("database %q not found on branch; available: %s", database, joinDatabaseNames(databases))
}

// SelectSingleAccount returns the only role on a branch, or an error explaining
// how to choose one when there are none or several.
func SelectSingleAccount(accounts []DBAccount) (string, error) {
	switch len(accounts) {
	case 0:
		return "", fmt.Errorf("branch has no roles; run `byteplus-postgresql-cli roles list --workspace-id <workspace-id> --branch-id <branch-id>` after creating one, then retry with --role-name <role-name>")
	case 1:
		return accounts[0].AccountName, nil
	default:
		names := make([]string, 0, len(accounts))
		for _, account := range accounts {
			names = append(names, account.AccountName)
		}
		return "", fmt.Errorf("branch has multiple roles (%s); run `byteplus-postgresql-cli roles list --workspace-id <workspace-id> --branch-id <branch-id>` and retry with --role-name <role-name> (or pass --role-name to databases create)", strings.Join(names, ", "))
	}
}

func joinDatabaseNames(databases []Database) string {
	names := make([]string, 0, len(databases))
	for _, database := range databases {
		names = append(names, database.DatabaseName)
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// URL builds a ready-to-use libpq URL from the connection record. The control
// plane returns the role password separately from the connection URL, so the
// password is injected into the URL's userinfo. A gateway-provided complete URL
// is left untouched.
func (c DBAccountConnection) URL() (string, error) {
	connectionURL := extractPostgresURL(c.ConnectionURL)
	if connectionURL == "" {
		return "", fmt.Errorf("gateway returned an invalid connection URL")
	}
	return injectPassword(connectionURL, c.AccountName, c.AccountPassword)
}

// injectPassword sets the userinfo (user:password) on a libpq URL. It fills in
// the account name/password only when they are missing from the URL, so a
// gateway-provided complete URL is left untouched.
func injectPassword(rawURL, account, password string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("parse connection URL: %w", err)
	}
	user := account
	if u.User != nil && u.User.Username() != "" {
		user = u.User.Username()
	}
	// Preserve an existing password when the URL already carries one.
	if u.User != nil {
		if existing, ok := u.User.Password(); ok && existing != "" {
			password = existing
		}
	}
	if user == "" {
		// Nothing to set; return the URL unchanged.
		return rawURL, nil
	}
	if password != "" {
		u.User = url.UserPassword(user, password)
	} else {
		u.User = url.User(user)
	}
	return u.String(), nil
}

func extractPostgresURL(value string) string {
	start := strings.Index(value, "postgresql://")
	if start < 0 {
		start = strings.Index(value, "postgres://")
	}
	if start < 0 {
		// The gateway may return a bare host/URL without a scheme; treat the
		// whole trimmed value as the URL in that case.
		return strings.TrimSpace(value)
	}
	value = value[start:]
	if end := strings.IndexAny(value, "\"'\r\n\t "); end >= 0 {
		value = value[:end]
	}
	return value
}
