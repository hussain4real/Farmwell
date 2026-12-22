package farmops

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
	"mime/multipart"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/storage"
	"go.laravel.com/web"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	mediaact "app/actions/media"
	"app/middleware"
	"app/models"
)

const (
	// PrivateEvidenceDisk is the configured private storage disk for farm evidence.
	PrivateEvidenceDisk = "farmwell_private"
	// MaxEvidenceFiles is the maximum number of evidence files per upload request.
	MaxEvidenceFiles = 5
	// MaxEvidenceBytes is the maximum allowed size of a single evidence upload (10 MB).
	MaxEvidenceBytes int64 = 10 * 1024 * 1024

	// MediaVariantThumb renders a 480px JPEG thumbnail.
	MediaVariantThumb = "thumb"
	// MediaVariantPreview renders a 1600px JPEG preview.
	MediaVariantPreview = "preview"
)

var (
	// InvestorPhotoMIMETypes lists image MIME types permitted for thumbnails/previews and investor sharing.
	InvestorPhotoMIMETypes = []string{"image/jpeg", "image/png", "image/webp"}

	// EvidenceAllowedExtensions lists extensions allowed on farm activity and WhatsApp intake uploads.
	EvidenceAllowedExtensions = []string{".jpg", ".jpeg", ".png", ".webp", ".pdf", ".doc", ".docx"}

	// ProductionLogEvidenceExtensions lists extensions allowed on production log uploads.
	ProductionLogEvidenceExtensions = []string{".jpg", ".jpeg", ".png", ".webp", ".pdf"}

	// SupportedVerificationMIMETypes lists image MIME types supported by AI evidence verification.
	SupportedVerificationMIMETypes = []string{"image/jpeg", "image/png", "image/webp"}
)

// ValidateEvidenceFiles checks count, per-file size, and extension allowlists before persistence.
func ValidateEvidenceFiles(files []*multipart.FileHeader, allowedExts []string) error {
	if len(files) > MaxEvidenceFiles {
		return newValidationError("evidence", fmt.Sprintf("You may upload at most %d evidence files.", MaxEvidenceFiles))
	}

	for _, fh := range files {
		if fh == nil {
			continue
		}
		if fh.Size > MaxEvidenceBytes {
			return newValidationError("evidence", "Each evidence file must be 10 MB or smaller.")
		}
		ext := strings.ToLower(filepath.Ext(fh.Filename))
		if !slices.Contains(allowedExts, ext) {
			return newValidationError("evidence", fmt.Sprintf("File %q has an unsupported type.", fh.Filename))
		}
		if f, err := fh.Open(); err == nil {
			err := checkFarmOpsImageDimensions(f)
			_ = f.Close()
			if err != nil {
				return err
			}
		}
	}

	return nil
}

// ValidateWebUploads checks count, per-file size, and extension allowlists for web.Upload values.
func ValidateWebUploads(files []*web.Upload, allowedExts []string) error {
	if len(files) > MaxEvidenceFiles {
		return newValidationError("evidence", fmt.Sprintf("You may upload at most %d evidence files.", MaxEvidenceFiles))
	}

	for _, u := range files {
		if u == nil {
			continue
		}
		if u.Size > MaxEvidenceBytes {
			return newValidationError("evidence", "Each evidence file must be 10 MB or smaller.")
		}
		ext := strings.ToLower(filepath.Ext(u.Name))
		if !slices.Contains(allowedExts, ext) {
			return newValidationError("evidence", fmt.Sprintf("File %q has an unsupported type.", u.Name))
		}
		if f, err := u.Open(); err == nil {
			err := checkFarmOpsImageDimensions(f)
			_ = f.Close()
			if err != nil {
				return err
			}
		}
	}

	return nil
}

