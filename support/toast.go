package support

import (
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

type ToastAction struct {
	Label          string         `json:"label"`
	URL            string         `json:"url"`
	Method         string         `json:"method"`
	Data           map[string]any `json:"data,omitempty"`
	PreserveScroll bool           `json:"preserveScroll"`
}

type ToastCancel struct {
	Label string `json:"label"`
}

type Toast struct {
	kind           string
	message        string
	descriptionTxt *string
	durationMs     *int
	actionPayload  *ToastAction
	cancelLabel    *string
}

func SuccessToast(message string) *Toast {
	return &Toast{kind: "success", message: message}
}

func InfoToast(message string) *Toast {
	return &Toast{kind: "info", message: message}
}

func WarningToast(message string) *Toast {
	return &Toast{kind: "warning", message: message}
}

func ErrorToast(message string) *Toast {
	return &Toast{kind: "error", message: message}
}

func (t *Toast) Description(description string) *Toast {
	t.descriptionTxt = &description
	return t
}

func (t *Toast) Duration(milliseconds int) *Toast {
	t.durationMs = &milliseconds
	return t
}

func (t *Toast) Action(
	label string,
	url string,
	method string,
	data map[string]any,
	preserveScroll bool,
) *Toast {
	if method == "" {
		method = "get"
	}

	payload := &ToastAction{
		Label:          label,
		URL:            url,
		Method:         strings.ToLower(method),
		PreserveScroll: preserveScroll,
	}
	if len(data) > 0 {
		copied := make(map[string]any, len(data))
		for k, v := range data {
			copied[k] = v
		}
		payload.Data = copied
	}

	t.actionPayload = payload
	return t
}

func (t *Toast) Cancel(label string) *Toast {
	t.cancelLabel = &label
	return t
}

func (t *Toast) ToMap() map[string]any {
	out := map[string]any{
		"type":    t.kind,
		"message": t.message,
	}
	if t.descriptionTxt != nil {
		out["description"] = *t.descriptionTxt
	}
	if t.durationMs != nil {
		out["duration"] = *t.durationMs
	}
	if t.actionPayload != nil {
		action := map[string]any{
			"label":          t.actionPayload.Label,
			"url":            t.actionPayload.URL,
			"method":         t.actionPayload.Method,
			"preserveScroll": t.actionPayload.PreserveScroll,
		}
		if len(t.actionPayload.Data) > 0 {
			action["data"] = t.actionPayload.Data
		}
		out["action"] = action
	}
	if t.cancelLabel != nil {
		out["cancel"] = map[string]any{
			"label": *t.cancelLabel,
		}
	}

	return out
}

func (t *Toast) Flash(r *web.Request) {
	inertia.Flash(r, "toast", t.ToMap())
}
