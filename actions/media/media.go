package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"app/models"
)

const (
	// PrivateDisk is the Laravel storage disk backing private evidence and documents.
	PrivateDisk = "farmwell_private"

	// MaxUploadSizeBytes matches Laravel's max:10240 (10 MiB) rule.
	MaxUploadSizeBytes int64 = 10 * 1024 * 1024

	// VisibilityPrivate marks evidence visible only to authorized workspace members.
	VisibilityPrivate = "private"

	// VisibilityInvestorVisible marks activity evidence approved for investor portal viewing.
	VisibilityInvestorVisible = "investor_visible"
)

// ValidationError carries a user-facing file validation error message.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

var (
	// AllowedEvidenceExtensions lists extensions accepted for harvest/sale/farm evidence uploads.
	AllowedEvidenceExtensions = []string{"jpg", "jpeg", "png", "webp", "pdf", "doc", "docx"}

	// AllowedEvidenceMIMEs lists MIME types accepted for harvest/sale/farm evidence uploads.
	AllowedEvidenceMIMEs = []string{
		"image/jpeg",
		"image/png",
		"image/webp",
		"application/pdf",
		"application/msword",
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	}

	// AllowedAgreementDocumentExtensions lists extensions accepted for investor agreement documents.
	AllowedAgreementDocumentExtensions = []string{"pdf", "jpg", "jpeg", "png", "webp"}

	// AllowedAgreementDocumentMIMEs lists MIME types accepted for investor agreement documents.
	AllowedAgreementDocumentMIMEs = []string{
		"application/pdf",
		"image/jpeg",
		"image/png",
		"image/webp",
	}

	// InvestorPhotoMIMEs lists image MIME types allowed for investor portal thumbnails/previews.
	InvestorPhotoMIMEs = []string{"image/jpeg", "image/png", "image/webp"}

	// OnMediaAttached is an optional hook wired by Wave 4 to dispatch image verification jobs.
	OnMediaAttached func(ctx context.Context, mediaID int64) error
)

// IsSupportedImage reports whether m has an image MIME type eligible for AI verification or previews.
func IsSupportedImage(m medialibrary.Media) bool {
	return slices.Contains(InvestorPhotoMIMEs, strings.ToLower(m.MIMEType))
}

// ValidateEvidenceFile verifies extension, size (<= 10 MiB), and sniffed content type for evidence uploads.
func ValidateEvidenceFile(field string, fh *multipart.FileHeader) error {
	return validateUpload(field, fh, AllowedEvidenceExtensions, AllowedEvidenceMIMEs, "jpg, jpeg, png, webp, pdf, doc, docx")
}

// ValidateAgreementDocument verifies extension, size (<= 10 MiB), and sniffed content type for agreement documents.
func ValidateAgreementDocument(field string, fh *multipart.FileHeader) error {
	return validateUpload(field, fh, AllowedAgreementDocumentExtensions, AllowedAgreementDocumentMIMEs, "pdf, jpg, jpeg, png, webp")
}

// ValidateFiles validates a slice of uploaded evidence files with a maximum file count.
func ValidateFiles(field string, files []*multipart.FileHeader, maxCount int) error {
	if maxCount > 0 && len(files) > maxCount {
		return &ValidationError{
			Field:   field,
			Message: fmt.Sprintf("You may upload at most %d files.", maxCount),
		}
	}

	for i, fh := range files {
		if err := ValidateEvidenceFile(fmt.Sprintf("%s.%d", field, i), fh); err != nil {
			return err
		}
	}

	return nil
}

