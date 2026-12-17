package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type claimsContextKey struct{}

type jwtPayload struct {
	Subject string `json:"sub"`
	Role    string `json:"role"`
	Issued  int64  `json:"iat"`
	Expires int64  `json:"exp"`
}

func hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

func checkPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func (s *Server) token(userID, role string) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	now := time.Now()
	body, _ := json.Marshal(jwtPayload{
		Subject: userID,
		Role:    role,
		Issued:  now.Unix(),
		Expires: now.Add(24 * time.Hour).Unix(),
	})
	payload := base64.RawURLEncoding.EncodeToString(body)
	content := header + "." + payload
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(content))
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return content + "." + signature
}

func (s *Server) parseToken(raw string) (Claims, bool) {
	parts := strings.Split(strings.TrimSpace(strings.TrimPrefix(raw, "Bearer ")), ".")
	if len(parts) != 3 {
		return Claims{}, false
	}
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(expected), []byte(parts[2])) != 1 {
		return Claims{}, false
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Claims{}, false
	}
	var payload jwtPayload
	if json.Unmarshal(body, &payload) != nil || payload.Subject == "" || time.Now().Unix() >= payload.Expires {
		return Claims{}, false
	}
	return Claims{Subject: payload.Subject, Role: payload.Role, Expires: time.Unix(payload.Expires, 0)}, true
}

func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := s.parseToken(r.Header.Get("Authorization"))
		if !ok {
			writeError(w, http.StatusUnauthorized, "需要有效的登录令牌")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), claimsContextKey{}, claims)))
	}
}

func (s *Server) withAdmin(next http.HandlerFunc) http.HandlerFunc {
	return s.withAuth(func(w http.ResponseWriter, r *http.Request) {
		if currentClaims(r).Role != "admin" {
			writeError(w, http.StatusForbidden, "需要管理员权限")
			return
		}
		next(w, r)
	})
}

func currentClaims(r *http.Request) Claims {
	claims, _ := r.Context().Value(claimsContextKey{}).(Claims)
	return claims
}

func (s *Server) currentUser(r *http.Request) (User, error) {
	return s.userByID(currentClaims(r).Subject)
}
