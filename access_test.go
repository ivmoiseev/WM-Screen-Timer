package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestNetworkAccess(t *testing.T) {
	addresses := []NetworkAddress{
		{Interface: "Ethernet", IP: "192.168.10.2", URL: "http://192.168.10.2:8090"},
		{Interface: "Wi-Fi", IP: "192.168.20.2", URL: "http://192.168.20.2:8090"},
	}
	file := filepath.Join(t.TempDir(), "network.json")
	load := func() *networkAccess {
		t.Helper()
		access, err := loadNetworkAccess(file, func() []NetworkAddress { return addresses })
		if err != nil {
			t.Fatal(err)
		}
		return access
	}
	access := load()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/state", access.protect(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	mux.HandleFunc("/api/network", access.protect(access.settings))
	mux.HandleFunc("GET /api/screen-state", access.protectPage(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }, true))
	mux.HandleFunc("POST /api/session", access.session)
	perform := func(method, path, body, origin string, cookie *http.Cookie, remote string, expected int) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, "http://192.168.10.2:8090"+path, strings.NewReader(body))
		request.RemoteAddr = remote
		request.Header.Set("Content-Type", "application/json")
		if origin != "" {
			request.Header.Set("Origin", origin)
		}
		if cookie != nil {
			request.AddCookie(cookie)
		}
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, request)
		if recorder.Code != expected {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, recorder.Code, expected, recorder.Body)
		}
		return recorder
	}
	remote := "192.168.10.10:50001"
	perform("GET", "/api/state", "", "", nil, remote, http.StatusUnauthorized)
	perform("POST", "/api/state", "", "", nil, remote, http.StatusUnauthorized)
	perform("GET", "/api/network", "", "", nil, remote, http.StatusUnauthorized)
	perform("POST", "/api/session", `{"token":"wrong"}`, "", nil, remote, http.StatusUnauthorized)
	token := `{"token":"` + access.token + `"}`
	perform("POST", "/api/session", token, "http://other.example", nil, remote, http.StatusForbidden)
	login := perform("POST", "/api/session", token, "http://192.168.10.2:8090", nil, remote, http.StatusNoContent)
	cookies := login.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("unexpected session cookie: %v", cookies)
	}
	cookie := cookies[0]
	screenLogin := perform("POST", "/api/session", `{"token":"`+access.screenToken()+`"}`, "", nil, remote, http.StatusNoContent)
	screenCookies := screenLogin.Result().Cookies()
	if len(screenCookies) != 1 || screenCookies[0].Name != screenCookie {
		t.Fatalf("unexpected screen cookies: %v", screenCookies)
	}
	perform("GET", "/api/screen-state", "", "", nil, remote, http.StatusUnauthorized)
	perform("GET", "/api/screen-state", "", "", screenCookies[0], remote, http.StatusNoContent)
	perform("GET", "/api/screen-state", "", "", cookie, remote, http.StatusNoContent)
	perform("GET", "/api/state", "", "", screenCookies[0], remote, http.StatusUnauthorized)
	perform("POST", "/api/state", "", "", screenCookies[0], remote, http.StatusUnauthorized)
	perform("GET", "/api/network", "", "", screenCookies[0], remote, http.StatusUnauthorized)
	perform("GET", "/api/state", "", "", cookie, remote, http.StatusNoContent)
	perform("POST", "/api/network", `{"interface":"Wi-Fi","ip":"192.168.50.2"}`, "", cookie, remote, http.StatusBadRequest)
	choice := `{"interface":"Wi-Fi","ip":"192.168.20.2"}`
	perform("POST", "/api/network", choice, "http://other.example", cookie, remote, http.StatusForbidden)
	perform("POST", "/api/network", choice, "", cookie, remote, http.StatusOK)
	restored := load()
	if restored.token != access.token || restored.preference.Interface != "Wi-Fi" || restored.preference.IP != "192.168.20.2" {
		t.Fatal("network settings did not survive reload")
	}
	addresses[1].IP = "192.168.20.4"
	if got := selectedAddress(addresses, restored.preference); got != &addresses[1] {
		t.Fatal("did not find saved interface after IP change")
	}
}

func TestLocalRequest(t *testing.T) {
	for _, tc := range []struct {
		host, remote string
		allowed      bool
	}{
		{"127.0.0.1:8090", "127.0.0.1:50001", true},
		{"localhost:8090", "[::1]:50001", true},
		{"example.com:8090", "127.0.0.1:50001", false},
		{"localhost:8090", "192.168.10.2:50001", false},
	} {
		r := httptest.NewRequest("GET", "http://"+tc.host+"/", nil)
		r.RemoteAddr = tc.remote
		if localRequest(r) != tc.allowed {
			t.Errorf("wrong access for %s via %s", tc.host, tc.remote)
		}
	}
}
