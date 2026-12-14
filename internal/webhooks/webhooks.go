// Package webhooks verifies Zernio v2 webhook deliveries.
//
// Zernio v2 follows the Standard Webhooks spec:
//
//	webhook-id:        msg_...
//	webhook-timestamp: unix seconds
//	webhook-signature: v1,<base64 HMAC-SHA256(secret, id + "." + timestamp + "." + body)>
//
// The signing secret is "whsec_" followed by base64 bytes.
package webhooks

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Header names used by Standard Webhooks.
const (
	HeaderID        = "webhook-id"
	HeaderTimestamp = "webhook-timestamp"
	HeaderSignature = "webhook-signature"
)

// DefaultTolerance is the accepted clock skew for a delivery timestamp.
const DefaultTolerance = 5 * time.Minute

var (
	// ErrMissingHeaders means the delivery lacked id, timestamp or signature.
	ErrMissingHeaders = errors.New("webhook: missing required headers")
	// ErrTimestamp is a malformed or stale timestamp.
	ErrTimestamp = errors.New("webhook: timestamp outside tolerance")
	// ErrSignature means no signature matched.
	ErrSignature = errors.New("webhook: signature mismatch")
)

// ParseSecret decodes a "whsec_<base64>" signing secret.
func ParseSecret(secret string) ([]byte, error) {
	s := strings.TrimSpace(secret)
	s = strings.TrimPrefix(s, "whsec_")
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("webhook: secret is not base64: %w", err)
	}
	if len(raw) == 0 {
		return nil, errors.New("webhook: empty secret")
	}
	return raw, nil
}

// Sign computes one v1 signature for the given message parts.
func Sign(secret []byte, id, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(id))
	mac.Write([]byte("."))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// Verify checks a delivery's signature and timestamp.
func Verify(secret []byte, id, timestamp, signature string, body []byte, tolerance time.Duration, now time.Time) error {
	if id == "" || timestamp == "" || signature == "" {
		return ErrMissingHeaders
	}
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return ErrTimestamp
	}
	if tolerance <= 0 {
		tolerance = DefaultTolerance
	}
	skew := now.Sub(time.Unix(ts, 0))
	if skew > tolerance || skew < -tolerance {
		return ErrTimestamp
	}
	expected := Sign(secret, id, timestamp, body)
	for _, candidate := range strings.Fields(signature) {
		if subtle.ConstantTimeCompare([]byte(candidate), []byte(expected)) == 1 {
			return nil
		}
	}
	return ErrSignature
}
