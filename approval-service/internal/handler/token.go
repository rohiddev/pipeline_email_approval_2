package handler

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// generateToken creates an HMAC-signed token encoding the request ID,
// action ("approve" or "reject"), and expiry unix timestamp.
//
// Format: base64url(id:action:expiry).HMAC-SHA256(base64url(id:action:expiry), secret)
func generateToken(requestID, action, signingSecret string, ttl time.Duration) string {
	expiry := time.Now().Add(ttl).Unix()
	payload := fmt.Sprintf("%s:%s:%d", requestID, action, expiry)
	encoded := base64.RawURLEncoding.EncodeToString([]byte(payload))
	sig := sign(encoded, signingSecret)
	return encoded + "." + sig
}

// validateToken validates the HMAC signature and expiry, returning the
// embedded requestID and action. Returns an error for invalid or expired tokens.
func validateToken(token, signingSecret string) (requestID, action string, err error) {
	parts := strings.SplitN(token, ".", 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("malformed token")
	}

	encoded, sig := parts[0], parts[1]

	// Verify signature
	expected := sign(encoded, signingSecret)
	if !hmac.Equal([]byte(sig), []byte(expected)) {
		return "", "", fmt.Errorf("invalid token signature")
	}

	// Decode payload
	payloadBytes, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", "", fmt.Errorf("malformed token payload")
	}

	segments := strings.SplitN(string(payloadBytes), ":", 3)
	if len(segments) != 3 {
		return "", "", fmt.Errorf("malformed token segments")
	}

	requestID = segments[0]
	action = segments[1]
	expiryStr := segments[2]

	expiryUnix, err := strconv.ParseInt(expiryStr, 10, 64)
	if err != nil {
		return "", "", fmt.Errorf("malformed token expiry")
	}

	if time.Now().Unix() > expiryUnix {
		return "", "", fmt.Errorf("token expired")
	}

	return requestID, action, nil
}

func sign(payload, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
