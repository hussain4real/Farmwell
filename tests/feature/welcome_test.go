package feature_test

import (
	"testing"

	"app/tests"
)

func TestTheWelcomePageRenders(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertOK().AssertInertia("Welcome")
}

func TestTheHealthCheckRespondsOK(t *testing.T) {
	client := tests.New(t)

	client.Get("/up").AssertOK()
}

func TestThePrivacyPageRenders(t *testing.T) {
	client := tests.New(t)

	client.Get("/privacy").AssertOK().AssertSee("Privacy Policy").AssertSee("Contribution Tracker Technologies")
}
