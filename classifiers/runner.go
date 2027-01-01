package classifiers

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/ai"
	"go.laravel.com/storage"

	aiactions "app/actions/ai"
	"app/enums"
)

// SupportedImageMIMETypes mirrors App\Ai\ClassificationRunner::SupportedImageMimeTypes.
var SupportedImageMIMETypes = []string{
	"image/jpeg",
	"image/png",
	"image/gif",
	"image/webp",
	"image/heic",
	"image/heif",
	"image/bmp",
	"image/tiff",
}

// IsClassificationEnabled reports whether AI classification is active (always true when faked).
func IsClassificationEnabled(ctx context.Context) bool {
	if reg := ai.From(ctx); reg != nil && reg.ClassificationFakeHook() != nil {
		return true
	}

	return aiactions.ResolveAIConfig(ctx).ClassificationEnabled
}

// IsSupportedImage reports whether media has a MIME type supported by classification models.
func IsSupportedImage(media medialibrary.Media) bool {
	return slices.Contains(SupportedImageMIMETypes, strings.ToLower(strings.TrimSpace(media.MIMEType)))
}

// ImageAttachmentFor builds an ai.Attachment for a stored media item if it is a supported image on disk.
func ImageAttachmentFor(ctx context.Context, media medialibrary.Media) (*ai.Attachment, error) {
	if !IsSupportedImage(media) {
		return nil, nil
	}

	path := strings.TrimSpace(media.OriginalPath)
	if path == "" || strings.TrimSpace(media.Disk) == "" {
		return nil, nil
	}

	disk := storage.From(ctx).Disk(media.Disk)
	exists, err := disk.Exists(ctx, path)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}

	att := ai.FromDisk(media.Disk, path).
		Name(media.FileName).
		ContentType(media.MIMEType)

	return &att, nil
}

// Run executes a classification request with usage tracking and fail-open error handling.
func Run(
	ctx context.Context,
	pending *ai.PendingClassification,
	feature enums.AiUsageFeature,
	teamID *int64,
	userID *int64,
	classifierClass string,
	metadata map[string]any,
	timeoutSeconds int,
) (*ai.ClassificationResponse[ai.ClassificationAnswers], error) {
	if pending == nil || !IsClassificationEnabled(ctx) {
		return nil, nil
	}

	cfg := aiactions.ResolveAIConfig(ctx)
	configuredTimeout := 10
	if cfg.ClassificationTimeout > 0 {
		configuredTimeout = cfg.ClassificationTimeout
	}
	configuredProvider := strings.TrimSpace(cfg.ClassificationProvider)
	configuredModel := strings.TrimSpace(cfg.ClassificationModel)

	effectiveTimeout := configuredTimeout
	if timeoutSeconds > 0 {
		effectiveTimeout = timeoutSeconds
	}
	if effectiveTimeout < 1 {
		effectiveTimeout = 1
	}

	req := pending.Timeout(time.Duration(effectiveTimeout) * time.Second)
	if configuredProvider != "" {
		req = req.Provider(ai.Provider(configuredProvider))
	}
	if configuredModel != "" {
		req = req.Model(configuredModel)
	}

	runCtx := WithUsageContext(ctx, UsageContext{
		TeamID:          cloneInt64Ptr(teamID),
		UserID:          cloneInt64Ptr(userID),
		Feature:         feature,
		ClassifierClass: classifierClass,
		Metadata:        cloneMap(metadata),
	})

	resp, err := req.Run(runCtx)
	if err != nil {
		slog.WarnContext(ctx, "AI classification failed open",
			"classifier", classifierClass,
			"feature", feature.String(),
			"error", err,
		)
		return nil, nil
	}

	return resp, nil
}

func cloneInt64Ptr(v *int64) *int64 {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}

func cloneMap(in map[string]any) map[string]any {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func roundTo(val float64, places int) float64 {
	factor := 1.0
	for range places {
		factor *= 10
	}
	if val >= 0 {
		return float64(int64(val*factor+0.5)) / factor
	}
	return float64(int64(val*factor-0.5)) / factor
}

func scoreLevel(ans ai.ScoreAnswer, maxLevel int) int {
	if idx, ok := ans.TopLevel(); ok {
		return clampInt(idx, 0, maxLevel)
	}
	rounded := int(ans.Score + 0.5)
	if ans.Score < 0 {
		rounded = 0
	}
	return clampInt(rounded, 0, maxLevel)
}

func clampInt(val, minVal, maxVal int) int {
	if val < minVal {
		return minVal
	}
	if val > maxVal {
		return maxVal
	}
	return val
}
