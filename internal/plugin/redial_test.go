package plugin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"testing"
	"time"
)

func TestRedialCarriesOnAfterADroppedConnection(t *testing.T) {
	RedialBase = time.Millisecond
	calls, dials := 0, 0
	err := Redial(context.Background(), func() error {
		calls++
		if calls < 4 {
			return fmt.Errorf("mailbox X: %w", io.ErrUnexpectedEOF)
		}
		return nil
	}, func() error { dials++; return nil })
	if err != nil || calls != 4 || dials != 3 {
		t.Fatalf("err %v calls %d dials %d", err, calls, dials)
	}
}

func TestRedialGivesUpAfterTheTriesRunOutAndSaysWhy(t *testing.T) {
	RedialBase = time.Millisecond
	calls := 0
	err := Redial(context.Background(), func() error { calls++; return io.EOF }, func() error { return nil })
	if !errors.Is(err, io.EOF) || calls != MaxRedials+1 {
		t.Fatalf("err %v calls %d, want EOF after %d runs", err, calls, MaxRedials+1)
	}
}

func TestRedialNeverRetriesAnAnswerTheServerGaveOnPurpose(t *testing.T) {
	RedialBase = time.Millisecond
	calls := 0
	err := Redial(context.Background(), func() error { calls++; return errors.New("NO [AUTHENTICATIONFAILED] bad password") }, func() error { t.Fatal("redialed"); return nil })
	if err == nil || calls != 1 {
		t.Fatalf("err %v calls %d", err, calls)
	}
}

func TestRedialStopsWhenTheServerCannotBeReached(t *testing.T) {
	RedialBase = time.Millisecond
	dials := 0
	err := Redial(context.Background(), func() error { return io.EOF }, func() error { dials++; return &net.OpError{Op: "dial", Err: errors.New("connection refused")} })
	if err == nil || dials != MaxRedials {
		t.Fatalf("err %v dials %d, want %d", err, dials, MaxRedials)
	}
}

func TestRedialStopsWithTheContext(t *testing.T) {
	RedialBase = time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := Redial(ctx, func() error { return io.EOF }, func() error { return nil })
	if !errors.Is(err, io.EOF) && !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
}

func TestConnDead(t *testing.T) {
	for _, e := range []error{io.EOF, io.ErrUnexpectedEOF, fmt.Errorf("mailbox [Gmail]/All Mail: %w", io.ErrUnexpectedEOF), errors.New("read tcp: connection reset by peer"), errors.New("write: broken pipe"), net.ErrClosed, errors.New("imap: use of closed network connection")} {
		if !ConnDead(e) {
			t.Errorf("%v should be a dead connection", e)
		}
	}
	for _, e := range []error{nil, errors.New("NO [AUTHENTICATIONFAILED] Invalid credentials"), errors.New("no such mailbox"), context.Canceled} {
		if ConnDead(e) {
			t.Errorf("%v should not be a dead connection", e)
		}
	}
}
