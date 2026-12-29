package signer

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"slices"
	"sync"
	"time"
)

const (
	maxConnections = 100
	maxLines       = 20 // of a minute about connections that fail, so that nobody fills the disk
)

// ServeGate lets the UI on another machine use the socket of the signer until ctx ends. The gate has no
// access to the CA key. The signer checks every request itself.
func ServeGate(ctx context.Context, listener net.Listener, socket string, own Identity, pins []Pin) error {
	_, transport := Client{Socket: socket}.transport()
	signer := http.Client{Timeout: 4 * time.Second, Transport: transport} // shorter than the UI waits
	routes := http.NewServeMux()
	for _, route := range []string{"POST /sign", "POST /revoke", "GET /crl", "GET /status"} {
		routes.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) { forward(&signer, w, r) })
	}
	server := &http.Server{Handler: routes, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second,
		IdleTimeout: 10 * time.Second, MaxHeaderBytes: 16 << 10, ErrorLog: log.New(&fewLines{}, "", 0)}
	// The own key is accepted for the health check, which goes the same way as the UI
	accepted := own.tlsConfig(append(slices.Clone(pins), own.Pin))
	ended := make(chan error, 1)
	go func() {
		ended <- server.Serve(tls.NewListener(&fewConnections{Listener: listener, free: make(chan struct{}, maxConnections)}, accepted))
	}()
	select {
	case err := <-ended:
		return err
	case <-ctx.Done():
	}
	last, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return server.Shutdown(last)
}

// forward passes on method, path and body, but nothing else of the request.
func forward(signer *http.Client, w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		answer(w, http.StatusRequestEntityTooLarge, message{Error: "the request is too large"})
		return
	}
	if err != nil {
		answer(w, http.StatusBadRequest, message{Error: "the request cannot be read"})
		return
	}
	ask, err := http.NewRequestWithContext(r.Context(), r.Method, "http://signer"+r.URL.Path, bytes.NewReader(body))
	if err != nil {
		answer(w, http.StatusBadRequest, message{Error: "the request cannot be read"})
		return
	}
	result, err := signer.Do(ask)
	if err != nil {
		log.Printf("%s: %v", r.Pattern, err)
		answer(w, http.StatusServiceUnavailable, message{Error: "the signer behind the gate does not answer"})
		return
	}
	defer func() { _ = result.Body.Close() }()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(result.StatusCode)
	_, _ = io.Copy(w, result.Body)
}

// fewConnections waits with new connections while too many are open.
type fewConnections struct {
	net.Listener
	free chan struct{}
}

type countedConn struct {
	net.Conn
	closed sync.Once
	free   chan struct{}
}

func (l *fewConnections) Accept() (net.Conn, error) {
	l.free <- struct{}{}
	conn, err := l.Listener.Accept()
	if err != nil {
		<-l.free
		return nil, err
	}
	return &countedConn{Conn: conn, free: l.free}, nil
}

func (c *countedConn) Close() error {
	c.closed.Do(func() { <-c.free })
	return c.Conn.Close()
}

// fewLines drops lines if there are too many in a minute.
type fewLines struct {
	mu    sync.Mutex
	since time.Time
	lines int
}

func (f *fewLines) Write(line []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if time.Since(f.since) > time.Minute {
		f.since, f.lines = time.Now(), 0
	}
	switch f.lines++; {
	case f.lines < maxLines:
		log.Printf("%s", bytes.TrimSpace(line))
	case f.lines == maxLines:
		log.Print("more failed connections follow, they are not logged for a minute")
	}
	return len(line), nil
}
