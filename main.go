package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

//go:embed web/* branding/wm-screen-timer.ico
var assets embed.FS

type Timer struct {
	Mode    string `json:"mode"`
	Seconds int    `json:"seconds"`
}
type Preset struct {
	Name string `json:"name"`
	Timer
}
type Settings struct {
	Timer
	Warning  int      `json:"warning"`
	Normal   string   `json:"normal"`
	Alert    string   `json:"alert"`
	Sound    bool     `json:"sound"`
	Continue bool     `json:"continue"`
	Presets  []Preset `json:"presets"`
}
type Snapshot struct {
	Settings    Settings `json:"settings"`
	Seconds     int      `json:"seconds"`
	Elapsed     float64  `json:"elapsed"`
	Status      string   `json:"status"`
	Finish      uint64   `json:"finish"`
	ClockMillis int64    `json:"clockMillis"`
	ClockOffset int      `json:"clockOffset"`
}
type App struct {
	mu       sync.Mutex
	settings Settings
	file     string
	elapsed  time.Duration
	started  time.Time
	finish   uint64
	done     bool
	reached  bool
	offset   int
}

const maxSeconds = 359999

var colorPattern = regexp.MustCompile("^#[0-9a-fA-F]{6}$")

func (t Timer) valid() bool {
	return (t.Mode == "up" || t.Mode == "down") && t.Seconds >= 1 && t.Seconds <= maxSeconds
}

func (s Settings) valid() bool {
	if !s.Timer.valid() || s.Warning < 0 || s.Warning > 359999 || !colorPattern.MatchString(s.Normal) || !colorPattern.MatchString(s.Alert) || len(s.Presets) > 24 {
		return false
	}
	for _, p := range s.Presets {
		if len(p.Name) == 0 || len([]rune(p.Name)) > 40 || !p.Timer.valid() {
			return false
		}
	}
	return true
}

func (a *App) save(s Settings) error {
	return saveJSON(a.file, s)
}

func saveJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "settings-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func (a *App) update(now time.Time) time.Duration {
	elapsed := a.elapsed
	if !a.started.IsZero() {
		elapsed += now.Sub(a.started)
	}
	limit := time.Duration(a.settings.Seconds+a.offset) * time.Second
	if !a.done {
		reached := elapsed >= limit
		if reached && !a.reached {
			a.finish++
		}
		a.reached = reached
		if reached && !a.settings.Continue {
			a.elapsed, a.started, a.done = limit, time.Time{}, true
			return limit
		}
	}
	return elapsed
}

func (a *App) reset() {
	a.elapsed, a.started, a.done = 0, time.Time{}, false
	a.offset, a.reached = 0, false
}

