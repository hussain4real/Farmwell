package platform

import (
	"go.laravel.com/vite"
	"go.laravel.com/web"
)

const appVersionCacheControl = "no-store, no-cache, must-revalidate, max-age=0"

// AppVersion returns the active frontend asset version without HTTP caching.
func AppVersion(r *web.Request) *web.Response {
	version := ""
	if client := vite.From(r); client != nil {
		version, _ = client.ManifestHash()
	}

	return web.JSON(map[string]string{
		"version": version,
	}).WithHeader("Cache-Control", appVersionCacheControl)
}
