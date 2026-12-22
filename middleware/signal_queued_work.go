package middleware

import (
	"context"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/web"
)

// WakeQueueHeader signals to the edge/browser runtime that queued database work is ready.
const WakeQueueHeader = "X-Farmwell-Wake-Queue"

// SignalQueuedWork attaches the X-Farmwell-Wake-Queue header when work is committed during a request.
type SignalQueuedWork struct{}

func (SignalQueuedWork) Handle(r *web.Request, next web.Next) *web.Response {
	sig := &queuedWorkSignal{}
	req := r.WithContext(context.WithValue(r.Context(), queuedWorkSignalKey{}, sig))

	res := next(req)
	if res == nil {
		return nil
	}

	sig.mu.Lock()
	queued := sig.queued
	deadline := sig.deadline
	sig.mu.Unlock()

	if req.RouteIs("assistant.approvals.store") && res.Header.Get("Content-Type") == "text/event-stream" {
		res.WithHeader(WakeQueueHeader, "after-stream")
	} else if queued {
		res.WithHeader(WakeQueueHeader, "1")
	} else if deadline > 0 {
		res.WithHeader(WakeQueueHeader, "due:"+strconv.FormatInt(deadline, 10))
	}

	return res
}

// SignalQueuedWorkAfterCommit marks the request to emit X-Farmwell-Wake-Queue: 1 once the DB transaction commits.
func SignalQueuedWorkAfterCommit(ctx context.Context) {
	sig, _ := ctx.Value(queuedWorkSignalKey{}).(*queuedWorkSignal)
	if sig == nil {
		return
	}

	_ = db.AfterCommit(ctx, func(context.Context) error {
		sig.mu.Lock()
		sig.queued = true
		sig.mu.Unlock()
		return nil
	})
}

// SignalNotificationDueAt marks the request to emit X-Farmwell-Wake-Queue: due:<unix> after commit.
func SignalNotificationDueAt(ctx context.Context, dueAt time.Time) {
	sig, _ := ctx.Value(queuedWorkSignalKey{}).(*queuedWorkSignal)
	if sig == nil {
		return
	}

	ts := dueAt.Unix()
	_ = db.AfterCommit(ctx, func(context.Context) error {
		sig.mu.Lock()
		if sig.deadline == 0 || ts < sig.deadline {
			sig.deadline = ts
		}
		sig.mu.Unlock()
		return nil
	})
}

// NewQueueInsertListener returns a db.Listener that wakes the production queue worker
// after commit whenever a request inserts a row into the database queue table.
func NewQueueInsertListener(tableFn func() string) db.Listener {
	return func(ctx context.Context, q db.ExecutedQuery) {
		if ctx.Value(queuedWorkSignalKey{}) == nil {
			return
		}
		table := "jobs"
		if tableFn != nil {
			if configured := strings.TrimSpace(tableFn()); configured != "" {
				table = configured
			}
		}
		if isInsertIntoTable(q.SQL, table) {
			SignalQueuedWorkAfterCommit(ctx)
		}
	}
}

func isInsertIntoTable(sql, table string) bool {
	trimmed := strings.TrimLeft(sql, " \t\r\n")
	if len(trimmed) < 7 || !strings.EqualFold(trimmed[:7], "insert ") {
		return false
	}
	rest := strings.TrimLeft(trimmed[7:], " \t\r\n")
	if len(rest) >= 10 && strings.EqualFold(rest[:10], "or ignore ") {
		rest = strings.TrimLeft(rest[10:], " \t\r\n")
	} else if len(rest) >= 7 && strings.EqualFold(rest[:7], "ignore ") {
		rest = strings.TrimLeft(rest[7:], " \t\r\n")
	}
	if len(rest) < 5 || !strings.EqualFold(rest[:5], "into ") {
		return false
	}
	rest = strings.TrimLeft(rest[5:], " \t\r\n")

	end := strings.IndexAny(rest, " \t\r\n(")
	target := rest
	if end >= 0 {
		target = rest[:end]
	}
	if dot := strings.LastIndexByte(target, '.'); dot >= 0 {
		target = target[dot+1:]
	}
	target = strings.Trim(target, "\"`[]")

	return target != "" && strings.EqualFold(target, table)
}
