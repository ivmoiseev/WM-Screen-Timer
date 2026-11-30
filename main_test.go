package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func timerRequest(t *testing.T, app *App, body string, status int) Snapshot {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/api/state", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.api(w, r)
	if w.Code != status {
		t.Fatalf("%s: got %d, want %d: %s", body, w.Code, status, w.Body)
	}
	var snapshot Snapshot
	if status == http.StatusOK {
		if err := json.Unmarshal(w.Body.Bytes(), &snapshot); err != nil {
			t.Fatal(err)
		}
	}
	return snapshot
}

func TestAdjustmentAndReset(t *testing.T) {
	for _, mode := range []string{"up", "down"} {
		t.Run(mode, func(t *testing.T) {
			app := &App{settings: Settings{Timer: Timer{Mode: mode, Seconds: 90}}, started: time.Now().Add(-20 * time.Second)}
			for _, action := range []string{`{"action":"reset"}`, `{"action":"preset","index":0}`} {
				if strings.Contains(action, "preset") {
					app.settings.Normal, app.settings.Alert = "#ffffff", "#ff0000"
					app.settings.Presets = []Preset{{Name: "Short", Timer: Timer{Mode: mode, Seconds: 30}}}
				}
				timerRequest(t, app, action, http.StatusConflict)
			}
			for _, step := range []struct {
				body    string
				seconds int
			}{
				{`{"action":"adjust","delta":60}`, 150},
				{`{"action":"adjust","delta":-10}`, 140},
				{`{"action":"adjust","delta":10}`, 150},
				{`{"action":"adjust","delta":-1}`, 149},
				{`{"action":"adjust","delta":1}`, 150},
				{`{"action":"adjust","delta":-60}`, 90},
				{`{"action":"adjust","delta":1}`, 91},
			} {
				state := timerRequest(t, app, step.body, http.StatusOK)
				if state.Status != "running" || state.Seconds != step.seconds || state.Settings.Seconds != 90 || state.Elapsed < 20 {
					t.Fatalf("unexpected state: %+v", state)
				}
			}
			paused := timerRequest(t, app, `{"action":"pause"}`, http.StatusOK)
			state := timerRequest(t, app, `{"action":"adjust","delta":1}`, http.StatusOK)
			if state.Status != "paused" || state.Seconds != 92 || state.Elapsed != paused.Elapsed {
				t.Fatalf("unexpected paused state: %+v", state)
			}
			state = timerRequest(t, app, `{"action":"reset"}`, http.StatusOK)
			if state.Status != "ready" || state.Seconds != 90 || state.Elapsed != 0 {
				t.Fatalf("reset: %+v", state)
			}
		})
	}
}

func TestAdjustmentFinishesOnce(t *testing.T) {
	app := &App{settings: Settings{Timer: Timer{Mode: "down", Seconds: 62}}, elapsed: 3 * time.Second}
	timerRequest(t, app, `{"action":"adjust","delta":3}`, http.StatusBadRequest)
	state := timerRequest(t, app, `{"action":"adjust","delta":-60}`, http.StatusOK)
	if state.Status != "finished" || state.Elapsed != 2 || state.Seconds != 2 || state.Finish != 1 {
		t.Fatalf("finished: %+v", state)
	}
	timerRequest(t, app, `{"action":"adjust","delta":1}`, http.StatusConflict)
	state = timerRequest(t, app, `{"action":"start"}`, http.StatusOK)
	if state.Seconds != 62 || state.Status != "running" || state.Finish != 1 {
		t.Fatalf("restart: %+v", state)
	}
}

func TestAdjustmentLimits(t *testing.T) {
	app := &App{settings: Settings{Timer: Timer{Mode: "down", Seconds: 1}}}
	if state := timerRequest(t, app, `{"action":"adjust","delta":-60}`, http.StatusOK); state.Seconds != 1 {
		t.Fatal(state)
	}
	app.settings.Seconds = maxSeconds - 1
	if state := timerRequest(t, app, `{"action":"adjust","delta":60}`, http.StatusOK); state.Seconds != maxSeconds {
		t.Fatal(state)
	}
}

func TestNetworkAddressesRespectListener(t *testing.T) {
	loopback := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8090}
	if addresses := networkAddresses(loopback, "tcp4"); len(addresses) != 0 {
		t.Fatal(addresses)
	}
	wildcard := &net.TCPAddr{IP: net.IPv4zero, Port: 8090}
	for _, address := range networkAddresses(wildcard, "tcp4") {
		host, port, err := net.SplitHostPort(strings.TrimPrefix(address.URL, "http://"))
		_, subnet, subnetErr := net.ParseCIDR(address.Subnet)
		ip := net.ParseIP(host)
		if err != nil || port != "8090" || ip.To4() == nil || ip.IsLoopback() || subnetErr != nil || !subnet.Contains(ip) {
			t.Fatalf("invalid address: %+v", address)
		}
		for _, match := range networkAddresses(&net.TCPAddr{IP: ip, Port: 8090}, "tcp4") {
			if match.URL != address.URL {
				t.Fatalf("unexpected bound address: %+v", match)
			}
		}
	}
}

func TestOvertime(t *testing.T) {
	app := &App{settings: Settings{Timer: Timer{Mode: "down", Seconds: 90}, Continue: true}, started: time.Now().Add(-95 * time.Second)}
	state := timerRequest(t, app, `{"action":"adjust","delta":-1}`, http.StatusOK)
	if state.Status != "running" || state.Elapsed < 95 || state.Seconds != 89 || state.Finish != 1 {
		t.Fatalf("overtime: %+v", state)
	}
	state = timerRequest(t, app, `{"action":"adjust","delta":60}`, http.StatusOK)
	if state.Status != "running" || state.Seconds != 149 || state.Finish != 1 {
		t.Fatal(state)
	}
	timerRequest(t, app, `{"action":"reset"}`, http.StatusConflict)
	state = timerRequest(t, app, `{"action":"adjust","delta":-60}`, http.StatusOK)
	if state.Status != "running" || state.Finish != 2 {
		t.Fatal(state)
	}
	state = timerRequest(t, app, `{"action":"pause"}`, http.StatusOK)
	if state.Status != "paused" || state.Elapsed < 95 || state.Finish != 2 {
		t.Fatal(state)
	}
	state = timerRequest(t, app, `{"action":"start"}`, http.StatusOK)
	if state.Status != "running" || state.Elapsed < 95 || state.Finish != 2 {
		t.Fatal(state)
	}
	state = timerRequest(t, app, `{"action":"reset"}`, http.StatusOK)
	if state.Status != "ready" || state.Elapsed != 0 || state.Seconds != 90 {
		t.Fatalf("reset in overtime: %+v", state)
	}
}
