package notification

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"sync"
)

// OTPMessage carries an OTP delivery request. Implementations must never log OTPs in production.
type OTPMessage struct {
	ChallengeID string
	PhoneE164   string
	Code        string
	Purpose     string
}

// OTPDeliveryResult records the provider reference without leaking the OTP secret.
type OTPDeliveryResult struct {
	ProviderReference string
	Status            string
}

// OTPSender abstracts SMS/messaging OTP delivery.
type OTPSender interface {
	SendOTP(ctx context.Context, msg OTPMessage) (OTPDeliveryResult, error)
}

// LocalDevOTPSender writes OTP codes to a local dev output stream ONLY in development/test environments.
// Config validation fails closed if this provider is configured in production.
type LocalDevOTPSender struct {
	mu     sync.Mutex
	writer io.Writer
}

// NewLocalDevOTPSender creates a local-only OTP sender writing to os.Stdout when writer is nil.
func NewLocalDevOTPSender(writer io.Writer) *LocalDevOTPSender {
	if writer == nil {
		writer = os.Stdout
	}
	return &LocalDevOTPSender{writer: writer}
}

func (s *LocalDevOTPSender) SendOTP(_ context.Context, msg OTPMessage) (OTPDeliveryResult, error) {
	refBytes := make([]byte, 8)
	_, _ = rand.Read(refBytes)
	ref := "local-dev-" + hex.EncodeToString(refBytes)

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := fmt.Fprintf(s.writer, "[LOCAL DEV OTP] challenge=%s purpose=%s code=%s\n", msg.ChallengeID, msg.Purpose, msg.Code); err != nil {
		return OTPDeliveryResult{Status: "FAILED"}, err
	}
	return OTPDeliveryResult{
		ProviderReference: ref,
		Status:            "SENT",
	}, nil
}
