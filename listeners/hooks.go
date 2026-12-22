package listeners

import (
	"context"
	"sync"

	"go.laravel.com/queue"

	"app/actions/farmops"
	"app/actions/finance"
	"app/actions/health"
	"app/actions/investors"
	"app/actions/media"
	"app/agents/tools"
	"app/classifiers"
	"app/jobs"
)

var wireHooksOnce sync.Once

// WireHooks connects Wave 3 and Wave 4 tool post-commit callback hooks to background jobs.
func WireHooks() {
	wireHooksOnce.Do(func() {
		farmops.OnWhatsappIntakeCreated = func(ctx context.Context, intakeID int64) error {
			return dispatchIfClassificationEnabled(ctx, jobs.TriageWhatsappIntakeJob{WhatsappIntakeID: intakeID})
		}

		farmops.OnEvidenceUploaded = func(ctx context.Context, mediaID int64) error {
			return dispatchIfClassificationEnabled(ctx, jobs.VerifyEvidenceMediaJob{MediaID: mediaID})
		}

		health.OnHealthEventCreated = func(ctx context.Context, healthEventID int64) error {
			return dispatchIfClassificationEnabled(ctx, jobs.AssessHealthEventJob{HealthEventID: healthEventID})
		}

		finance.OnEvidenceUploaded = func(ctx context.Context, mediaID int64) error {
			return dispatchIfClassificationEnabled(ctx, jobs.VerifyEvidenceMediaJob{MediaID: mediaID})
		}

		finance.OnApprovalRequested = func(ctx context.Context, requestID int64) error {
			return dispatchIfClassificationEnabled(ctx, jobs.AssessApprovalRiskJob{ApprovalRequestID: requestID})
		}

		investors.OnApprovalRequestCreated = func(ctx context.Context, requestID int64) error {
			return dispatchIfClassificationEnabled(ctx, jobs.AssessApprovalRiskJob{ApprovalRequestID: requestID})
		}

		media.OnMediaAttached = func(ctx context.Context, mediaID int64) error {
			return dispatchIfClassificationEnabled(ctx, jobs.VerifyEvidenceMediaJob{MediaID: mediaID})
		}

		tools.OnEvidenceMediaAttached = func(ctx context.Context, mediaID int64) error {
			return dispatchIfClassificationEnabled(ctx, jobs.VerifyEvidenceMediaJob{MediaID: mediaID})
		}

		tools.OnSummaryRequested = func(ctx context.Context, summaryID int64) error {
			_, err := queue.Dispatch(ctx, jobs.GenerateAiSummary{SummaryID: summaryID})
			return err
		}

		tools.OnReportRequested = func(ctx context.Context, artifactID int64) error {
			_, err := queue.Dispatch(ctx, jobs.GenerateReport{ReportArtifactID: artifactID})
			return err
		}
	})
}

func dispatchIfClassificationEnabled(ctx context.Context, job any) error {
	if !classifiers.IsClassificationEnabled(ctx) {
		return nil
	}
	_, err := queue.Dispatch(ctx, job)
	return err
}
