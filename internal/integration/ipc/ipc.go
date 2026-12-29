// Package ipc coordinates single-instance handoff between tmus processes.
package ipc

import (
	"errors"
	"fmt"
	"sync"

	"github.com/bpicode/tmus/internal/app/library"
	"github.com/bpicode/tmus/internal/config"
)

var (
	errNoServer      = errors.New("no running tmus instance")
	errNotSupported  = errors.New("ipc method not supported")
	errSessionClosed = errors.New("ipc session is closed")
	errAlreadyServed = errors.New("ipc session is already serving")
	errAlreadyHanded = errors.New("ipc request was already handed off")
)

type sessionBackend interface {
	Serve(requestHandler) error
	// Close stops accepting requests and waits for active handlers to return.
	Close() error
}

// requestHandler receives requests decoded by the transport.
type requestHandler func(request) error

// Session represents the result of negotiating single-instance IPC.
//
// Open always returns a non-nil Session when it succeeds. If Handled reports
// true, the arguments were forwarded to another process and the caller should
// exit. Otherwise, the caller should defer Close and call Serve after creating
// the application. Serve is a no-op when IPC is off or auto finds no supported
// method. A Session must not be copied after first use.
type Session struct {
	backend sessionBackend
	handled bool

	mu       sync.Mutex
	served   bool
	closed   bool
	closeErr error
}

// Open forwards paths to a running instance or claims the configured IPC
// endpoint for the caller. Endpoint ownership is established before Open
// returns, preventing another process from becoming the primary instance in
// the interval before Serve is called.
func Open(cfg config.IPCConfig, paths []string) (*Session, error) {
	switch cfg.SingleInstance {
	case config.SingleInstanceOff:
		return &Session{}, nil
	case config.SingleInstanceAuto:
		backend, handled, err := openUnixSocket(paths)
		if errors.Is(err, errNotSupported) {
			return &Session{}, nil
		}
		if err != nil {
			return nil, fmt.Errorf("open single-instance IPC automatically: %w", err)
		}
		return &Session{backend: backend, handled: handled}, nil
	case config.SingleInstanceUnixSocket:
		backend, handled, err := openUnixSocket(paths)
		if err != nil {
			return nil, fmt.Errorf("open single-instance IPC using unix-socket: %w", err)
		}
		return &Session{backend: backend, handled: handled}, nil
	default:
		return nil, fmt.Errorf("unsupported single-instance mode %q", cfg.SingleInstance)
	}
}

// Handled reports whether Open forwarded the request to a running process.
func (s *Session) Handled() bool {
	return s != nil && s.handled
}

// Serve delivers file arguments to openFiles. Requests may arrive concurrently.
// Serve may be called at most once and only when Handled reports false.
func (s *Session) Serve(openFiles func([]string) error) error {
	if s == nil {
		return errors.New("ipc session is nil")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return errSessionClosed
	}
	if s.handled {
		return errAlreadyHanded
	}
	if s.served {
		return errAlreadyServed
	}
	if s.backend != nil && openFiles == nil {
		return errors.New("file handler is nil")
	}

	s.served = true
	if s.backend == nil {
		return nil
	}
	return s.backend.Serve(func(req request) error {
		if len(req.Paths) == 0 {
			return nil
		}
		if err := openFiles(req.Paths); err != nil {
			return fmt.Errorf("open handed-off files: %w", err)
		}
		return nil
	})
}

// Close stops IPC handling and releases any endpoint claimed by the session.
// When it returns, no handoff request can still call into the application.
// Close is idempotent; a nil Session is also safe to close.
func (s *Session) Close() error {
	if s == nil {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return s.closeErr
	}
	s.closed = true
	if s.backend != nil {
		s.closeErr = s.backend.Close()
	}
	return s.closeErr
}

type request struct {
	Paths []string `json:"paths"`
}

// newRequest resolves relative filesystem paths in the sending process.
// URIs are passed through as supplied.
func newRequest(paths []string) request {
	normalized := make([]string, len(paths))
	for i, path := range paths {
		normalized[i] = library.AbsolutePath(path)
	}
	return request{Paths: normalized}
}
