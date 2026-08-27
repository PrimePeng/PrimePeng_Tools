package pkg

import (
	"errors"
	"time"

	"gongju-admin/backend/config"

	"github.com/golang-jwt/jwt/v5"
)

// Token types distinguish admin sessions from end-user (mini-program) sessions.
const (
	TokenTypeAdmin = "admin"
	TokenTypeUser  = "user"
)

// Claims is the JWT payload, shared by admin and end-user (mini-program) tokens.
// Type identifies the subject; AdminID/Role apply to admin tokens, UserID to user tokens.
type Claims struct {
	Type    string `json:"type"`
	AdminID uint   `json:"admin_id,omitempty"`
	UserID  uint   `json:"user_id,omitempty"`
	Role    string `json:"role,omitempty"`
	jwt.RegisteredClaims
}

// GenToken issues a signed JWT for the given admin.
func GenToken(adminID uint, role string) (string, error) {
	claims := Claims{
		Type:    TokenTypeAdmin,
		AdminID: adminID,
		Role:    role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(72 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(config.C.JWTSecret))
}

// GenUserToken issues a signed JWT for an end-user (mini-program) session.
// User tokens share the same signing secret as admin tokens; the Type field
// lets handlers and middleware tell them apart.
func GenUserToken(userID uint) (string, error) {
	claims := Claims{
		Type:    TokenTypeUser,
		UserID:  userID,
		Role:    "",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(72 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(config.C.JWTSecret))
}

// ParseToken validates and decodes a JWT string.
func ParseToken(token string) (*Claims, error) {
	parsed, err := jwt.ParseWithClaims(token, &Claims{}, func(t *jwt.Token) (interface{}, error) {
		return []byte(config.C.JWTSecret), nil
	})
	if err != nil {
		return nil, err
	}
	if cl, ok := parsed.Claims.(*Claims); ok && parsed.Valid {
		return cl, nil
	}
	return nil, errors.New("invalid token")
}
