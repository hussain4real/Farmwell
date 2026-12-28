package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/tests"
)

func TestGA4IsDisabledWhenUnset(t *testing.T) {
	client := tests.New(t)

	res := client.Get("/").AssertOK().AssertInertia("Welcome")
	if strings.Contains(res.Body, "googletagmanager.com/gtag/js") {
		t.Fatalf("expected welcome HTML not to include GA4 script when GA_MEASUREMENT_ID is unset")
	}
	res.AssertProp("gaMeasurementId", "")

	for _, path := range []string{"/pricing", "/privacy", "/terms"} {
		page := client.Get(path).AssertOK()
		if strings.Contains(page.Body, "googletagmanager.com/gtag/js") {
			t.Fatalf("expected %s not to include GA4 script when GA_MEASUREMENT_ID is unset", path)
		}
	}
}

func TestGA4RendersOnPublicAndAuthenticatedPagesWhenConfigured(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"GA_MEASUREMENT_ID": "G-BS508JY87X",
	}))

	welcome := client.Get("/").AssertOK().AssertInertia("Welcome")
	welcome.AssertSee("https://www.googletagmanager.com/gtag/js?id=G-BS508JY87X").
		AssertSee("teamSecondSegments").
		AssertSee("segments[1] === 'settings' && segments[2] === 'teams'").
		AssertSee("var componentName = 'Welcome'").
		AssertSee("gtag('set', { page_location: safeLocation, page_path: safePath, page_title: safeTitle, page_referrer: '' })").
		AssertSee("gtag('config', 'G-BS508JY87X', { send_page_view: false })").
		AssertProp("gaMeasurementId", "G-BS508JY87X")

	pricing := client.Get("/pricing").AssertOK().AssertInertia("Pricing")
	pricing.AssertSee("https://www.googletagmanager.com/gtag/js?id=G-BS508JY87X").
		AssertSee("gtag('set', { page_location: safeLocation, page_path: safePath, page_title: safeTitle, page_referrer: '' })").
		AssertSee("gtag('config', 'G-BS508JY87X', { send_page_view: false })").
		AssertProp("gaMeasurementId", "G-BS508JY87X")

	for _, path := range []string{"/privacy", "/terms"} {
		client.Get(path).AssertOK().
			AssertSee("https://www.googletagmanager.com/gtag/js?id=G-BS508JY87X").
			AssertSee("gtag('set', { page_location: safeLocation, page_path: safePath, page_referrer: safeReferrer })").
			AssertSee("gtag('config', 'G-BS508JY87X')")
	}

	user := client.Create(factories.User)
	profile := client.ActingAs(&user).Get("/settings/profile").AssertOK()
	profile.AssertSee("https://www.googletagmanager.com/gtag/js?id=G-BS508JY87X").
		AssertSee("gtag('set', { page_location: safeLocation, page_path: safePath, page_title: safeTitle, page_referrer: '' })").
		AssertSee("gtag('config', 'G-BS508JY87X', { send_page_view: false })").
		AssertProp("gaMeasurementId", "G-BS508JY87X")
}

func TestGA4IsDisabledInRehearsalMode(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"GA_MEASUREMENT_ID": "G-BS508JY87X",
		"REHEARSAL_MODE":    "true",
	}))

	welcome := client.Get("/").AssertOK().AssertInertia("Welcome")
	if strings.Contains(welcome.Body, "googletagmanager.com/gtag/js") {
		t.Fatalf("expected GA4 script to be disabled in REHEARSAL_MODE")
	}
	welcome.AssertProp("gaMeasurementId", "")

	for _, path := range []string{"/privacy", "/terms"} {
		page := client.Get(path).AssertOK()
		if strings.Contains(page.Body, "googletagmanager.com/gtag/js") {
			t.Fatalf("expected %s not to include GA4 script in REHEARSAL_MODE", path)
		}
	}
}

func TestGA4RejectsInvalidMeasurementIDs(t *testing.T) {
	for _, invalid := range []string{"UA-12345-1", "G-BAD'<script>", "g-bs508jy87x", "G-12"} {
		t.Run(invalid, func(t *testing.T) {
			client := tests.New(t, laraveltest.Env(map[string]string{
				"GA_MEASUREMENT_ID": invalid,
			}))

			welcome := client.Get("/").AssertOK().AssertInertia("Welcome")
			if strings.Contains(welcome.Body, "googletagmanager.com/gtag/js") {
				t.Fatalf("expected invalid GA_MEASUREMENT_ID %q not to render script tag", invalid)
			}
			welcome.AssertProp("gaMeasurementId", "")

			privacy := client.Get("/privacy").AssertOK()
			if strings.Contains(privacy.Body, "googletagmanager.com/gtag/js") {
				t.Fatalf("expected invalid GA_MEASUREMENT_ID %q not to render script tag on /privacy", invalid)
			}
		})
	}
}
