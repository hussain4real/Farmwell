package enums

import "slices"

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

func stringValues[T ~string](vals []T) []string {
	out := make([]string, len(vals))
	for i, v := range vals {
		out[i] = string(v)
	}

	return out
}

func buildOptions[T ~string](vals []T, label func(T) string) []Option {
	out := make([]Option, len(vals))
	for i, v := range vals {
		out[i] = Option{
			Value: string(v),
			Label: label(v),
		}
	}

	return out
}

func cloneSlice[T any](vals []T) []T {
	return slices.Clone(vals)
}