func (a *App) api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var action struct {
		Action   string   `json:"action"`
		Settings Settings `json:"settings"`
		Seconds  int      `json:"seconds"`
		Index    int      `json:"index"`
		Delta    int      `json:"delta"`
	}
	if r.Method == http.MethodPost {
		if !sameOrigin(r) {
			http.Error(w, "origin denied", http.StatusForbidden)
			return
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
		if r.Header.Get("Content-Type") != "application/json" || decoder.Decode(&action) != nil || decoder.Decode(new(any)) != io.EOF {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	elapsed := a.update(now)
	if r.Method == http.MethodPost {
		switch action.Action {
		case "start":
			if a.done {
				a.reset()
			}
			if a.started.IsZero() {
				a.started = now
			}
		case "pause":
			a.elapsed, a.started = elapsed, time.Time{}
		case "reset":
			if !a.started.IsZero() && !(a.settings.Mode == "down" && a.reached) {
				http.Error(w, "pause before resetting", http.StatusConflict)
				return
			}
			a.reset()
		case "adjust":
			switch action.Delta {
			case -60, -10, -1, 1, 10, 60:
			default:
				http.Error(w, "invalid adjustment", http.StatusBadRequest)
				return
			}
			if a.done {
				http.Error(w, "timer has finished", http.StatusConflict)
				return
			}
			seconds := min(max(a.settings.Seconds+a.offset+action.Delta, 1), maxSeconds)
			a.offset = seconds - a.settings.Seconds
		case "settings", "preset":
			next := action.Settings
			if action.Action == "preset" {
				if action.Index < 0 || action.Index >= len(a.settings.Presets) {
					http.Error(w, "invalid preset", http.StatusBadRequest)
					return
				}
				next = a.settings
				next.Timer = next.Presets[action.Index].Timer
			}
			if !next.valid() {
				http.Error(w, "invalid settings", http.StatusBadRequest)
				return
			}
			restarts := next.Timer != a.settings.Timer || action.Action == "preset"
			if restarts && !a.started.IsZero() {
				http.Error(w, "pause before changing timer or preset", http.StatusConflict)
				return
			}
			if err := a.save(next); err != nil {
				log.Print(err)
				http.Error(w, "settings could not be saved", http.StatusInternalServerError)
				return
			}
			if restarts {
				a.reset()
			}
			a.settings = next
		default:
			http.Error(w, "unknown action", http.StatusBadRequest)
			return
		}
	}
	elapsed = a.update(now)
	status := "ready"
	switch {
	case a.done:
		status = "finished"
	case !a.started.IsZero():
		status = "running"
	case elapsed > 0:
		status = "paused"
	}
	w.Header().Set("Content-Type", "application/json")
	_, clockOffset := now.Zone()
	json.NewEncoder(w).Encode(Snapshot{
		Settings: a.settings, Seconds: a.settings.Seconds + a.offset,
		Elapsed: elapsed.Seconds(), Status: status, Finish: a.finish,
		ClockMillis: now.UnixMilli(), ClockOffset: clockOffset,
	})
}

func main() {
	listen := flag.String("listen", defaultListen, "HTTP listen address")
	noTray := flag.Bool("no-tray", false, "run without notification area icon")
	flag.Parse()
	automaticPort := true
	flag.Visit(func(option *flag.Flag) {
		if option.Name == "listen" {
			automaticPort = false
		}
	})
	if err := run(*listen, automaticPort, *noTray); err != nil {
		log.Print(err)
		if !*noTray {
			showStartupError(err.Error())
		}
		os.Exit(1)
	}
}

func run(listen string, automaticPort, noTray bool) (runErr error) {
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("не удалось найти папку программы: %w", err)
	}
	dir := filepath.Dir(executable)
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	instancePath, err := instanceRecordPath()
	if err != nil {
		return fmt.Errorf("не удалось найти папку временных данных: %w", err)
	}
	release, alreadyRunning, err := claimInstance(instancePath)
	if err != nil {
		return fmt.Errorf("не удалось проверить, запущен ли уже таймер: %w", err)
	}
	if alreadyRunning {
		panel, err := findRunningPanel(instancePath)
		if err != nil {
			return err
		}
		if noTray {
			fmt.Println(panel)
			return nil
		}
		return openPanel(panel)
	}
	if release != nil {
		defer release()
	}
	logFile, err := os.OpenFile(filepath.Join(dir, "app.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err == nil {
		defer logFile.Close()
		previousLogOutput := log.Writer()
		log.SetOutput(io.MultiWriter(logFile, os.Stderr))
		defer func() {
			if runErr != nil {
				log.Print(runErr)
			}
			log.SetOutput(previousLogOutput)
		}()
	}
	a := &App{file: filepath.Join(dir, "settings.json"), settings: Settings{
		Timer: Timer{"down", 600}, Warning: 60, Normal: "#ffffff", Alert: "#ff524d",
		Presets: []Preset{{"05:00", Timer{"down", 300}}, {"10:00", Timer{"down", 600}}, {"15:00", Timer{"down", 900}}},
	}}
	if raw, err := os.ReadFile(a.file); err == nil {
		var saved Settings
		if json.Unmarshal(raw, &saved) == nil && saved.valid() {
			a.settings = saved
		} else {
			log.Print("Invalid settings.json, using defaults")
		}
	} else if !os.IsNotExist(err) {
		log.Print(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		switch path {
		case "/", "/screen":
			path = "/index.html"
		case "/favicon.ico":
			body, _ := assets.ReadFile("branding/wm-screen-timer.ico")
			w.Header().Set("Content-Type", "image/x-icon")
			http.ServeContent(w, r, path, time.Time{}, bytes.NewReader(body))
			return
		case "/app.js", "/i18n.js", "/locales.json", "/style.css", "/qr.js", "/qr-license.txt":
		default:
			http.NotFound(w, r)
			return
		}
		body, _ := assets.ReadFile("web" + path)
		http.ServeContent(w, r, path, time.Time{}, bytes.NewReader(body))
	})
	listener, network, err := listenForTimer(listen, automaticPort)
	if err != nil {
		return fmt.Errorf("не удалось запустить веб-сервер (%s): %w", listen, err)
	}
	defer listener.Close()
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	access, err := loadNetworkAccess(filepath.Join(dir, "network.json"), func() []NetworkAddress {
		return networkAddresses(listener.Addr().(*net.TCPAddr), network)
	})
	if err != nil {
		return fmt.Errorf("не удалось загрузить сетевые настройки. Проверьте файл network.json и права записи в папку программы: %w", err)
	}
	mux.HandleFunc("/api/state", access.protect(a.api))
	mux.HandleFunc("GET /api/screen-state", access.protectPage(a.api, true))
	mux.HandleFunc("/api/network", access.protect(access.settings))
	mux.HandleFunc("POST /api/session", access.session)
	if host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	if host == "::" {
		host = "::1"
	}
	base := "http://" + net.JoinHostPort(host, port)
	if release != nil {
		instance, err := newRunningInstance(base)
		if err != nil {
			return fmt.Errorf("не удалось зарегистрировать запущенный таймер: %w", err)
		}
		mux.HandleFunc("GET "+instanceEndpoint, instance.identify)
		if err := saveJSON(instancePath, instance); err != nil {
			return fmt.Errorf("не удалось записать данные о запуске. Проверьте права записи в папку программы: %w", err)
		}
		defer os.Remove(instancePath)
	}
	log.Print("Панель управления: ", base+"/")
	fmt.Println(base)
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second}
	if !noTray {
		go runTray(base, func() { server.Close() })
	}
	if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("веб-сервер остановлен: %w", err)
	}
	return nil
}