func checkFarmOpsImageDimensions(r io.Reader) error {
	header := make([]byte, 512)
	n, err := io.ReadFull(r, header)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil
	}
	sniff := header[:n]
	detected := strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(sniff), ";")[0]))
	if !slices.Contains(InvestorPhotoMIMETypes, detected) {
		return nil
	}
	if _, _, err := mediaact.ValidateImageDimensions(io.MultiReader(bytes.NewReader(sniff), r)); errors.Is(err, mediaact.ErrOversizedImage) {
		return newValidationError("evidence", "The image dimensions exceed the maximum allowed size.")
	}
	return nil
}

// IsSupportedVerificationImage reports whether a media item can be sent to AI image verification.
func IsSupportedVerificationImage(media medialibrary.Media) bool {
	return slices.Contains(SupportedVerificationMIMETypes, strings.ToLower(media.MIMEType))
}

// AttachWebUploads stores parsed go.laravel.com/web multipart uploads on any medialibrary-go owner model.
func AttachWebUploads[M any](
	ctx context.Context,
	owner *M,
	collection string,
	files []*web.Upload,
	uploader *models.User,
	caption *string,
	visibility string,
	capturedOn *date.Date,
) (int, error) {
	if len(files) == 0 {
		return 0, nil
	}

	if strings.TrimSpace(visibility) == "" {
		visibility = "private"
	}

	var uploaderID any
	if uploader != nil {
		uploaderID = uploader.ID
	}

	var capturedStr any
	if capturedOn != nil && !capturedOn.IsZero() {
		capturedStr = capturedOn.String()
	}

	var captionVal any
	if clean := strPtrOrNil(caption); clean != nil {
		captionVal = *clean
	}

	attached := 0
	for _, u := range files {
		if u == nil {
			continue
		}
		f, err := u.Open()
		if err != nil {
			return attached, err
		}
		media, addErr := medialibrary.AddMediaFromStream(ctx, owner, u.Name, f).
			WithCustomProperties(map[string]any{
				"caption":        captionVal,
				"visibility":     visibility,
				"captured_on":    capturedStr,
				"uploaded_by_id": uploaderID,
			}).
			ToMediaCollection(ctx, collection, PrivateEvidenceDisk)
		_ = f.Close()
		if addErr != nil {
			return attached, addErr
		}
		attached++

		if IsSupportedVerificationImage(media) && OnEvidenceUploaded != nil {
			mediaID := media.ID
			hook := OnEvidenceUploaded
			if err := db.AfterCommit(ctx, func(commitCtx context.Context) error {
				return hook(commitCtx, mediaID)
			}); err != nil {
				return attached, err
			}
		}
	}

	return attached, nil
}

// AttachEvidence stores private evidence uploads on any medialibrary-go owner model and
// triggers OnEvidenceUploaded after commit for supported image files.
func AttachEvidence[M any](
	ctx context.Context,
	owner *M,
	collection string,
	files []*multipart.FileHeader,
	uploader *models.User,
	caption *string,
	visibility string,
	capturedOn *date.Date,
) (int, error) {
	if len(files) == 0 {
		return 0, nil
	}

	if strings.TrimSpace(visibility) == "" {
		visibility = "private"
	}

	var uploaderID any
	if uploader != nil {
		uploaderID = uploader.ID
	}

	var capturedStr any
	if capturedOn != nil && !capturedOn.IsZero() {
		capturedStr = capturedOn.String()
	}

	var captionVal any
	if clean := strPtrOrNil(caption); clean != nil {
		captionVal = *clean
	}

	attached := 0
	for _, fh := range files {
		if fh == nil {
			continue
		}

		media, err := medialibrary.AddMediaFromUpload(ctx, owner, fh).
			WithCustomProperties(map[string]any{
				"caption":        captionVal,
				"visibility":     visibility,
				"captured_on":    capturedStr,
				"uploaded_by_id": uploaderID,
			}).
			ToMediaCollection(ctx, collection, PrivateEvidenceDisk)
		if err != nil {
			return attached, err
		}
		attached++

		if IsSupportedVerificationImage(media) && OnEvidenceUploaded != nil {
			mediaID := media.ID
			hook := OnEvidenceUploaded
			if err := db.AfterCommit(ctx, func(commitCtx context.Context) error {
				return hook(commitCtx, mediaID)
			}); err != nil {
				return attached, err
			}
		}
	}

	return attached, nil
}

