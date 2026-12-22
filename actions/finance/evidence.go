package finance

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/storage"
	"go.laravel.com/web"
	_ "golang.org/x/image/webp"

	mediaact "app/actions/media"
	"app/models"
)

const (
	// EvidenceStorageDisk is the private filesystem disk for finance evidence attachments.
	EvidenceStorageDisk = "farmwell_private"

	// MaxEvidenceFiles caps the number of uploaded evidence files per request.
	MaxEvidenceFiles = 5

	// MaxEvidenceSizeBytes caps each evidence upload at 10 MiB.
	MaxEvidenceSizeBytes = 10 * 1024 * 1024

	// MediaVariantThumb renders thumbnails up to 480px wide.
	MediaVariantThumb = "thumb"

	// MediaVariantPreview renders previews up to 1600px wide.
	MediaVariantPreview = "preview"
)

// SupportedEvidenceImageMIMETypes mirrors App\Ai\ClassificationRunner::SupportedImageMimeTypes.
var SupportedEvidenceImageMIMETypes = []string{
	"image/jpeg",
	"image/png",
	"image/gif",
	"image/webp",
	"image/heic",
	"image/heif",
	"image/bmp",
	"image/tiff",
}

// InvestorPhotoMIMETypes mirrors FarmActivity::InvestorPhotoMimeTypes.
var InvestorPhotoMIMETypes = []string{
	"image/jpeg",
	"image/png",
	"image/webp",
}

var allowedEvidenceExtensions = map[string]struct{}{
	".jpg":  {},
	".jpeg": {},
	".png":  {},
	".webp": {},
	".pdf":  {},
	".doc":  {},
	".docx": {},
}

// OnEvidenceUploaded is an optional Wave 4 hook invoked after commit when a supported
// image evidence file is attached or manually queued for re-verification.
var OnEvidenceUploaded func(ctx context.Context, mediaID int64) error

// IsSupportedEvidenceImage reports whether media can be processed by AI evidence verification.
func IsSupportedEvidenceImage(media medialibrary.Media) bool {
	return slices.Contains(SupportedEvidenceImageMIMETypes, strings.ToLower(strings.TrimSpace(media.MIMEType)))
}

// IsInvestorPhotoMIME reports whether mimeType supports thumb/preview image variants.
func IsInvestorPhotoMIME(mimeType string) bool {
	return slices.Contains(InvestorPhotoMIMETypes, strings.ToLower(strings.TrimSpace(mimeType)))
}

// ValidateEvidenceFiles validates uploaded file count, extension, and maximum size.
func ValidateEvidenceFiles(field string, files []*web.Upload) *ValidationError {
	if len(files) > MaxEvidenceFiles {
		return NewValidationError(field, fmt.Sprintf("You may upload at most %d files.", MaxEvidenceFiles))
	}

	for _, up := range files {
		if up == nil {
			continue
		}
		if up.Size > MaxEvidenceSizeBytes {
			return NewValidationError(field, "Each file must not be greater than 10 MB.")
		}
		ext := strings.ToLower(filepath.Ext(up.Name))
		if _, ok := allowedEvidenceExtensions[ext]; !ok {
			return NewValidationError(field, "Allowed file types are JPG, JPEG, PNG, WEBP, PDF, DOC, and DOCX.")
		}
		if f, err := up.Open(); err == nil {
			header := make([]byte, 512)
			n, readErr := io.ReadFull(f, header)
			if readErr == nil || errors.Is(readErr, io.EOF) || errors.Is(readErr, io.ErrUnexpectedEOF) {
				sniff := header[:n]
				detected := strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(sniff), ";")[0]))
				if IsInvestorPhotoMIME(detected) {
					if _, _, dimErr := mediaact.ValidateImageDimensions(io.MultiReader(bytes.NewReader(sniff), f)); errors.Is(dimErr, mediaact.ErrOversizedImage) {
						_ = f.Close()
						return NewValidationError(field, "The image dimensions exceed the maximum allowed size.")
					}
				}
			}
			_ = f.Close()
		}
	}

	return nil
}

// AttachFinanceEvidence attaches private finance evidence files to any medialibrary owner model
// and triggers OnEvidenceUploaded after commit for supported image attachments.
// Mirrors App\Actions\Finance\AttachFinanceEvidence.
func AttachFinanceEvidence[M any](
	ctx context.Context,
	owner *M,
	files []*web.Upload,
	collection string,
	uploader *models.User,
	caption *string,
) ([]medialibrary.Media, error) {
	if len(files) == 0 {
		return nil, nil
	}

	var uploaderID any
	if uploader != nil {
		uploaderID = uploader.ID
	}

	var captionVal any
	if caption != nil && *caption != "" {
		captionVal = *caption
	}

	attached := make([]medialibrary.Media, 0, len(files))
	for _, up := range files {
		if up == nil {
			continue
		}

		f, err := up.Open()
		if err != nil {
			return nil, err
		}
		media, err := medialibrary.AddMediaFromStream(ctx, owner, up.Name, f).
			WithCustomProperties(map[string]any{
				"caption":        captionVal,
				"visibility":     "private",
				"uploaded_by_id": uploaderID,
			}).
			ToMediaCollection(ctx, collection, EvidenceStorageDisk)
		_ = f.Close()
		if err != nil {
			return nil, err
		}

		attached = append(attached, media)
		if IsSupportedEvidenceImage(media) && OnEvidenceUploaded != nil {
			mediaID := media.ID
			hook := OnEvidenceUploaded
			if err := db.AfterCommit(ctx, func(commitCtx context.Context) error {
				return hook(commitCtx, mediaID)
			}); err != nil {
				return nil, err
			}
		}
	}

	return attached, nil
}

