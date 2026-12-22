package harvests

import (
	"context"
	"mime/multipart"

	medialibrary "github.com/spatie/laravel-medialibrary-go"

	"go.laravel.com/web"

	"app/actions/media"
	"app/models"
)

// AttachHarvestEvidence mirrors App\Actions\Harvests\AttachHarvestEvidence.
func AttachHarvestEvidence[M any](
	ctx context.Context,
	owner *M,
	files []*multipart.FileHeader,
	collection string,
	uploader *models.User,
	caption *string,
) ([]medialibrary.Media, error) {
	items, err := media.AttachEvidence(ctx, owner, files, collection, uploader, caption, media.VisibilityPrivate)
	if err != nil {
		if mv, ok := err.(*media.ValidationError); ok {
			return nil, NewValidationError(mv.Field, mv.Message)
		}
		return nil, err
	}
	return items, nil
}

// AttachHarvestEvidenceUploads attaches *web.Upload files parsed by go.laravel.com/web.
func AttachHarvestEvidenceUploads[M any](
	ctx context.Context,
	owner *M,
	uploads []*web.Upload,
	collection string,
	uploader *models.User,
	caption *string,
) ([]medialibrary.Media, error) {
	items, err := media.AttachEvidenceUploads(ctx, owner, uploads, collection, uploader, caption, media.VisibilityPrivate)
	if err != nil {
		if mv, ok := err.(*media.ValidationError); ok {
			return nil, NewValidationError(mv.Field, mv.Message)
		}
		return nil, err
	}
	return items, nil
}
