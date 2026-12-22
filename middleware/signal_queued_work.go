package middleware

import (
	"context"
	"strconv"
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

	if req.RouteIs("assistant.approvals.store") && res.Header.Get("Content-Type") == "text/event-stream" {
		res.WithHeader(WakeQueueHeader, "after-stream")
	} else if sig.queued {
		res.WithHeader(WakeQueueHeader, "1")
	} else if sig.deadline > 0 {
		res.WithHeader(WakeQueueHeader, "due:"+strconv.FormatInt(sig.deadline, 10))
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
		sig.queued = true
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
		if sig.deadline == 0 || ts < sig.deadline {
			sig.deadline = ts
		}
		return nil
	})
}
