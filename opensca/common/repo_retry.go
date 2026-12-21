package common

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/winezer0/opensca/v3/opensca/logs"
)

const (
	repositoryStatusError     = "repository returned HTTP %d"
	repositoryFailureLog      = "repository request failed endpoint=%s kind=%s"
	repositoryRetryLog        = "repository retry endpoint=%s next_attempt=%d delay=%s status=%d kind=%s"
	repositoryRetryDelay      = 250 * time.Millisecond
	repositoryMaxAttempts     = 2
	repositoryKindTimeout     = "timeout"
	repositoryKindTLS         = "tls_handshake_timeout"
	repositoryKindCertificate = "certificate_verification"
	repositoryKindCanceled    = "canceled"
	repositoryKindConnection  = "connection_interrupted"
	repositoryKindOther       = "request_or_content_error"
)

type repositoryAttempt struct {
	err    error
	status int
	retry  bool
	delay  time.Duration
	read   time.Duration
}

type repositoryReader struct {
	io.Reader
	err      error
	duration time.Duration
}

func (r *repositoryReader) Read(p []byte) (int, error) {
	start := time.Now()
	n, err := r.Reader.Read(p)
	r.duration += time.Since(start)
	if err != nil && err != io.EOF {
		r.err = err
	}
	return n, err
}

func repositoryAddress(base, route string) string {
	if route == "" {
		return base
	}
	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(route, "/")
}

// repositoryEndpoint omits user info, query and fragment even on failure paths.
func repositoryEndpoint(base, route string) string {
	u, err := url.Parse(repositoryAddress(base, route))
	if err != nil {
		return "invalid_endpoint"
	}
	u.User, u.RawQuery, u.Fragment = nil, "", ""
	return u.String()
}

func retryRepository(ctx context.Context, client RepositoryClient, route string, consume func(RepoConfig, io.Reader) error, repo RepoConfig) error {
	var result repositoryAttempt
	for attempt := 0; attempt < repositoryMaxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		result = requestRepository(ctx, client, route, consume, repo)
		if result.err == nil || !result.retry || attempt+1 == repositoryMaxAttempts {
			return result.err
		}
		delay := result.delay
		if delay < repositoryRetryDelay {
			delay = repositoryRetryDelay
		}
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= delay {
			return result.err
		}
		logs.From(ctx).Debugf(repositoryRetryLog, repositoryEndpoint(repo.Url, route), attempt+2, delay, result.status, repositoryErrorKind(result.err))
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return result.err
}

func retryableRepositoryStatus(status int) bool {
	switch status {
	case http.StatusRequestTimeout, http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

func repositoryRetryAfter(value string, now time.Time) time.Duration {
	if seconds, err := strconv.ParseInt(strings.TrimSpace(value), 10, 32); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(value); err == nil && when.After(now) {
		return when.Sub(now)
	}
	return 0
}

func repositoryErrorKind(err error) string {
	var certificate *tls.CertificateVerificationError
	var unknown x509.UnknownAuthorityError
	var invalid x509.CertificateInvalidError
	var hostname x509.HostnameError
	if errors.As(err, &certificate) || errors.As(err, &unknown) || errors.As(err, &invalid) || errors.As(err, &hostname) {
		return repositoryKindCertificate
	}
	if errors.Is(err, context.Canceled) {
		return repositoryKindCanceled
	}
	var network net.Error
	if errors.As(err, &network) && network.Timeout() {
		if strings.Contains(err.Error(), "TLS handshake timeout") {
			return repositoryKindTLS
		}
		return repositoryKindTimeout
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNABORTED) || errors.Is(err, syscall.EPIPE) {
		return repositoryKindConnection
	}
	return repositoryKindOther
}

func retryableRepositoryError(err error) bool {
	switch repositoryErrorKind(err) {
	case repositoryKindTimeout, repositoryKindTLS, repositoryKindConnection:
		return true
	}
	return false
}
