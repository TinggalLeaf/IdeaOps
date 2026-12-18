package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/mail"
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
	Key     string `json:"key"`
}

func hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

func checkPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func userAuthStamp(user User) string {
	digest := sha256.Sum256([]byte(user.PasswordHash))
	return base64.RawURLEncoding.EncodeToString(digest[:12])
}

func (s *Server) token(userID, role string) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	now := time.Now()
	user, _ := s.userByID(userID)
	body, _ := json.Marshal(jwtPayload{
		Subject: userID,
		Role:    role,
		Issued:  now.Unix(),
		Expires: now.Add(time.Duration(s.workspaceSettings().SessionHours) * time.Hour).Unix(),
		Key:     userAuthStamp(user),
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
	return Claims{Subject: payload.Subject, Role: payload.Role, Expires: time.Unix(payload.Expires, 0), Key: payload.Key}, true
}

func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := s.parseToken(r.Header.Get("Authorization"))
		if !ok {
			writeError(w, http.StatusUnauthorized, "需要有效的登录令牌")
			return
		}
		user, err := s.userByID(claims.Subject)
		if err != nil || !user.Active || subtle.ConstantTimeCompare([]byte(claims.Key), []byte(userAuthStamp(user))) != 1 {
			writeError(w, http.StatusUnauthorized, "登录状态已失效，请重新登录")
			return
		}
		claims.Role = user.Role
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

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	address, emailErr := mail.ParseAddress(input.Email)
	if input.Name == "" || len([]rune(input.Name)) > 40 || emailErr != nil || address.Address != input.Email {
		writeError(w, http.StatusBadRequest, "请填写有效姓名和邮箱")
		return
	}
	if len([]byte(input.Password)) < 8 || len([]byte(input.Password)) > 72 {
		writeError(w, http.StatusBadRequest, "密码需为 8–72 字节")
		return
	}
	hash, err := hashPassword(input.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	user := User{
		ID: fmt.Sprintf("u-%d", time.Now().UnixNano()), Name: input.Name, Email: input.Email,
		Role: "guest", Initials: string([]rune(input.Name)[0]), Active: true,
		LastSeen: time.Now().Format("2006-01-02 15:04"), PasswordHash: hash,
	}
	if _, err := s.db.Exec("INSERT INTO users(id,name,email,role,initials,active,last_seen,password_hash) VALUES(?,?,?,?,?,?,?,?)", user.ID, user.Name, user.Email, user.Role, user.Initials, user.Active, user.LastSeen, user.PasswordHash); err != nil {
		writeError(w, http.StatusConflict, "邮箱已注册，请直接登录")
		return
	}
	s.audit(user.Name, "auth.register", user.ID, "注册为游客，可自行创建团队")
	writeJSON(w, http.StatusCreated, map[string]any{"token": s.token(user.ID, user.Role), "user": user})
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var input struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	user, err := s.currentUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "用户不存在")
		return
	}
	if !checkPassword(user.PasswordHash, input.CurrentPassword) {
		writeError(w, http.StatusBadRequest, "当前密码不正确")
		return
	}
	if len([]byte(input.NewPassword)) < 8 || len([]byte(input.NewPassword)) > 72 {
		writeError(w, http.StatusBadRequest, "新密码需为 8–72 字节")
		return
	}
	if input.CurrentPassword == input.NewPassword {
		writeError(w, http.StatusBadRequest, "新密码不能与当前密码相同")
		return
	}
	hash, err := hashPassword(input.NewPassword)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := s.db.Exec("UPDATE users SET password_hash=? WHERE id=?", hash, user.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	user.PasswordHash = hash
	s.audit(user.Name, "auth.password.change", user.ID, "修改自己的密码，其他会话已失效")
	writeJSON(w, http.StatusOK, map[string]any{"token": s.token(user.ID, user.Role), "user": user})
}
