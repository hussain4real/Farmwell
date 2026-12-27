package feature_test

import (
	"strings"
	"testing"

	"app/tests"
)

func TestTheWelcomePageRenders(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertOK().AssertInertia("Welcome")
}

func TestThePricingPageRenders(t *testing.T) {
	client := tests.New(t)

	res := client.Get("/pricing").AssertOK().AssertInertia("Pricing")
	res.AssertProp("trialDays", 60)
	if !strings.Contains(res.Body, "pricing") {
		t.Fatalf("expected pricing page props to include pricing catalog, got: %s", res.Body)
	}
}

func TestTheHealthCheckRespondsOK(t *testing.T) {
	client := tests.New(t)

	client.Get("/up").AssertOK()
}

func TestThePrivacyPageRenders(t *testing.T) {
	client := tests.New(t)

	client.Get("/privacy").AssertOK().
		AssertSee("Privacy Policy").
		AssertSee("Contribution Tracker Technologies").
		AssertSee("Paystack")
}

func TestTheTermsPageRenders(t *testing.T) {
	client := tests.New(t)

	client.Get("/terms").AssertOK().
		AssertSee("Terms of Service").
		AssertSee("Contribution Tracker Technologies")
}

func TestTheSitemapXMLRenders(t *testing.T) {
	client := tests.New(t)

	client.Get("/sitemap.xml").AssertOK().
		AssertHeaderContains("Content-Type", "application/xml").
		AssertSee("https://farmwell.app/").
		AssertSee("https://farmwell.app/pricing").
		AssertSee("https://farmwell.app/privacy").
		AssertSee("https://farmwell.app/terms")
}
