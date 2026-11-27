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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/mcp/remote/config"
)

// Store has two implementations: memoryStore for single-instance runs and
// redisStore for deployments that need shared OAuth state across replicas.

type memoryStore struct {
	mu       sync.Mutex
	clients  map[string]*Client
	sessions map[string]*Session
	tokens   map[string]*Token
	refresh  map[string]*Token
	sts      map[string]*STSCredentials
	locks    map[string]time.Time
}

func NewMemoryStore() Store {
	return &memoryStore{
		clients: map[string]*Client{}, sessions: map[string]*Session{},
		tokens: map[string]*Token{}, refresh: map[string]*Token{},
		sts: map[string]*STSCredentials{}, locks: map[string]time.Time{},
	}
}

func (s *memoryStore) SaveClient(_ context.Context, client *Client) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	copy := *client
	copy.RedirectURIs = append([]string(nil), client.RedirectURIs...)
	s.clients[client.ID] = &copy
	return nil
}

func (s *memoryStore) GetClient(_ context.Context, id string) (*Client, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	client, ok := s.clients[id]
	if !ok {
		return nil, false, nil
	}
	copy := *client
	copy.RedirectURIs = append([]string(nil), client.RedirectURIs...)
	return &copy, true, nil
}

func (s *memoryStore) SaveSession(_ context.Context, session *Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	copy := *session
	s.sessions[session.ID] = &copy
	s.sessions[session.SigninState] = &copy
	return nil
}

func (s *memoryStore) GetSessionByState(_ context.Context, state string) (*Session, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[state]
	if !ok || time.Now().After(session.ExpiresAt) {
		if ok {
			delete(s.sessions, state)
		}
		return nil, false, nil
	}
	copy := *session
	return &copy, true, nil
}

func (s *memoryStore) ConsumeSession(_ context.Context, id string) (*Session, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[id]
	if !ok || time.Now().After(session.ExpiresAt) {
		return nil, false, nil
	}
	delete(s.sessions, id)
	delete(s.sessions, session.SigninState)
	copy := *session
	return &copy, true, nil
}

func (s *memoryStore) DeleteSession(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for state, session := range s.sessions {
		if session.ID == id {
			delete(s.sessions, state)
		}
	}
	return nil
}

func hashSecret(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func (s *memoryStore) SaveToken(_ context.Context, token *Token, refresh string, expiry time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	copy := *token
	s.tokens[hashSecret(token.AccessToken)] = &copy
	if refresh != "" {
		s.refresh[hashSecret(refresh)] = &copy
	}
	return nil
}

func (s *memoryStore) GetToken(_ context.Context, accessToken string) (*Token, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	token, ok := s.tokens[hashSecret(accessToken)]
	if !ok || time.Now().After(token.ExpiresAt) {
		return nil, false, nil
	}
	copy := *token
	return &copy, true, nil
}

// UpdateSigninSession rewrites the Signin session on the stored token and on
// any live refresh mapping, so a renewed upstream token is visible both to
// direct bearer calls and to the refresh-token grant.
func (s *memoryStore) UpdateSigninSession(_ context.Context, token *Token) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := hashSecret(token.AccessToken)
	existing, ok := s.tokens[key]
	if !ok {
		return nil
	}
	updated := *existing
	updated.SigninToken = token.SigninToken
	updated.SigninRefreshToken = token.SigninRefreshToken
	updated.SigninExpiresAt = token.SigninExpiresAt
	s.tokens[key] = &updated
	refreshKey := hashSecret(existing.RefreshToken)
	if refresh, ok := s.refresh[refreshKey]; ok {
		updatedRefresh := *refresh
		updatedRefresh.SigninToken = token.SigninToken
		updatedRefresh.SigninRefreshToken = token.SigninRefreshToken
		updatedRefresh.SigninExpiresAt = token.SigninExpiresAt
		s.refresh[refreshKey] = &updatedRefresh
	}
	return nil
}

func (s *memoryStore) ConsumeRefresh(_ context.Context, refresh, clientID string) (*Token, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := hashSecret(refresh)
	token, ok := s.refresh[key]
	if !ok || token.ClientID != clientID || time.Now().After(token.ExpiresAt) {
		return nil, false, nil
	}
	delete(s.refresh, key)
	copy := *token
	return &copy, true, nil
}

func (s *memoryStore) Ping(context.Context) error { return nil }

func (s *memoryStore) GetSTSCredentials(_ context.Context, key string) (*STSCredentials, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.sts[hashSecret(key)]
	if !ok || time.Now().After(value.ExpiredTime) {
		return nil, false, nil
	}
	copy := *value
	return &copy, true, nil
}

