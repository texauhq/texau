package services

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

type richAPIConnectionRepo struct {
	nopRepo
	accountID string
	err       error
}

func (r *richAPIConnectionRepo) GetVerifiedRichAPIWorkspaceKeyID(ctx context.Context, workspaceID string) (string, error) {
	return r.accountID, r.err
}

func TestIsRichAPIConnected_DBFallback(t *testing.T) {
	t.Run("DB has a verified connection - caches positive result and returns true", func(t *testing.T) {
		s := newTableRunCreditTestService(map[string]string{})
		s.repo = &richAPIConnectionRepo{accountID: "wsapikey-123"}

		assert.True(t, s.isRichAPIConnected(context.Background(), "workspace-1"))
		assert.Equal(t, "wsapikey-123", s.redisClient.(*memRedisClient).data["richapi:verified:workspace-1"])
	})

	t.Run("DB genuinely has no connection - caches negative result and returns false", func(t *testing.T) {
		s := newTableRunCreditTestService(map[string]string{})
		s.repo = &richAPIConnectionRepo{err: gorm.ErrRecordNotFound}

		assert.False(t, s.isRichAPIConnected(context.Background(), "workspace-1"))
		assert.Equal(t, richAPINotConnectedValue, s.redisClient.(*memRedisClient).data["richapi:verified:workspace-1"])
	})

	t.Run("transient DB error - fails closed without negative-caching", func(t *testing.T) {
		s := newTableRunCreditTestService(map[string]string{})
		s.repo = &richAPIConnectionRepo{err: errors.New("connection timeout")}

		assert.False(t, s.isRichAPIConnected(context.Background(), "workspace-1"))
		_, cached := s.redisClient.(*memRedisClient).data["richapi:verified:workspace-1"]
		assert.False(t, cached, "a transient DB error must not write the no-TTL negative-cache value")
	})
}

func TestIsRichAPIConnected_FailsClosedOnEmptyWorkspaceID(t *testing.T) {
	s := newTableRunCreditTestService(map[string]string{})
	s.repo = &richAPIConnectionRepo{accountID: "wsapikey-123"}

	assert.False(t, s.isRichAPIConnected(context.Background(), ""))
}

type unavailableRichAPIRedis struct{ *memRedisClient }

func (r unavailableRichAPIRedis) Get(context.Context, string) (string, error) {
	return "", errors.New("Redis timeout")
}

func TestQA21RichAPIConnectedDuringRedisOutage(t *testing.T) {
	s := newTableRunCreditTestService(map[string]string{})
	s.redisClient = unavailableRichAPIRedis{s.redisClient.(*memRedisClient)}
	s.repo = &richAPIConnectionRepo{accountID: "wsapikey-123"}

	assert.True(t, s.isRichAPIConnected(context.Background(), "workspace-1"))
}