// RenderMediaVariant resizes JPEG/PNG/GIF/WEBP evidence into a cached JPEG variant.
// Mirrors App\Actions\Media\RenderMediaVariant.
func RenderMediaVariant(ctx context.Context, media medialibrary.Media, variant string) ([]byte, error) {
	maxWidth := 480
	quality := 75
	if variant == MediaVariantPreview {
		maxWidth = 1600
		quality = 82
	} else {
		variant = MediaVariantThumb
	}

	key := fmt.Sprintf("media-variant:%s:%d:%d", variant, media.ID, media.Size)
	if cached, found, err := cache.Get[[]byte](ctx, key); err == nil && found && len(cached) > 0 {
		return cached, nil
	}

	bytesOut, err := renderJPEGVariant(ctx, media, maxWidth, quality)
	if err != nil || len(bytesOut) == 0 {
		return nil, err
	}

	_ = cache.Put(ctx, key, bytesOut, 12*time.Hour)
	return bytesOut, nil
}

func renderJPEGVariant(ctx context.Context, media medialibrary.Media, maxWidth, quality int) ([]byte, error) {
	lib := medialibrary.From(ctx)
	if lib == nil {
		return nil, nil
	}

	diskName, relPath, err := lib.Path(media, "")
	if err != nil || relPath == "" {
		return nil, err
	}

	raw, err := storage.Use(diskName).GetWithLimit(ctx, relPath, MaxEvidenceSizeBytes+1)
	if err != nil {
		return nil, err
	}

	if _, _, err := mediaact.ValidateImageDimensions(bytes.NewReader(raw)); err != nil {
		if errors.Is(err, mediaact.ErrOversizedImage) {
			return nil, err
		}
		return nil, nil
	}

	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, nil
	}

	dst := resizeImageNearest(src, maxWidth)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func resizeImageNearest(src image.Image, maxWidth int) image.Image {
	bounds := src.Bounds()
	w := bounds.Dx()
	h := bounds.Dy()
	if w <= maxWidth || w <= 0 || h <= 0 {
		return src
	}

	newW := maxWidth
	newH := max(1, (h*newW)/w)
	dst := image.NewRGBA(image.Rect(0, 0, newW, newH))
	for y := 0; y < newH; y++ {
		sy := bounds.Min.Y + (y*h)/newH
		for x := 0; x < newW; x++ {
			sx := bounds.Min.X + (x*w)/newW
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst
}

// ServeMedia streams a media item (or thumb/preview JPEG variant) with strict private cache headers.
func ServeMedia(r *web.Request, media medialibrary.Media, variant string) *web.Response {
	if variant != "" {
		if !IsInvestorPhotoMIME(media.MIMEType) {
			return web.Abort(http.StatusNotFound)
		}

		jpegBytes, err := RenderMediaVariant(r, media, variant)
		if errors.Is(err, mediaact.ErrOversizedImage) {
			return web.Abort(http.StatusUnprocessableEntity)
		}
		if err == nil && len(jpegBytes) > 0 {
			return web.Stream(func(w io.Writer) error {
				_, writeErr := w.Write(jpegBytes)
				return writeErr
			}).
				WithHeader("Content-Type", "image/jpeg").
				WithHeader("Content-Disposition", fmt.Sprintf(`inline; filename="%s-%d.jpg"`, variant, media.ID)).
				WithHeader("Cache-Control", "private, max-age=3600").
				WithHeader("X-Content-Type-Options", "nosniff")
		}

		res := medialibrary.From(r).Download(r, media, "", true)
		return res.
			WithHeader("Cache-Control", "private, no-store").
			WithHeader("X-Content-Type-Options", "nosniff")
	}

	res := medialibrary.From(r).Download(r, media, "", false)
	return res.
		WithHeader("Cache-Control", "private, no-store").
		WithHeader("X-Content-Type-Options", "nosniff")
}

// MediaPayload formats a medialibrary.Media item for Finance Inertia pages.
func MediaPayload(media medialibrary.Media, teamSlug string, teamPath func(slug, suffix string) string) map[string]any {
	isPhoto := IsInvestorPhotoMIME(media.MIMEType)
	base := teamPath(teamSlug, "finance/evidence/"+strconv.FormatInt(media.ID, 10))
	var thumbURL *string
	var previewURL *string
	if isPhoto {
		t := base + "?thumb=1"
		p := base + "?preview=1"
		thumbURL = &t
		previewURL = &p
	}

	caption, _ := media.CustomProperty("caption")
	aiVerification, _ := media.CustomProperty("ai_verification")

	return map[string]any{
		"id":             media.ID,
		"name":           media.Name,
		"fileName":       media.FileName,
		"mimeType":       media.MIMEType,
		"size":           media.Size,
		"caption":        caption,
		"aiVerification": aiVerification,
		"downloadUrl":    base,
		"thumbnailUrl":   thumbURL,
		"previewUrl":     previewURL,
	}
}

// QueueEvidenceReverification validates that media is a supported image and triggers OnEvidenceUploaded.
func QueueEvidenceReverification(ctx context.Context, media medialibrary.Media) error {
	if !IsSupportedEvidenceImage(media) {
		return NewValidationError("media", "Only supported image evidence can be re-verified.")
	}
	if OnEvidenceUploaded != nil {
		return OnEvidenceUploaded(ctx, media.ID)
	}
	return nil
}
