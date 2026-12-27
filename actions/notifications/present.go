package notifications

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
	"app/support"
)

// PresentedNotification mirrors the JSON shape produced by PresentWorkspaceNotifications.php.
type PresentedNotification struct {
	ID           int64   `json:"id"`
	Kind         string  `json:"kind"`
	Category     string  `json:"category"`
	Title        string  `json:"title"`
	Summary      *string `json:"summary"`
	StatusLabel  *string `json:"statusLabel"`
	StatusTone   *string `json:"statusTone"`
	CreatedAt    *string `json:"createdAt"`
	ReadAt       *string `json:"readAt"`
	ArchivedAt   *string `json:"archivedAt"`
	SnoozedUntil *string `json:"snoozedUntil"`
	IsSnoozed    bool    `json:"isSnoozed"`
}

// Present enriches workspace notification rows with titles, summaries, and status badges.
func Present(ctx context.Context, team models.Team, notices []models.WorkspaceNotification) ([]PresentedNotification, error) {
	if len(notices) == 0 {
		return []PresentedNotification{}, nil
	}

	approvalIDs := uniqueSubjectIDs(notices, "approval.")
	taskIDs := uniqueSubjectIDs(notices, "task.")

	approvals := make(map[int64]models.ApprovalRequest, len(approvalIDs))
	if len(approvalIDs) > 0 {
		rows, err := model.Query[models.ApprovalRequest]().
			WhereEq("team_id", team.ID).
			WhereIn("id", approvalIDs).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			approvals[row.ID] = row
		}
	}

	tasks := make(map[int64]models.FarmTask, len(taskIDs))
	if len(taskIDs) > 0 {
		rows, err := model.Query[models.FarmTask]().
			WhereEq("team_id", team.ID).
			WhereIn("id", taskIDs).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			tasks[row.ID] = row
		}
	}

	now := date.Now(ctx).UTC()
	out := make([]PresentedNotification, 0, len(notices))
	for _, notice := range notices {
		var approval *models.ApprovalRequest
		if strings.HasPrefix(notice.Kind, "approval.") {
			if a, ok := approvals[notice.SubjectID]; ok {
				aCopy := a
				approval = &aCopy
			}
		}

		var task *models.FarmTask
		if strings.HasPrefix(notice.Kind, "task.") {
			if t, ok := tasks[notice.SubjectID]; ok {
				tCopy := t
				task = &tCopy
			}
		}

		statusLabel, statusTone := notificationStatusBadge(approval, task)
		title := Title(notice.Kind)
		if notice.Kind != "operations.digest" && !strings.HasPrefix(notice.Kind, "billing.") {
			title = fmt.Sprintf("%s (#%d)", title, notice.SubjectID)
		}

		var createdAt *string
		if !notice.CreatedAt.IsZero() {
			s := notice.CreatedAt.UTC().Format(time.RFC3339Nano)
			createdAt = &s
		}

		out = append(out, PresentedNotification{
			ID:           notice.ID,
			Kind:         notice.Kind,
			Category:     notice.Category(),
			Title:        title,
			Summary:      notificationSummary(notice, approval, task),
			StatusLabel:  statusLabel,
			StatusTone:   statusTone,
			CreatedAt:    createdAt,
			ReadAt:       formatOptionalISO(notice.ReadAt),
			ArchivedAt:   formatOptionalISO(notice.ArchivedAt),
			SnoozedUntil: formatOptionalISO(notice.SnoozedUntil),
			IsSnoozed:    notice.IsSnoozed(now),
		})
	}

	return out, nil
}

func uniqueSubjectIDs(notices []models.WorkspaceNotification, prefix string) []int64 {
	seen := make(map[int64]struct{})
	ids := make([]int64, 0)
	for _, n := range notices {
		if !strings.HasPrefix(n.Kind, prefix) {
			continue
		}
		if _, ok := seen[n.SubjectID]; ok {
			continue
		}
		seen[n.SubjectID] = struct{}{}
		ids = append(ids, n.SubjectID)
	}
	return ids
}

func notificationSummary(notice models.WorkspaceNotification, approval *models.ApprovalRequest, task *models.FarmTask) *string {
	if approval != nil {
		label := enums.ApprovalRequestType(approval.RequestType).Label()
		formatted := formatMinorWithCommas(approval.RequestedAmountMinor)
		s := fmt.Sprintf("%s · %s %s", label, formatted, approval.Currency)
		return &s
	}

	if task != nil {
		s := fmt.Sprintf("%s · Due %s", task.Title, task.DueOn.Format("Jan 2"))
		return &s
	}

	if notice.Kind == "operations.digest" {
		if digestDate, ok := notice.Context.V["date"].(string); ok && digestDate != "" {
			s := "Summary for " + digestDate
			return &s
		}
	}

	if strings.HasPrefix(notice.Kind, "billing.") {
		if msg, ok := notice.Context.V["message"].(string); ok && strings.TrimSpace(msg) != "" {
			s := strings.TrimSpace(msg)
			return &s
		}
	}

	return nil
}

func formatMinorWithCommas(minor int64) string {
	raw := support.ToDecimal(minor)
	neg := strings.HasPrefix(raw, "-")
	if neg {
		raw = raw[1:]
	}
	intPart, fracPart, hasDot := strings.Cut(raw, ".")
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	n := len(intPart)
	for i := 0; i < n; i++ {
		if i > 0 && (n-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteByte(intPart[i])
	}
	if hasDot {
		b.WriteByte('.')
		b.WriteString(fracPart)
	}
	return b.String()
}

func notificationStatusBadge(approval *models.ApprovalRequest, task *models.FarmTask) (*string, *string) {
	if approval != nil {
		switch enums.ApprovalRequestStatus(approval.Status) {
		case enums.ApprovalRequestStatusApproved:
			return ptr("Approved"), ptr("success")
		case enums.ApprovalRequestStatusRejected:
			return ptr("Rejected"), ptr("destructive")
		case enums.ApprovalRequestStatusClarificationRequested:
			return ptr("Clarification"), ptr("warning")
		case enums.ApprovalRequestStatusCancelled:
			return ptr("Cancelled"), ptr("secondary")
		}
	}

	if task != nil {
		switch enums.FarmTaskStatus(task.Status) {
		case enums.FarmTaskStatusCompleted:
			return ptr("Completed"), ptr("success")
		case enums.FarmTaskStatusCancelled:
			return ptr("Cancelled"), ptr("secondary")
		case enums.FarmTaskStatusSkipped:
			return ptr("Skipped"), ptr("secondary")
		}
	}

	return nil, nil
}

func formatOptionalISO(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339Nano)
	return &s
}

func ptr[T any](v T) *T {
	return &v
}
