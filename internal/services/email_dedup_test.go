package services

import (
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/1mb-dev/markgo/internal/config"
	apperrors "github.com/1mb-dev/markgo/internal/errors"
	"github.com/1mb-dev/markgo/internal/models"
)

func closedPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := ln.Addr().(*net.TCPAddr).Port
	require.NoError(t, ln.Close())
	return port
}

func TestSendContactMessage_FailedSendCanBeRetried(t *testing.T) {
	svc := newTestEmailService(&config.EmailConfig{
		Host: "127.0.0.1", Port: closedPort(t), Username: "u", Password: "p",
		From: "blog@example.com", To: "owner@example.com",
	})
	msg := &models.ContactMessage{Name: "A", Email: "a@example.com", Subject: "Hi", Message: "Hello"}

	first := svc.SendContactMessage(msg)
	require.Error(t, first)
	second := svc.SendContactMessage(msg)
	require.Error(t, second)
	assert.NotErrorIs(t, second, apperrors.ErrDuplicateContactMessage)
	assert.NotContains(t, strings.ToLower(second.Error()), "duplicate", "a failed send must not block the retry")
}

func TestSendContactMessage_DuplicateIsSentinel(t *testing.T) {
	svc := newTestEmailService(&config.EmailConfig{
		Host: "127.0.0.1", Port: closedPort(t), Username: "u", Password: "p",
		From: "blog@example.com", To: "owner@example.com",
	})
	msg := &models.ContactMessage{Name: "A", Email: "a@example.com", Subject: "Hi", Message: "Hello"}
	hash := svc.generateMessageHash(msg)
	require.NoError(t, svc.claimMessage(hash))
	svc.markMessageSent(hash)

	assert.ErrorIs(t, svc.SendContactMessage(msg), apperrors.ErrDuplicateContactMessage)
}

// A resubmit while the first send is still running must not be told it was sent:
// that send can still fail and release its claim.
func TestSendContactMessage_DuplicateWhileSendingIsInFlight(t *testing.T) {
	svc := newTestEmailService(&config.EmailConfig{
		Host: "127.0.0.1", Port: closedPort(t), Username: "u", Password: "p",
		From: "blog@example.com", To: "owner@example.com",
	})
	msg := &models.ContactMessage{Name: "A", Email: "a@example.com", Subject: "Hi", Message: "Hello"}
	require.NoError(t, svc.claimMessage(svc.generateMessageHash(msg)))

	assert.ErrorIs(t, svc.SendContactMessage(msg), apperrors.ErrContactMessageInFlight)
}

func TestClaimMessage_OneWinnerUnderConcurrency(t *testing.T) {
	svc := newTestEmailService(&config.EmailConfig{})
	var wins atomic.Int32
	var wg sync.WaitGroup
	for range 64 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if svc.claimMessage("same") == nil {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	assert.Equal(t, int32(1), wins.Load())
}