// MediaPayload builds the Inertia media attachment object matching BuildFarmOperationsPageData::mediaPayload.
func MediaPayload(teamSlug string, media medialibrary.Media) map[string]any {
	isPhoto := slices.Contains(InvestorPhotoMIMETypes, strings.ToLower(media.MIMEType))
	baseURL := middleware.TeamPath(teamSlug, "evidence/"+itoa64(media.ID))

	var thumbURL any
	var previewURL any
	if isPhoto {
		thumbURL = baseURL + "?thumb=1"
		previewURL = baseURL + "?preview=1"
	}

	caption, _ := media.CustomProperty("caption")
	visibility, ok := media.CustomProperty("visibility")
	if !ok || visibility == nil || visibility == "" {
		visibility = "private"
	}
	capturedOn, _ := media.CustomProperty("captured_on")
	aiVerification, _ := media.CustomProperty("ai_verification")

	return map[string]any{
		"id":             media.ID,
		"name":           media.Name,
		"fileName":       media.FileName,
		"mimeType":       media.MIMEType,
		"size":           media.Size,
		"caption":        caption,
		"visibility":     visibility,
		"capturedOn":     capturedOn,
		"aiVerification": aiVerification,
		"downloadUrl":    baseURL,
		"thumbnailUrl":   thumbURL,
		"previewUrl":     previewURL,
	}
}

// LogMediaPayload builds the compact media payload used inside production log lists.
func LogMediaPayload(teamSlug string, media medialibrary.Media) map[string]any {
	isPhoto := slices.Contains(InvestorPhotoMIMETypes, strings.ToLower(media.MIMEType))
	baseURL := middleware.TeamPath(teamSlug, "evidence/"+itoa64(media.ID))

	var thumbURL any
	var previewURL any
	if isPhoto {
		thumbURL = baseURL + "?thumb=1"
		previewURL = baseURL + "?preview=1"
	}

	caption, _ := media.CustomProperty("caption")

	return map[string]any{
		"id":           media.ID,
		"fileName":     media.FileName,
		"caption":      caption,
		"downloadUrl":  baseURL,
		"thumbnailUrl": thumbURL,
		"previewUrl":   previewURL,
	}
}

// RenderMediaVariant renders and caches a resized JPEG variant for an image media item stored on PrivateEvidenceDisk.
// Returns nil, nil if the media cannot be decoded as an image.
func RenderMediaVariant(ctx context.Context, media medialibrary.Media, variant string) ([]byte, error) {
	maxWidth := 480
	quality := 75
	if variant == MediaVariantPreview {
		maxWidth = 1600
		quality = 82
	} else {
		variant = MediaVariantThumb
	}

	cacheKey := fmt.Sprintf("media-variant:%s:%d:%d", variant, media.ID, media.Size)
	if cachedBytes, ok, err := cache.Get[[]byte](ctx, cacheKey); err == nil && ok && len(cachedBytes) > 0 {
		return cachedBytes, nil
	}

	diskName := media.Disk
	if diskName == "" {
		diskName = PrivateEvidenceDisk
	}
	disk := storage.From(ctx).Disk(diskName)
	raw, err := disk.GetWithLimit(ctx, media.OriginalPath, MaxEvidenceBytes+1)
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

	bounds := src.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	var dst image.Image = src
	if srcW > maxWidth && srcW > 0 {
		dstH := max(1, (srcH*maxWidth)/srcW)
		resized := image.NewRGBA(image.Rect(0, 0, maxWidth, dstH))
		draw.CatmullRom.Scale(resized, resized.Bounds(), src, bounds, draw.Over, nil)
		dst = resized
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	out := buf.Bytes()

	if len(out) > 0 {
		_ = cache.Put(ctx, cacheKey, out, 12*time.Hour)
	}

	return out, nil
}
