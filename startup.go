package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"syscall"
	"time"
)

const defaultListen = "0.0.0.0:8090"

func listenForTimer(address string, automatic bool) (net.Listener, string, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, "", err
	}
	network := "tcp"
	if net.ParseIP(host).To4() != nil {
		network = "tcp4"
	} else if net.ParseIP(host) != nil {
		network = "tcp6"
	}
	listener, err := net.Listen(network, address)
	if !automatic || err == nil || !unavailablePort(err) {
		return listener, network, err
	}
	for _, port := range []string{"8091", "8092"} {
		listener, err = net.Listen(network, net.JoinHostPort(host, port))
		if err == nil || !unavailablePort(err) {
			return listener, network, err
		}
	}
	return nil, network, fmt.Errorf("порты 8090, 8091 и 8092 недоступны. Закройте приложение, которое занимает порт, или укажите другой порт через -listen: %w", err)
}

func unavailablePort(err error) bool {
	return errors.Is(err, syscall.EADDRINUSE) || windowsPortUnavailable(err)
}

type runningInstance struct {
	URL string `json:"url"`
	ID  string `json:"id"`
}

const instanceEndpoint = "/api/local-instance"

func newRunningInstance(base string) (runningInstance, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return runningInstance{}, err
	}
	return runningInstance{URL: base, ID: hex.EncodeToString(id[:])}, nil
}

func (instance runningInstance) identify(w http.ResponseWriter, r *http.Request) {
	if !localRequest(r) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte(instance.ID))
}

func findRunningPanel(path string) (string, error) {
	transport := &http.Transport{DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 350 * time.Millisecond,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	deadline := time.Now().Add(3 * time.Second)
	for {
		var instance runningInstance
		if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &instance) == nil {
			address, err := url.Parse(instance.URL)
			if err == nil && address.Scheme == "http" && address.Port() != "" &&
				net.ParseIP(address.Hostname()) != nil && instance.URL == "http://"+address.Host && len(instance.ID) == 32 {
				response, err := client.Get(instance.URL + instanceEndpoint)
				if err == nil {
					body, readErr := io.ReadAll(io.LimitReader(response.Body, 33))
					response.Body.Close()
					if response.StatusCode == http.StatusOK && readErr == nil && string(body) == instance.ID {
						return instance.URL + "/", nil
					}
				}
			}
		}
		if time.Now().After(deadline) {
			return "", errors.New("таймер уже запущен, но его панель пока недоступна. Проверьте значок WM Screen Timer в трее")
		}
		time.Sleep(100 * time.Millisecond)
	}
}
