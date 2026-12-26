package plugin

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"syscall"
	"time"
)

// A first sync of a big mailbox holds one connection for minutes, and a server, a router or a phone going to sleep drops it. The pass must not end
// with an error the person has to read when the next try would work: it redials and carries on from what it has already stored, a few times, with a
// wait that grows, and only reports the error when those tries run out.

// MaxRedials is how many times a pass redials one dropped connection before it gives up and says so.
const MaxRedials = 5

// RedialBase is the wait before the first redial; each later one doubles it, up to 15 seconds. A variable so a test does not wait.
var RedialBase = time.Second

// ConnDead reports whether err means the connection went away (closed by the server, reset, broken, or timed out), as against an answer
// the server gave on purpose, which another connection would get again.
func ConnDead(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) || errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.EPIPE) || errors.Is(err, syscall.ECONNABORTED) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) {
		return true
	}
	s := strings.ToLower(err.Error())
	for _, w := range []string{"unexpected eof", "connection reset", "broken pipe", "use of closed", "connection closed", "connection aborted", "i/o timeout", "tls: "} {
		if strings.Contains(s, w) {
			return true
		}
	}
	return strings.HasSuffix(s, ": eof") || s == "eof"
}

// RedialWait sleeps before redial number attempt (0 first), or returns the context's error if it ends first.
func RedialWait(ctx context.Context, attempt int) error {
	d := RedialBase << uint(attempt)
	if max := 15 * RedialBase; d > max {
		d = max
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Redial runs f. When f fails because the connection died it calls redial for a new one and runs f again, up to MaxRedials times, waiting a
// little longer each time, and returns the error only when the tries run out or the failure is not a dead connection. f must carry on from
// what it already stored, so a rerun never repeats work.
func Redial(ctx context.Context, f func() error, redial func() error) error {
	err := f()
	for try := 0; err != nil && ConnDead(err) && ctx.Err() == nil; {
		for {
			if try >= MaxRedials {
				return err
			}
			if werr := RedialWait(ctx, try); werr != nil {
				return werr
			}
			try++
			rerr := redial()
			if rerr == nil {
				break
			}
			err = rerr
			if !ConnDead(rerr) {
				return rerr
			}
		}
		err = f()
	}
	return err
}