func validateUpload(field string, fh *multipart.FileHeader, allowedExts, allowedMIMEs []string, allowedLabel string) error {
	if fh == nil {
		return &ValidationError{Field: field, Message: "The uploaded file is invalid."}
	}
	if fh.Size <= 0 {
		return &ValidationError{Field: field, Message: "The uploaded file must not be empty."}
	}
	if fh.Size > MaxUploadSizeBytes {
		return &ValidationError{Field: field, Message: "The file must not be greater than 10 MB."}
	}

	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(fh.Filename)), ".")
	if ext == "" || !slices.Contains(allowedExts, ext) {
		return &ValidationError{
			Field:   field,
			Message: "The file must be a file of type: " + allowedLabel + ".",
		}
	}

	f, err := fh.Open()
	if err != nil {
		return fmt.Errorf("media: open upload: %w", err)
	}
	defer func() { _ = f.Close() }()

	header := make([]byte, 512)
	n, err := io.ReadFull(f, header)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("media: sniff upload: %w", err)
	}
	sniff := header[:n]

	detected := strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(sniff), ";")[0]))
	if !mimeMatchesExtension(ext, detected, sniff, allowedMIMEs) {
		return &ValidationError{
			Field:   field,
			Message: "The file contents do not match an allowed type: " + allowedLabel + ".",
		}
	}
	if slices.Contains(InvestorPhotoMIMEs, detected) {
		if _, _, err := ValidateImageDimensions(io.MultiReader(bytes.NewReader(sniff), f)); errors.Is(err, ErrOversizedImage) {
			return &ValidationError{
				Field:   field,
				Message: "The image dimensions exceed the maximum allowed size.",
			}
		}
	}

	return nil
}

func mimeMatchesExtension(ext, detected string, sniff []byte, allowedMIMEs []string) bool {
	if slices.Contains(allowedMIMEs, detected) {
		switch ext {
		case "jpg", "jpeg":
			return detected == "image/jpeg"
		case "png":
			return detected == "image/png"
		case "webp":
			return detected == "image/webp"
		case "pdf":
			return detected == "application/pdf"
		}
	}

	// Office documents sniff as application/zip (docx) or application/octet-stream (doc).
	if ext == "docx" && slices.Contains(allowedMIMEs, "application/vnd.openxmlformats-officedocument.wordprocessingml.document") {
		return bytes.HasPrefix(sniff, []byte("PK\x03\x04"))
	}
	if ext == "doc" && slices.Contains(allowedMIMEs, "application/msword") {
		oleSig := []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}
		return bytes.HasPrefix(sniff, oleSig)
	}

	return false
}

// AttachEvidence validates and stores uploaded evidence files on farmwell_private attached to owner.
// When OnMediaAttached is set and the media is a supported image, it is invoked after attachment.
func AttachEvidence[M any](
	ctx context.Context,
	owner *M,
	files []*multipart.FileHeader,
	collection string,
	uploader *models.User,
	caption *string,
	visibility string,
) ([]medialibrary.Media, error) {
	if len(files) == 0 {
		return nil, nil
	}
	if visibility == "" {
		visibility = VisibilityPrivate
	}

	var uploaderID any
	if uploader != nil {
		uploaderID = uploader.ID
	}

	attached := make([]medialibrary.Media, 0, len(files))
	for _, fh := range files {
		if err := ValidateEvidenceFile("evidence", fh); err != nil {
			return nil, err
		}

		props := map[string]any{
			"caption":        caption,
			"visibility":     visibility,
			"uploaded_by_id": uploaderID,
		}

		item, err := medialibrary.AddMediaFromUpload(ctx, owner, fh).
			WithCustomProperties(props).
			ToMediaCollection(ctx, collection, PrivateDisk)
		if err != nil {
			return nil, fmt.Errorf("media: attach %s: %w", collection, err)
		}

		attached = append(attached, item)
		if OnMediaAttached != nil && IsSupportedImage(item) {
			if err := OnMediaAttached(ctx, item.ID); err != nil {
				return attached, err
			}
		}
	}

	return attached, nil
}

