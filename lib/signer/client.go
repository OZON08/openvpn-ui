package signer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// ErrUnavailable means that the signer did not answer. Whether it did its work is then unknown.
var ErrUnavailable = errors.New("the signer does not answer")

// The gate waits 4 seconds for the signer, so it can still tell that the signer is down.
const actionTimeout = 5 * time.Second

// Client talks to the signer behind a socket, or behind a gate on another machine.
type Client struct {
	Socket  string
	Address string // host and port of the gate, instead of Socket
	Own     Identity
	Pins    []Pin // of the gate
}

func (c Client) transport() (scheme string, transport *http.Transport) {
	if c.Address != "" {
		return "https", &http.Transport{DisableKeepAlives: true, TLSClientConfig: c.Own.tlsConfig(c.Pins),
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return new(net.Dialer).DialContext(ctx, "tcp", c.Address)
			}}
	}
	return "http", &http.Transport{DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "unix", c.Socket)
		}}
}

// unavailable keeps the reason. The gate tells with an alert that it does not know the key.
func unavailable(err error) error {
	var alert *net.OpError
	if errors.As(err, &alert) && alert.Op == "remote error" {
		return fmt.Errorf("%w: %w: %w", ErrUnavailable, ErrNotAccepted, err)
	}
	return fmt.Errorf("%w: %w", ErrUnavailable, err)
}

// Sign returns a certificate for a client.
func (c Client) Sign(csrPEM []byte, days int) ([]byte, error) {
	result, err := call[message](c, http.MethodPost, "/sign", message{CSR: string(csrPEM), Days: days}, actionTimeout)
	return []byte(result.Certificate), err
}

// SignServer only works with the socket of the administrator.
func (c Client) SignServer(csrPEM []byte) ([]byte, error) {
	result, err := call[message](c, http.MethodPost, "/sign-server", message{CSR: string(csrPEM)}, actionTimeout)
	return []byte(result.Certificate), err
}

// Revoke returns the new list.
func (c Client) Revoke(serial string) ([]byte, error) {
	result, err := call[message](c, http.MethodPost, "/revoke", message{Serial: serial}, actionTimeout)
	return []byte(result.CRL), err
}

// CRL returns the current list.
func (c Client) CRL() ([]byte, error) {
	result, err := call[message](c, http.MethodGet, "/crl", message{}, actionTimeout)
	return []byte(result.CRL), err
}

// Status tells how the authority is doing. The start page waits for it, so it gives up early.
func (c Client) Status() (Status, error) {
	return call[Status](c, http.MethodGet, "/status", message{}, 2*time.Second)
}

func call[T any](c Client, method, path string, request message, timeout time.Duration) (result T, err error) {
	body, err := json.Marshal(request)
	if err != nil {
		return result, err
	}
	scheme, transport := c.transport()
	ask, err := http.NewRequest(method, scheme+"://signer"+path, bytes.NewReader(body))
	if err != nil {
		return result, err
	}
	client := http.Client{Timeout: timeout, Transport: transport}
	response, err := client.Do(ask)
	if err != nil {
		return result, unavailable(err)
	}
	defer func() { _ = response.Body.Close() }()
	text, err := io.ReadAll(io.LimitReader(response.Body, 16<<20))
	if err != nil {
		return result, unavailable(err)
	}
	if response.StatusCode == http.StatusOK {
		return result, json.Unmarshal(text, &result)
	}
	var failure message
	if json.Unmarshal(text, &failure) != nil || failure.Error == "" {
		failure.Error = response.Status
	}
	for status, kind := range map[int]error{http.StatusUnprocessableEntity: ErrRefused, http.StatusTooManyRequests: ErrLimit,
		http.StatusServiceUnavailable: ErrUnavailable} {
		if response.StatusCode == status {
			return result, fmt.Errorf("%w%s", kind, strings.TrimPrefix(failure.Error, kind.Error()))
		}
	}
	return result, fmt.Errorf("signer: %s", failure.Error)
}
