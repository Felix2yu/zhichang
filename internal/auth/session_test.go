package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func requestWithCookie(t *testing.T, w *httptest.ResponseRecorder, target string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	for _, c := range w.Result().Cookies() {
		req.AddCookie(c)
	}
	return req
}

func TestCookieRoundTripAndTamper(t *testing.T) {
	s := New("secret")
	w := httptest.NewRecorder()
	s.SetCookie(w, httptest.NewRequest(http.MethodPost, "/api/auth/login", nil))

	req := requestWithCookie(t, w, "/api/sleep")
	if !s.Authenticated(req) {
		t.Fatal("刚签发的 cookie 应通过校验")
	}

	// 不能只改最后一个字符：RawURLEncoding 末字符有 2 位不参与编码，
	// 0→1 有时解出的字节完全一样，签名照样有效。翻首字符才是确定的篡改。
	c := req.Cookies()[0]
	parts := strings.Split(c.Value, ".")
	if len(parts) != 3 || len(parts[2]) == 0 {
		t.Fatalf("cookie 形态异常: %q", c.Value)
	}
	head := "A"
	if parts[2][0] == 'A' {
		head = "B"
	}
	parts[2] = head + parts[2][1:]
	c.Value = strings.Join(parts, ".")
	bad := httptest.NewRequest(http.MethodGet, "/api/sleep", nil)
	bad.AddCookie(c)
	if s.Authenticated(bad) {
		t.Fatal("被篡改的 cookie 不能通过")
	}

	if New("other").Authenticated(req) {
		t.Fatal("换令牌后旧会话必须失效")
	}
	if New("").Authenticated(req) {
		t.Fatal("未启用登录时不应把 cookie 当成已认证")
	}
}

// 设置令牌仍被网关认可（既有 Bearer 脚本不用改），但任一令牌变更都会让旧会话失效。
func TestExtraTokenAndInvalidation(t *testing.T) {
	s := New("master", "settings")
	if !s.ValidToken("master") || !s.ValidToken("settings") || s.ValidToken("ingest") {
		t.Fatal("只应认可主令牌与额外传入的设置令牌")
	}

	w := httptest.NewRecorder()
	s.SetCookie(w, httptest.NewRequest(http.MethodPost, "/api/auth/login", nil))
	req := requestWithCookie(t, w, "/api/sleep")
	if !New("master", "settings").Authenticated(req) {
		t.Fatal("同一组令牌签发的 cookie 应通过校验")
	}
	if New("master", "settings", "changed").Authenticated(req) {
		t.Fatal("令牌集合变化后旧会话必须失效")
	}
	if New("master").Authenticated(req) {
		t.Fatal("少传一个令牌也会改变签名密钥，旧会话必须失效")
	}

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Authed", strconv.FormatBool(IsAuthenticated(r.Context())))
		w.WriteHeader(http.StatusOK)
	})
	rec := httptest.NewRecorder()
	withSettings := httptest.NewRequest(http.MethodGet, "/api/sleep", nil)
	withSettings.Header.Set("Authorization", "Bearer settings")
	s.Middleware(next).ServeHTTP(rec, withSettings)
	if rec.Code != http.StatusOK || rec.Header().Get("X-Authed") != "true" {
		t.Fatalf("设置令牌的 Bearer 应放行，实际 %d/%q", rec.Code, rec.Header().Get("X-Authed"))
	}
}

func TestCookieExpiry(t *testing.T) {
	s := New("secret")
	base := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return base }
	w := httptest.NewRecorder()
	s.SetCookie(w, httptest.NewRequest(http.MethodPost, "/api/auth/login", nil))
	req := requestWithCookie(t, w, "/api/sleep")

	s.now = func() time.Time { return base.Add(SessionTTL - time.Second) }
	if !s.Authenticated(req) {
		t.Fatal("到期前一秒仍应有效")
	}
	s.now = func() time.Time { return base.Add(SessionTTL) }
	if s.Authenticated(req) {
		t.Fatal("到期后必须失效")
	}
}

func TestMiddlewareGate(t *testing.T) {
	s := New("secret")
	next := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Authed", "false")
		if IsAuthenticated(r.Context()) {
			w.Header().Set("X-Authed", "true")
		}
		w.WriteHeader(http.StatusOK)
	}
	h := s.Middleware(http.HandlerFunc(next))

	t.Run("没有会话的 /api 读接口 401", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/sleep", nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("应 401，实际 %d", rec.Code)
		}
	})

	t.Run("登录后放行并打上已认证标记", func(t *testing.T) {
		lw := httptest.NewRecorder()
		s.SetCookie(lw, httptest.NewRequest(http.MethodPost, "/api/auth/login", nil))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, requestWithCookie(t, lw, "/api/sleep"))
		if rec.Code != http.StatusOK || rec.Header().Get("X-Authed") != "true" {
			t.Fatalf("应 200 且已认证，实际 %d/%q", rec.Code, rec.Header().Get("X-Authed"))
		}
	})

	t.Run("脚本用 Bearer 登录令牌也能访问", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/sleep", nil)
		req.Header.Set("Authorization", "Bearer secret")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Header().Get("X-Authed") != "true" {
			t.Fatalf("Bearer 令牌应放行，实际 %d/%q", rec.Code, rec.Header().Get("X-Authed"))
		}

		bad := httptest.NewRequest(http.MethodGet, "/api/sleep", nil)
		bad.Header.Set("Authorization", "Bearer wrong")
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, bad)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("错令牌应 401，实际 %d", rec.Code)
		}
	})

	t.Run("health 与登录入口公开", func(t *testing.T) {
		for _, p := range []string{"/api/health", "/api/auth/login", "/api/auth/me"} {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("%s 应公开，实际 %d", p, rec.Code)
			}
		}
	})

	t.Run("ingest 自己认令牌，但有会话时打标记供网页导入", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/ingest/hae", nil))
		if rec.Code != http.StatusOK || rec.Header().Get("X-Authed") != "false" {
			t.Fatalf("无会话的 ingest 仍应放行给 handler，实际 %d/%q", rec.Code, rec.Header().Get("X-Authed"))
		}

		lw := httptest.NewRecorder()
		s.SetCookie(lw, httptest.NewRequest(http.MethodPost, "/api/auth/login", nil))
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, requestWithCookie(t, lw, "/api/ingest/hae"))
		if rec.Header().Get("X-Authed") != "true" {
			t.Fatal("带会话的 ingest 应带上已认证标记")
		}
	})

	t.Run("未启用登录时全部放行", func(t *testing.T) {
		open := New("").Middleware(http.HandlerFunc(next))
		rec := httptest.NewRecorder()
		open.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/sleep", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("未启用登录应放行，实际 %d", rec.Code)
		}
	})
}

func TestLoginAndMe(t *testing.T) {
	s := New("secret")
	r := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"token":"wrong"}`))
	rec := httptest.NewRecorder()
	s.login(rec, r)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("错令牌应 401，实际 %d", rec.Code)
	}

	r = httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"token":"secret"}`))
	loginRec := httptest.NewRecorder()
	s.login(loginRec, r)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("对令牌应 200，实际 %d body=%s", loginRec.Code, loginRec.Body.String())
	}
	var state authState
	if err := json.Unmarshal(loginRec.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if !state.Required || !state.Authenticated {
		t.Fatalf("登录响应不符: %+v", state)
	}

	rec = httptest.NewRecorder()
	s.me(rec, requestWithCookie(t, loginRec, "/api/auth/me"))
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if !state.Required || !state.Authenticated {
		t.Fatalf("已登录 me 不符: %+v", state)
	}
}
