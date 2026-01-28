package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"os"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Fallback secret - used only if TASKDOG_AUTH_SECRET is not set
// WARNING: This is insecure for production use
const fallbackSecret = "taskdog-dev-secret-change-me-in-production-2026"

var authSecret []byte

func init() {
	secret := os.Getenv("TASKDOG_AUTH_SECRET")
	if secret == "" {
		log.Println("WARNING: TASKDOG_AUTH_SECRET not set, using insecure fallback secret. Set this in production!")
		authSecret = []byte(fallbackSecret)
	} else {
		authSecret = []byte(secret)
	}
}

// SessionClaims represents the data stored in the signed cookie
type SessionClaims struct {
	UserID string `json:"uid"`
	OrgID  string `json:"oid"`
	Exp    int64  `json:"exp"`
}

// SessionDuration is how long login sessions last
const SessionDuration = 7 * 24 * time.Hour

var (
	ErrInvalidCookie  = errors.New("invalid cookie format")
	ErrInvalidSig     = errors.New("invalid signature")
	ErrExpiredSession = errors.New("session expired")
)

// SignSession creates a signed cookie value from user and org IDs
func SignSession(userID, orgID primitive.ObjectID) (string, time.Time, error) {
	exp := time.Now().Add(SessionDuration)
	claims := SessionClaims{
		UserID: userID.Hex(),
		OrgID:  orgID.Hex(),
		Exp:    exp.Unix(),
	}

	// JSON encode claims
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", time.Time{}, err
	}

	// Base64url encode payload
	payloadB64 := base64.RawURLEncoding.EncodeToString(payload)

	// Create HMAC signature
	mac := hmac.New(sha256.New, authSecret)
	mac.Write([]byte(payloadB64))
	sig := mac.Sum(nil)
	sigB64 := base64.RawURLEncoding.EncodeToString(sig)

	// Cookie value: payload.signature
	cookieValue := payloadB64 + "." + sigB64

	return cookieValue, exp, nil
}

// VerifySession verifies a signed cookie and returns the claims
func VerifySession(cookieValue string) (*SessionClaims, error) {
	// Split into payload and signature
	parts := strings.SplitN(cookieValue, ".", 2)
	if len(parts) != 2 {
		return nil, ErrInvalidCookie
	}

	payloadB64 := parts[0]
	sigB64 := parts[1]

	// Verify signature
	mac := hmac.New(sha256.New, authSecret)
	mac.Write([]byte(payloadB64))
	expectedSig := mac.Sum(nil)

	providedSig, err := base64.RawURLEncoding.DecodeString(sigB64)
	if err != nil {
		return nil, ErrInvalidCookie
	}

	if !hmac.Equal(expectedSig, providedSig) {
		return nil, ErrInvalidSig
	}

	// Decode payload
	payload, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return nil, ErrInvalidCookie
	}

	var claims SessionClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, ErrInvalidCookie
	}

	// Check expiration
	if time.Now().Unix() > claims.Exp {
		return nil, ErrExpiredSession
	}

	return &claims, nil
}

// ParseClaims converts string IDs in claims to primitive.ObjectID
func (c *SessionClaims) ParseIDs() (userID, orgID primitive.ObjectID, err error) {
	userID, err = primitive.ObjectIDFromHex(c.UserID)
	if err != nil {
		return primitive.NilObjectID, primitive.NilObjectID, err
	}
	orgID, err = primitive.ObjectIDFromHex(c.OrgID)
	if err != nil {
		return primitive.NilObjectID, primitive.NilObjectID, err
	}
	return userID, orgID, nil
}