// AttachAgreementDocument validates and stores a single investor agreement document on farmwell_private.
func AttachAgreementDocument(
	ctx context.Context,
	agreement *models.InvestorAgreement,
	file *multipart.FileHeader,
	uploader *models.User,
	caption *string,
) (medialibrary.Media, error) {
	if err := ValidateAgreementDocument("agreement_document", file); err != nil {
		return medialibrary.Media{}, err
	}

	var uploaderID any
	if uploader != nil {
		uploaderID = uploader.ID
	}

	props := map[string]any{
		"caption":        caption,
		"visibility":     VisibilityPrivate,
		"uploaded_by_id": uploaderID,
	}

	item, err := medialibrary.AddMediaFromUpload(ctx, agreement, file).
		WithCustomProperties(props).
		ToMediaCollection(ctx, models.InvestorAgreementDocumentsCollection, PrivateDisk)
	if err != nil {
		return medialibrary.Media{}, fmt.Errorf("media: attach agreement document: %w", err)
	}

	return item, nil
}

// StreamMedia returns an authorized download or inline response from the media's disk
// with strict private caching and nosniff headers. Callers must authorize access first.
func StreamMedia(ctx context.Context, m medialibrary.Media, inline bool) *web.Response {
	disk := m.Disk
	if disk == "" {
		disk = PrivateDisk
	}

	var res *web.Response
	if inline {
		res = web.DiskFile(storage.From(ctx).Disk(disk), m.OriginalPath)
	} else {
		name := m.FileName
		if name == "" {
			name = filepath.Base(m.OriginalPath)
		}
		res = web.DiskDownload(storage.From(ctx).Disk(disk), m.OriginalPath, name)
	}

	if m.MIMEType != "" {
		res = res.WithHeader("Content-Type", m.MIMEType)
	}

	return res.
		WithHeader("Cache-Control", "private, no-store").
		WithHeader("X-Content-Type-Options", "nosniff")
}

// ValidateWebUpload verifies extension, size (<= 10 MiB), and sniffed content type for a *web.Upload evidence file.
func ValidateWebUpload(field string, u *web.Upload) error {
	return validateWebUploadWith(field, u, AllowedEvidenceExtensions, AllowedEvidenceMIMEs, "jpg, jpeg, png, webp, pdf, doc, docx")
}

// ValidateAgreementWebUpload verifies extension, size (<= 10 MiB), and sniffed content type for a *web.Upload agreement document.
func ValidateAgreementWebUpload(field string, u *web.Upload) error {
	return validateWebUploadWith(field, u, AllowedAgreementDocumentExtensions, AllowedAgreementDocumentMIMEs, "pdf, jpg, jpeg, png, webp")
}

// ValidateWebUploads validates a slice of *web.Upload evidence files with a maximum file count.
func ValidateWebUploads(field string, uploads []*web.Upload, maxCount int) error {
	if maxCount > 0 && len(uploads) > maxCount {
		return &ValidationError{
			Field:   field,
			Message: fmt.Sprintf("You may upload at most %d files.", maxCount),
		}
	}
	for i, u := range uploads {
		if err := ValidateWebUpload(fmt.Sprintf("%s.%d", field, i), u); err != nil {
			return err
		}
	}
	return nil
}

func validateWebUploadWith(field string, u *web.Upload, allowedExts, allowedMIMEs []string, allowedLabel string) error {
	if u == nil {
		return &ValidationError{Field: field, Message: "The uploaded file is invalid."}
	}
	if u.Size <= 0 {
		return &ValidationError{Field: field, Message: "The uploaded file must not be empty."}
	}
	if u.Size > MaxUploadSizeBytes {
		return &ValidationError{Field: field, Message: "The file must not be greater than 10 MB."}
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(u.Name)), ".")
	if ext == "" || !slices.Contains(allowedExts, ext) {
		return &ValidationError{
			Field:   field,
			Message: "The file must be a file of type: " + allowedLabel + ".",
		}
	}
	f, err := u.Open()
	if err != nil {
		return fmt.Errorf("media: open upload: %w", err)
	}
	defer func() { _ = f.Close() }()

	header := make([]byte, 512)
	n, err := io.ReadFull(f, header)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("media: sniff upload: %w", err)
	}
	sniff := header[:n]
	detected := strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(sniff), ";")[0]))
	if !mimeMatchesExtension(ext, detected, sniff, allowedMIMEs) {
		return &ValidationError{
			Field:   field,
			Message: "The file contents do not match an allowed type: " + allowedLabel + ".",
		}
	}
	if slices.Contains(InvestorPhotoMIMEs, detected) {
		if _, _, err := ValidateImageDimensions(io.MultiReader(bytes.NewReader(sniff), f)); errors.Is(err, ErrOversizedImage) {
			return &ValidationError{
				Field:   field,
				Message: "The image dimensions exceed the maximum allowed size.",
			}
		}
	}
	return nil
}