func (s *memoryStore) SaveSTSCredentials(_ context.Context, key string, value *STSCredentials, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	copy := *value
	s.sts[hashSecret(key)] = &copy
	return nil
}

func (s *memoryStore) TryLock(_ context.Context, name string, ttl time.Duration) (bool, func() error, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if expiry, ok := s.locks[name]; ok && expiry.After(now) {
		return false, nil, nil
	}
	s.locks[name] = now.Add(ttl)
	return true, func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.locks, name)
		return nil
	}, nil
}

type redisStore struct {
	client *redis.Client
	prefix string
}

const redisProbeTimeout = 3 * time.Second

var consumeRefreshScript = redis.NewScript(`
local data = redis.call("GET", KEYS[1])
if not data then return {0, ""} end
local token = cjson.decode(data)
if token.ClientID ~= ARGV[1] then return {-1, ""} end
redis.call("DEL", KEYS[1])
return {1, data}
`)

var unlockScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then return redis.call("DEL", KEYS[1]) end
return 0
`)

func NewRedisStore(rawURL, prefix string) (Store, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL != "" && !strings.Contains(rawURL, "://") {
		rawURL = "redis://" + rawURL
	}
	options, err := redis.ParseURL(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parse Redis URL: %w", err)
	}
	// MaxRetries: 0 still performs go-redis's default retries, so -1 is the only
	// way to fail fast on an unreachable probe.
	options.MaxRetries = -1
	options.DialTimeout = redisProbeTimeout
	options.ReadTimeout = redisProbeTimeout
	options.WriteTimeout = redisProbeTimeout
	if prefix == "" {
		prefix = config.DefaultRedisPrefix
	}
	return &redisStore{client: redis.NewClient(options), prefix: prefix}, nil
}

func (s *redisStore) key(kind, value string) string {
	return s.prefix + kind + ":" + value
}

func (s *redisStore) put(ctx context.Context, key string, value any, ttl time.Duration) error {
	data, err := json.Marshal(value)
	if err != nil {
		logEvent(ctx, "redis", "store", "marshal", "error", map[string]any{
			"error_category": "serialization",
		})
		return err
	}
	if err := s.client.Set(ctx, key, data, ttl).Err(); err != nil {
		remoteMetrics.storeErrors.Add(1)
		logEvent(ctx, "redis", "store", "set", "error", map[string]any{
			"error_category": "redis_command",
		})
		return err
	}
	return nil
}

func (s *redisStore) get(ctx context.Context, key string, target any) (bool, error) {
	data, err := s.client.Get(ctx, key).Bytes()
	if err == redis.Nil {
		return false, nil
	}
	if err != nil {
		remoteMetrics.storeErrors.Add(1)
		logEvent(ctx, "redis", "store", "get", "error", map[string]any{
			"error_category": "redis_command",
		})
		return false, err
	}
	if err := json.Unmarshal(data, target); err != nil {
		logEvent(ctx, "redis", "store", "unmarshal", "error", map[string]any{
			"error_category": "serialization",
		})
		return false, err
	}
	return true, nil
}

func (s *redisStore) SaveClient(ctx context.Context, client *Client) error {
	return s.put(ctx, s.key("client", client.ID), client, 365*24*time.Hour)
}

func (s *redisStore) GetClient(ctx context.Context, id string) (*Client, bool, error) {
	var value Client
	ok, err := s.get(ctx, s.key("client", id), &value)
	return &value, ok, err
}

func (s *redisStore) SaveSession(ctx context.Context, session *Session) error {
	data, err := json.Marshal(session)
	if err != nil {
		return err
	}
	ttl := time.Until(session.ExpiresAt)
	pipe := s.client.TxPipeline()
	pipe.Set(ctx, s.key("session", session.ID), data, ttl)
	pipe.Set(ctx, s.key("signin-state", session.SigninState), session.ID, ttl)
	_, err = pipe.Exec(ctx)
	return err
}

func (s *redisStore) GetSessionByState(ctx context.Context, state string) (*Session, bool, error) {
	id, err := s.client.Get(ctx, s.key("signin-state", state)).Result()
	if err == redis.Nil {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var value Session
	ok, err := s.get(ctx, s.key("session", id), &value)
	return &value, ok, err
}

func (s *redisStore) ConsumeSession(ctx context.Context, id string) (*Session, bool, error) {
	key := s.key("session", id)
	data, err := s.client.GetDel(ctx, key).Bytes()
	if err == redis.Nil {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var session Session
	if err := json.Unmarshal(data, &session); err != nil {
		return nil, false, err
	}
	_, _ = s.client.Del(ctx, s.key("signin-state", session.SigninState)).Result()
	return &session, true, nil
}

func (s *redisStore) DeleteSession(ctx context.Context, id string) error {
	var session Session
	ok, err := s.get(ctx, s.key("session", id), &session)
	if err != nil || !ok {
		return err
	}
	return s.client.Del(ctx, s.key("session", session.ID), s.key("signin-state", session.SigninState)).Err()
}

func (s *redisStore) SaveToken(ctx context.Context, token *Token, refresh string, expiry time.Time) error {
	if err := s.put(ctx, s.key("token", hashSecret(token.AccessToken)), token, time.Until(expiry)); err != nil {
		return err
	}
	if refresh != "" {
		return s.put(ctx, s.key("refresh-token", hashSecret(refresh)), token, time.Until(expiry))
	}
	return nil
}

func (s *redisStore) GetToken(ctx context.Context, accessToken string) (*Token, bool, error) {
	var value Token
	ok, err := s.get(ctx, s.key("token", hashSecret(accessToken)), &value)
	return &value, ok, err
}

// UpdateSigninSession rewrites the Signin session on the stored token and on
// its refresh mapping, preserving each entry's remaining TTL. The refresh entry
// is only touched when it still exists, so a consumed refresh token is never
// brought back to life.
func (s *redisStore) UpdateSigninSession(ctx context.Context, token *Token) error {
	accessKey := s.key("token", hashSecret(token.AccessToken))
	refreshKey := s.key("refresh-token", hashSecret(token.RefreshToken))

	accessTTL, err := s.client.TTL(ctx, accessKey).Result()
	if err != nil {
		return err
	}
	if accessTTL > 0 {
		stored, ok, err := s.GetToken(ctx, token.AccessToken)
		if err != nil {
			return err
		}
		if ok {
			stored.SigninToken = token.SigninToken
			stored.SigninRefreshToken = token.SigninRefreshToken
			stored.SigninExpiresAt = token.SigninExpiresAt
			if err := s.put(ctx, accessKey, stored, accessTTL); err != nil {
				return err
			}
		}
	}

	refreshTTL, err := s.client.TTL(ctx, refreshKey).Result()
	if err != nil {
		return err
	}
	if refreshTTL <= 0 {
		return nil
	}
	var refreshToken Token
	ok, err := s.get(ctx, refreshKey, &refreshToken)
	if err != nil || !ok {
		return err
	}
	refreshToken.SigninToken = token.SigninToken
	refreshToken.SigninRefreshToken = token.SigninRefreshToken
	refreshToken.SigninExpiresAt = token.SigninExpiresAt
	return s.put(ctx, refreshKey, refreshToken, refreshTTL)
}

func (s *redisStore) ConsumeRefresh(ctx context.Context, refresh, clientID string) (*Token, bool, error) {
	key := s.key("refresh-token", hashSecret(refresh))
	result, err := consumeRefreshScript.Run(ctx, s.client, []string{key}, clientID).Result()
	if err != nil {
		remoteMetrics.storeErrors.Add(1)
		return nil, false, err
	}
	values, ok := result.([]interface{})
	if !ok || len(values) != 2 {
		return nil, false, fmt.Errorf("invalid refresh token result")
	}
	status, ok := values[0].(int64)
	if !ok || status <= 0 {
		return nil, false, nil
	}
	data, ok := values[1].(string)
	if !ok {
		return nil, false, fmt.Errorf("invalid refresh token payload")
	}
	var token Token
	if err := json.Unmarshal([]byte(data), &token); err != nil {
		return nil, false, err
	}
	if token.ClientID != clientID {
		return nil, false, nil
	}
	return &token, true, nil
}

func (s *redisStore) Ping(ctx context.Context) error {
	probeCtx, cancel := context.WithTimeout(ctx, redisProbeTimeout)
	defer cancel()
	return s.client.Ping(probeCtx).Err()
}

func (s *redisStore) GetSTSCredentials(ctx context.Context, key string) (*STSCredentials, bool, error) {
	var value STSCredentials
	ok, err := s.get(ctx, s.key("sts", hashSecret(key)), &value)
	return &value, ok, err
}

func (s *redisStore) SaveSTSCredentials(ctx context.Context, key string, value *STSCredentials, ttl time.Duration) error {
	return s.put(ctx, s.key("sts", hashSecret(key)), value, ttl)
}

func (s *redisStore) TryLock(ctx context.Context, name string, ttl time.Duration) (bool, func() error, error) {
	lockKey := s.key("lock", name)
	lockValue := hashSecret(fmt.Sprintf("%s:%d", name, time.Now().UnixNano()))
	ok, err := s.client.SetNX(ctx, lockKey, lockValue, ttl).Result()
	if err != nil || !ok {
		return ok, nil, err
	}
	return true, func() error {
		return unlockScript.Run(context.Background(), s.client, []string{lockKey}, lockValue).Err()
	}, nil
}
