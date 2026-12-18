// Package auth 提供单用户自托管应用的会话登录。
//
// 没有用户表：登录令牌本身就是服务端配置（ZHICHANG_TOKEN，缺省回退到 ZHICHANG_SETTINGS_TOKEN）。
// 登录成功后发一个 HttpOnly 签名 cookie，签名密钥由令牌派生——改令牌即让所有
// 旧会话失效，不需要额外的会话表。
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

const (
	// CookieName 是会话 cookie 名。HttpOnly + SameSite=Lax，JS 读不到也带不到跨站 POST。
	CookieName = "zhichang_session"
	// SessionTTL 是「记住登录」的时长。改令牌/退出都会立即失效。
	SessionTTL = 30 * 24 * time.Hour
)

type ctxKey int

const authenticatedKey ctxKey = 1

// Session 是会话签发与校验器。零值/空令牌表示不启用登录门禁。
type Session struct {
	tokens [][]byte
	key    []byte
	ttl    time.Duration
	now    func() time.Time
}

// New 用登录令牌构造会话器。extra 是仍需被网关认可的令牌（例如设置令牌），
// 这样既有 Bearer 脚本不用改；cookie 签名密钥由全部令牌派生，任一令牌变更
// 都会让旧会话失效。token 与 extra 全空时 Enabled() 为 false，请求全部放行。
func New(token string, extra ...string) *Session {
	values := make([]string, 0, 1+len(extra))
	if token != "" {
		values = append(values, token)
	}
	for _, t := range extra {
		if t != "" && t != token {
			values = append(values, t)
		}
	}
	s := &Session{ttl: SessionTTL, now: time.Now}
	if len(values) == 0 {
		return s
	}
	h := sha256.New()
	_, _ = h.Write([]byte("zhichang-session-key:v1:"))
	for _, t := range values {
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(t))
	}
	s.key = h.Sum(nil)
	for _, t := range values {
		s.tokens = append(s.tokens, []byte(t))
	}
	return s
}

// Enabled 表示是否启用了登录门禁。
func (s *Session) Enabled() bool { return s != nil && len(s.tokens) > 0 }

// ValidToken 常量时间比较登录令牌与额外认可的令牌。
func (s *Session) ValidToken(given string) bool {
	if !s.Enabled() {
		return false
	}
	b := []byte(given)
	ok := 0
	for _, t := range s.tokens {
		ok |= subtle.ConstantTimeCompare(b, t)
	}
	return ok == 1
}

// Authenticated 校验请求携带的会话 cookie。
func (s *Session) Authenticated(r *http.Request) bool {
	if !s.Enabled() {
		return false
	}
	c, err := r.Cookie(CookieName)
	if err != nil {
		return false
	}
	return s.verify(c.Value)
}

// SetCookie 签发并写入会话 cookie。
func (s *Session) SetCookie(w http.ResponseWriter, r *http.Request) {
	if !s.Enabled() {
		return
	}
	exp := s.now().Add(s.ttl)
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    s.cookieValue(exp.Unix()),
		Path:     "/",
		Expires:  exp,
		MaxAge:   int(s.ttl.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(r),
	})
}

// ClearCookie 退出登录。
func (s *Session) ClearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Session) cookieValue(exp int64) string {
	payload := "v1." + strconv.FormatInt(exp, 10)
	mac := hmac.New(sha256.New, s.key)
	_, _ = mac.Write([]byte(payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Session) verify(value string) bool {
	parts := strings.Split(value, ".")
	if len(parts) != 3 || parts[0] != "v1" {
		return false
	}
	exp, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || s.now().Unix() >= exp {
		return false
	}
	mac := hmac.New(sha256.New, s.key)
	_, _ = mac.Write([]byte("v1." + parts[1]))
	want := mac.Sum(nil)
	got, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	return hmac.Equal(got, want)
}

func isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

// MarkAuthenticated 把「本次请求已通过会话」放进 context。
func MarkAuthenticated(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), authenticatedKey, true))
}

// IsAuthenticated 供写接口判断：本次请求是不是已登录的会话。
func IsAuthenticated(ctx context.Context) bool {
	v, _ := ctx.Value(authenticatedKey).(bool)
	return v
}

// Middleware 是 /api 的门禁。
//
// 启用登录后：登录/登出/me 与 health 保持公开（容器健康检查要用），
// ingest 自己认令牌（网页导入则靠会话标记），其余 /api 一律要求会话。
// 静态资源与 SPA 不受影响。
func (s *Session) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.Enabled() {
			next.ServeHTTP(w, r)
			return
		}
		path := r.URL.Path
		if !strings.HasPrefix(path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		switch path {
		case "/api/health", "/api/auth/login", "/api/auth/logout", "/api/auth/me":
			next.ServeHTTP(w, r)
			return
		case "/api/ingest/hae":
			if s.Authenticated(r) {
				r = MarkAuthenticated(r)
			}
			next.ServeHTTP(w, r)
			return
		}
		if !s.Authenticated(r) && !s.ValidToken(requestToken(r)) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "请先登录", "status": http.StatusUnauthorized})
			return
		}
		next.ServeHTTP(w, MarkAuthenticated(r))
	})
}

// Register 挂载登录、登出与登录态查询。
func (s *Session) Register(r chi.Router) {
	r.Post("/api/auth/login", s.login)
	r.Post("/api/auth/logout", s.logout)
	r.Get("/api/auth/me", s.me)
}

type authState struct {
	Required      bool `json:"required"`
	Authenticated bool `json:"authenticated"`
}

func (s *Session) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, authState{
		Required:      s.Enabled(),
		Authenticated: !s.Enabled() || s.Authenticated(r),
	})
}

func (s *Session) login(w http.ResponseWriter, r *http.Request) {
	if !s.Enabled() {
		writeJSON(w, http.StatusOK, authState{Required: false, Authenticated: true})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	defer r.Body.Close()
	var in struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求体不是合法 JSON", "status": http.StatusBadRequest})
		return
	}
	if !s.ValidToken(strings.TrimSpace(in.Token)) {
		// 令牌很长，暴力破解不现实；这点延迟只是让自动化尝试慢下来。
		time.Sleep(250 * time.Millisecond)
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "访问令牌不正确", "status": http.StatusUnauthorized})
		return
	}
	s.SetCookie(w, r)
	writeJSON(w, http.StatusOK, authState{Required: true, Authenticated: true})
}

func (s *Session) logout(w http.ResponseWriter, r *http.Request) {
	s.ClearCookie(w)
	writeJSON(w, http.StatusOK, authState{Required: s.Enabled(), Authenticated: !s.Enabled()})
}

// requestToken 取请求里携带的登录令牌：Authorization: Bearer 或 X-Zhichang-Token。
// 这是给脚本/curl 用的通道；手机上的 HAE 走 /api/ingest/hae，不经过这里。
func requestToken(r *http.Request) string {
	if h := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	return strings.TrimSpace(r.Header.Get("X-Zhichang-Token"))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