// AttachEvidenceUploads validates and stores *web.Upload evidence files on farmwell_private attached to owner.
func AttachEvidenceUploads[M any](
	ctx context.Context,
	owner *M,
	uploads []*web.Upload,
	collection string,
	uploader *models.User,
	caption *string,
	visibility string,
) ([]medialibrary.Media, error) {
	if len(uploads) == 0 {
		return nil, nil
	}
	if visibility == "" {
		visibility = VisibilityPrivate
	}
	var uploaderID any
	if uploader != nil {
		uploaderID = uploader.ID
	}

	attached := make([]medialibrary.Media, 0, len(uploads))
	for _, u := range uploads {
		if err := ValidateWebUpload("evidence", u); err != nil {
			return nil, err
		}
		f, err := u.Open()
		if err != nil {
			return nil, fmt.Errorf("media: open upload: %w", err)
		}
		props := map[string]any{
			"caption":        caption,
			"visibility":     visibility,
			"uploaded_by_id": uploaderID,
		}
		item, attachErr := medialibrary.AddMediaFromStream(ctx, owner, u.Name, f).
			WithCustomProperties(props).
			ToMediaCollection(ctx, collection, PrivateDisk)
		_ = f.Close()
		if attachErr != nil {
			return nil, fmt.Errorf("media: attach %s: %w", collection, attachErr)
		}
		attached = append(attached, item)
		if OnMediaAttached != nil && IsSupportedImage(item) {
			if err := OnMediaAttached(ctx, item.ID); err != nil {
				return attached, err
			}
		}
	}
	return attached, nil
}

// AttachAgreementWebUpload validates and stores a single *web.Upload investor agreement document on farmwell_private.
func AttachAgreementWebUpload(
	ctx context.Context,
	agreement *models.InvestorAgreement,
	upload *web.Upload,
	uploader *models.User,
	caption *string,
) (medialibrary.Media, error) {
	if err := ValidateAgreementWebUpload("agreement_document", upload); err != nil {
		return medialibrary.Media{}, err
	}
	f, err := upload.Open()
	if err != nil {
		return medialibrary.Media{}, fmt.Errorf("media: open upload: %w", err)
	}
	defer func() { _ = f.Close() }()

	var uploaderID any
	if uploader != nil {
		uploaderID = uploader.ID
	}
	props := map[string]any{
		"caption":        caption,
		"visibility":     VisibilityPrivate,
		"uploaded_by_id": uploaderID,
	}
	item, err := medialibrary.AddMediaFromStream(ctx, agreement, upload.Name, f).
		WithCustomProperties(props).
		ToMediaCollection(ctx, models.InvestorAgreementDocumentsCollection, PrivateDisk)
	if err != nil {
		return medialibrary.Media{}, fmt.Errorf("media: attach agreement document: %w", err)
	}
	return item, nil
}

// MediaPayload serializes a media record for Inertia page props.
func MediaPayload(m medialibrary.Media, downloadURL string) map[string]any {
	caption, _ := m.CustomProperty("caption")
	aiVerification, _ := m.CustomProperty("ai_verification")

	return map[string]any{
		"id":             m.ID,
		"name":           m.Name,
		"fileName":       m.FileName,
		"mimeType":       m.MIMEType,
		"size":           m.Size,
		"caption":        caption,
		"aiVerification": aiVerification,
		"downloadUrl":    downloadURL,
	}
}
