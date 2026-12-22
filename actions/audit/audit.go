package audit

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// Input holds the fields written to an immutable audit_events row.
type Input struct {
	TeamID      *int64
	ActorID     *int64
	Action      string
	SubjectType *string
	SubjectID   *int64
	OldValues   map[string]any
	NewValues   map[string]any
	Reason      *string
	Metadata    map[string]any
}

// SubjectRef returns pointer fields for an audit event's polymorphic subject.
func SubjectRef(subjectType string, id int64) (*string, *int64) {
	return &subjectType, &id
}

// Record persists a durable audit event mirroring App\Actions\Audit\RecordAuditEvent.
func Record(ctx context.Context, input Input) (models.AuditEvent, error) {
	event := models.AuditEvent{
		TeamID:      cloneInt64Ptr(input.TeamID),
		ActorID:     cloneInt64Ptr(input.ActorID),
		Action:      input.Action,
		SubjectType: cloneStringPtr(input.SubjectType),
		SubjectID:   cloneInt64Ptr(input.SubjectID),
		OldValues:   optionalJSONMap(input.OldValues),
		NewValues:   optionalJSONMap(input.NewValues),
		Metadata:    optionalJSONMap(input.Metadata),
		Reason:      cloneStringPtr(input.Reason),
	}

	if err := model.Create(ctx, &event); err != nil {
		return models.AuditEvent{}, err
	}

	return event, nil
}

func optionalJSONMap(values map[string]any) *db.JSON[map[string]any] {
	if len(values) == 0 {
		return nil
	}

	copied := make(map[string]any, len(values))
	for k, v := range values {
		copied[k] = v
	}

	j := db.NewJSON(copied)
	return &j
}

func cloneInt64Ptr(v *int64) *int64 {
	if v == nil {
		return nil
	}

	c := *v
	return &c
}

func cloneStringPtr(v *string) *string {
	if v == nil {
		return nil
	}

	c := *v
	return &c
}
