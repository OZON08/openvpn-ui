package signer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

const maxBody = 64 << 10

type message struct {
	CSR         string `json:"csr,omitempty"`
	Days        int    `json:"days,omitempty"`
	Serial      string `json:"serial,omitempty"`
	Certificate string `json:"certificate,omitempty"`
	CRL         string `json:"crl,omitempty"`
	Error       string `json:"error,omitempty"`
}

// Serve answers on the socket of the web process and on the one of the administrator until ctx ends.
func Serve(ctx context.Context, a *Authority, socket, adminSocket string) error {
	web := http.NewServeMux()
	web.HandleFunc("POST /sign", handle(func(m message) (any, error) {
		cert, err := a.Sign([]byte(m.CSR), m.Days)
		return message{Certificate: string(cert)}, err
	}))
	web.HandleFunc("POST /revoke", handle(func(m message) (any, error) {
		crl, err := a.Revoke(m.Serial)
		return message{CRL: string(crl)}, err
	}))
	web.HandleFunc("GET /crl", handle(func(message) (any, error) {
		crl, err := a.CRL()
		return message{CRL: string(crl)}, err
	}))
	web.HandleFunc("GET /status", handle(func(message) (any, error) { return a.Status(), nil }))
	admin := http.NewServeMux()
	admin.HandleFunc("POST /sign-server", handle(func(m message) (any, error) {
		cert, err := a.SignServer([]byte(m.CSR))
		return message{Certificate: string(cert)}, err
	}))

	ended := make(chan error, 2)
	var servers []*http.Server
	defer func() {
		for _, server := range servers {
			_ = server.Close()
		}
	}()
	for _, s := range []struct {
		path    string
		mode    os.FileMode
		handler http.Handler
	}{{socket, 0o660, web}, {adminSocket, 0o600, admin}} {
		listener, err := listen(s.path, s.mode)
		if err != nil {
			return err
		}
		server := &http.Server{Handler: s.handler, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 16 << 10}
		servers = append(servers, server)
		go func() { ended <- server.Serve(listener) }()
	}
	select {
	case err := <-ended:
		return err
	case <-ctx.Done():
	}
	// Requests that have begun may finish
	last, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return errors.Join(servers[0].Shutdown(last), servers[1].Shutdown(last))
}

// listen replaces the socket of a former start, but no other file.
func listen(path string, mode os.FileMode) (net.Listener, error) {
	if info, err := os.Lstat(path); err == nil {
		if info.Mode().Type() != os.ModeSocket {
			return nil, fmt.Errorf("%s is not a socket", path)
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	return listener, os.Chmod(path, mode)
}

// handle reads exactly one message, and hides internal errors from the caller.
func handle(action func(message) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var request message
		if r.Method == http.MethodPost {
			body := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
			body.DisallowUnknownFields()
			err := body.Decode(&request)
			if err == nil && !errors.Is(body.Decode(&struct{}{}), io.EOF) {
				err = errors.New("more than one message")
			}
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				answer(w, http.StatusRequestEntityTooLarge, message{Error: "the request is too large"})
				return
			}
			if err != nil {
				answer(w, http.StatusBadRequest, message{Error: "the request cannot be read"})
				return
			}
		}
		result, err := action(request)
		switch {
		case err == nil:
			if r.Method == http.MethodPost {
				log.Printf("%s: done", r.Pattern)
			}
			answer(w, http.StatusOK, result)
		case errors.Is(err, ErrRefused):
			log.Printf("%s: %v", r.Pattern, err)
			answer(w, http.StatusUnprocessableEntity, message{Error: err.Error()})
		case errors.Is(err, ErrLimit):
			log.Printf("%s: %v", r.Pattern, err)
			answer(w, http.StatusTooManyRequests, message{Error: err.Error()})
		default:
			log.Printf("%s: %v", r.Pattern, err)
			answer(w, http.StatusInternalServerError, message{Error: "internal error, see the log of the signer"})
		}
	}
}

func answer(w http.ResponseWriter, status int, content any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(content)
}
