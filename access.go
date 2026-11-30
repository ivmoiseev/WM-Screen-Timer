package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
)

const sessionCookie = "wm_timer_session"
const screenCookie = "wm_timer_screen"

type networkSettings struct {
	Interface string `json:"interface"`
	IP        string `json:"ip"`
	Token     string `json:"token"`
}

type networkAccess struct {
	token      string
	file       string
	addresses  func() []NetworkAddress
	mu         sync.Mutex
	preference networkSettings
}

func loadNetworkAccess(path string, addresses func() []NetworkAddress) (*networkAccess, error) {
	var saved networkSettings
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, &saved); err != nil {
			return nil, fmt.Errorf("read network settings: %w", err)
		}
		token, err := base64.RawURLEncoding.DecodeString(saved.Token)
		if err != nil || len(token) != 24 {
			return nil, fmt.Errorf("invalid access token in %s", path)
		}
	case os.IsNotExist(err):
		var random [24]byte
		if _, err := rand.Read(random[:]); err != nil {
			return nil, err
		}
		saved.Token = base64.RawURLEncoding.EncodeToString(random[:])
		if err := saveJSON(path, saved); err != nil {
			return nil, fmt.Errorf("save network settings: %w", err)
		}
	default:
		return nil, err
	}
	return &networkAccess{token: saved.Token, file: path, addresses: addresses, preference: saved}, nil
}

func sameOrigin(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return err == nil && parsed.Host == r.Host && parsed.Scheme == scheme
}

func localRequest(r *http.Request) bool {
	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(remote)
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = strings.Trim(r.Host, "[]")
	}
	if ip.IsLoopback() {
		return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
	}
	// On an explicitly bound LAN address, allow the same machine to open the tray link.
	local, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	return ok && ip != nil && ip.Equal(local.IP) && ip.Equal(net.ParseIP(host))
}

func (n *networkAccess) matches(token string) bool {
	return subtle.ConstantTimeCompare([]byte(token), []byte(n.token)) == 1
}

func (n *networkAccess) screenToken() string {
	mac := hmac.New(sha256.New, []byte(n.token))
	mac.Write([]byte("WM Screen Timer screen access"))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:24])
}

func (n *networkAccess) protect(next http.HandlerFunc) http.HandlerFunc {
	return n.protectPage(next, false)
}

func (n *networkAccess) protectPage(next http.HandlerFunc, allowScreen bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		cookie, err := r.Cookie(sessionCookie)
		authorized := localRequest(r) || (err == nil && n.matches(cookie.Value))
		if !authorized && allowScreen && r.Method == http.MethodGet {
			screen, err := r.Cookie(screenCookie)
			authorized = err == nil && subtle.ConstantTimeCompare([]byte(screen.Value), []byte(n.screenToken())) == 1
		}
		if !authorized {
			http.Error(w, "access token required", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	if r.Header.Get("Content-Type") != "application/json" {
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	return decoder.Decode(target) == nil && decoder.Decode(new(any)) == io.EOF
}

func (n *networkAccess) session(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !sameOrigin(r) {
		http.Error(w, "origin denied", http.StatusForbidden)
		return
	}
	var credentials struct {
		Token string `json:"token"`
	}
	if !decodeJSON(w, r, &credentials) {
		http.Error(w, "invalid access token", http.StatusUnauthorized)
		return
	}
	name := sessionCookie
	if !n.matches(credentials.Token) {
		if subtle.ConstantTimeCompare([]byte(credentials.Token), []byte(n.screenToken())) != 1 {
			http.Error(w, "invalid access token", http.StatusUnauthorized)

			return
		}
		name = screenCookie
	}
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: credentials.Token, Path: "/api/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil,
	})
	w.WriteHeader(http.StatusNoContent)
}

func selectedAddress(addresses []NetworkAddress, preferred networkSettings) *NetworkAddress {
	var fallback *NetworkAddress
	for i := range addresses {
		address := &addresses[i]
		if address.Interface != preferred.Interface {
			continue
		}
		if address.IP == preferred.IP {
			return address
		}
		if fallback == nil {
			fallback = address
		}
	}
	if fallback == nil && len(addresses) > 0 {
		fallback = &addresses[0]
	}
	return fallback
}

func (n *networkAccess) settings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	addresses := n.addresses()
	n.mu.Lock()
	defer n.mu.Unlock()
	if r.Method == http.MethodPost {
		if !sameOrigin(r) {
			http.Error(w, "origin denied", http.StatusForbidden)
			return
		}
		var choice struct {
			Interface string `json:"interface"`
			IP        string `json:"ip"`
		}
		if !decodeJSON(w, r, &choice) {
			http.Error(w, "invalid settings", http.StatusBadRequest)
			return
		}
		next := networkSettings{Interface: choice.Interface, IP: choice.IP, Token: n.token}
		selected := selectedAddress(addresses, next)
		if selected == nil || selected.Interface != choice.Interface || selected.IP != choice.IP {
			http.Error(w, "interface address unavailable", http.StatusBadRequest)
			return
		}
		if err := saveJSON(n.file, next); err != nil {
			log.Print(err)
			http.Error(w, "network settings could not be saved", http.StatusInternalServerError)
			return
		}
		n.preference = next
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		Addresses   []NetworkAddress `json:"addresses"`
		Selected    *NetworkAddress  `json:"selected"`
		Token       string           `json:"token"`
		ScreenToken string           `json:"screenToken"`
	}{addresses, selectedAddress(addresses, n.preference), n.token, n.screenToken()})
}
