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

// Client talks to the signer behind a socket.
type Client struct{ Socket string }

// Sign returns a certificate for a client.
func (c Client) Sign(csrPEM []byte, days int) ([]byte, error) {
	result, err := call[message](c, http.MethodPost, "/sign", message{CSR: string(csrPEM), Days: days})
	return []byte(result.Certificate), err
}

// SignServer only works with the socket of the administrator.
func (c Client) SignServer(csrPEM []byte) ([]byte, error) {
	result, err := call[message](c, http.MethodPost, "/sign-server", message{CSR: string(csrPEM)})
	return []byte(result.Certificate), err
}

// Revoke returns the new list.
func (c Client) Revoke(serial string) ([]byte, error) {
	result, err := call[message](c, http.MethodPost, "/revoke", message{Serial: serial})
	return []byte(result.CRL), err
}

// CRL returns the current list.
func (c Client) CRL() ([]byte, error) {
	result, err := call[message](c, http.MethodGet, "/crl", message{})
	return []byte(result.CRL), err
}

// Status tells how the authority is doing.
func (c Client) Status() (Status, error) {
	return call[Status](c, http.MethodGet, "/status", message{})
}

func call[T any](c Client, method, path string, request message) (result T, err error) {
	body, err := json.Marshal(request)
	if err != nil {
		return result, err
	}
	ask, err := http.NewRequest(method, "http://signer"+path, bytes.NewReader(body))
	if err != nil {
		return result, err
	}
	client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "unix", c.Socket)
		}}}
	response, err := client.Do(ask)
	if err != nil {
		return result, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer func() { _ = response.Body.Close() }()
	text, err := io.ReadAll(io.LimitReader(response.Body, 16<<20))
	if err != nil {
		return result, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if response.StatusCode == http.StatusOK {
		return result, json.Unmarshal(text, &result)
	}
	var failure message
	if json.Unmarshal(text, &failure) != nil || failure.Error == "" {
		failure.Error = response.Status
	}
	for status, kind := range map[int]error{http.StatusUnprocessableEntity: ErrRefused, http.StatusTooManyRequests: ErrLimit} {
		if response.StatusCode == status {
			return result, fmt.Errorf("%w%s", kind, strings.TrimPrefix(failure.Error, kind.Error()))
		}
	}
	return result, fmt.Errorf("signer: %s", failure.Error)
}
