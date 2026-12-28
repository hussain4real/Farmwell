package feature_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
	"github.com/go-webauthn/webauthn/protocol/webauthncose"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/pquerna/otp/totp"
	permission "github.com/spatie/laravel-permission-go"
	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/session"
	"go.laravel.com/vite"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/enums"
	appmw "app/middleware"
	"app/models"
	"app/policies"
	"app/services"
	"app/support"
	"app/tests"
)

func TestRegistrationCreatesPersonalTeamAndSendsVerification(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)

	res := client.Post("/register", url.Values{
		"name":                  {"Amira Hassan"},
		"email":                 {"Amira@Example.test"},
		"password":              {"strong-password-123"},
		"password_confirmation": {"strong-password-123"},
	})

	user, err := model.Query[models.User]().WhereEq("email", "amira@example.test").First(client.Context())
	if err != nil {
		t.Fatalf("expected user to be created: %v", err)
	}
	if user.CurrentTeamID == nil {
		t.Fatal("expected current_team_id to be set on new user")
	}

	team, err := model.Find[models.Team](client.Context(), *user.CurrentTeamID)
	if err != nil {
		t.Fatalf("expected personal team to be created: %v", err)
	}
	if !team.IsPersonal || team.Name != "Amira Hassan's Team" {
		t.Fatalf("unexpected personal team: %+v", team)
	}

	res.AssertRedirect("/" + team.Slug + "/dashboard")

	client.AssertDatabaseHas("team_members", db.Values{
		"team_id": team.ID,
		"user_id": user.ID,
		"role":    "owner",
	})

	teamCtx := permission.WithTeam(client.Context(), strconv.FormatInt(team.ID, 10))
	hasOwner, err := permission.HasRole(teamCtx, &user, permission.Name("owner"))
	if err != nil || !hasOwner {
		t.Fatalf("expected spatie owner role in team %d (hasOwner=%v, err=%v)", team.ID, hasOwner, err)
	}

	sent := emails.Queued[auth.VerificationEmail]()
	if len(sent) != 1 {
		t.Fatalf("queued %d verification emails, want 1", len(sent))
	}
}

func TestLoginLogoutAndThrottling(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	team, err := policies.PersonalTeam(client.Context(), &user)
	if err != nil || team == nil {
		t.Fatalf("expected personal team: team=%v err=%v", team, err)
	}

	authInertiaGet(client, "/login").AssertOK().AssertJSONPath("component", "auth/Login")

	// Invalid password fails.
	client.PostJSON("/login", map[string]any{
		"email":    *user.Email,
		"password": "wrong-password",
	}).AssertUnprocessable()

	// Valid login succeeds and redirects to current team dashboard.
	client.Post("/login", url.Values{
		"email":    {*user.Email},
		"password": {"password"},
	}).AssertRedirect("/" + team.Slug + "/dashboard")

	// Logout clears session and deletes device push subscription cookie when present.
	endpointHash := strings.Repeat("a", 64)
	sub := models.PushSubscription{
		UserID:       user.ID,
		EndpointHash: endpointHash,
		Endpoint:     crypt.NewEncrypted("https://push.example/1"),
		PublicKey:    crypt.NewEncrypted("pub"),
		AuthToken:    crypt.NewEncrypted("auth"),
	}
	if err := model.Create(client.Context(), &sub); err != nil {
		t.Fatalf("create push subscription: %v", err)
	}

	client.ActingAs(&user).
		WithCookie("farmwell_push_device", strconv.FormatInt(sub.ID, 10)).
		Post("/logout", nil).
		AssertRedirect("/")

	client.AssertDatabaseMissing("push_subscriptions", db.Values{"id": sub.ID})
}

func TestLoginRateLimitingAndMalformedEmail(t *testing.T) {
	client := tests.New(t)

	for range 5 {
		client.PostJSON("/login", map[string]any{
			"email":    []string{"drill@example.test"},
			"password": "password",
		}).AssertUnprocessable()
	}

	client.PostJSON("/login", map[string]any{
		"email":    []string{"another@example.test"},
		"password": "password",
	}).AssertTooManyRequests()

	user := client.Create(factories.User)
	for range 5 {
		client.WithIP("203.0.113.5").PostJSON("/login", map[string]any{
			"email":    *user.Email,
			"password": "wrong-password",
		}).AssertUnprocessable()
	}
	client.WithIP("203.0.113.5").PostJSON("/login", map[string]any{
		"email":    *user.Email,
		"password": "wrong-password",
	}).AssertTooManyRequests()
}

func TestInvestorOnlyLoginRedirectsToInvestorPortal(t *testing.T) {
	client := tests.New(t)
	investor := client.Create(factories.User)
	team := client.Create(factories.Team)
	membership := models.Membership{
		TeamID: team.ID,
		UserID: investor.ID,
		Role:   enums.TeamRoleInvestor.String(),
	}
	if err := model.Create(client.Context(), &membership); err != nil {
		t.Fatal(err)
	}
	if _, err := policies.SwitchTeam(client.Context(), &investor, &team); err != nil {
		t.Fatal(err)
	}

	client.WithSession(map[string]any{"url.intended": "/" + team.Slug + "/ai-summaries"}).
		Post("/login", url.Values{
			"email":    {*investor.Email},
			"password": {"password"},
		}).
		AssertRedirect("/" + team.Slug + "/investor-portal")
}

func TestEmailVerificationFlow(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	user := client.Create(factories.User.State(factories.Unverified))
	team, _ := policies.PersonalTeam(client.Context(), &user)

	authInertiaGet(client.ActingAs(&user), "/email/verify").AssertOK().AssertJSONPath("component", "auth/VerifyEmail")
	client.ActingAs(&user).Post("/email/verification-notification", nil)

	sent := emails.Queued[auth.VerificationEmail]()
	if len(sent) != 1 {
		t.Fatalf("queued %d verification emails, want 1", len(sent))
	}

	link, err := url.Parse(sent[0].Mailable.URL)
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&user).Get(link.RequestURI()).AssertRedirect("/" + team.Slug + "/dashboard?verified=1")

	client.Refresh(&user)
	if !user.HasVerifiedEmail() {
		t.Fatal("expected user email to be verified")
	}

	// Tampered signature is rejected.
	client.ActingAs(&user).Get(link.Path + "?expires=9999999999&signature=invalid").AssertForbidden()
}

func TestPasswordResetFlow(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	user := client.Create(factories.User)

	authInertiaGet(client, "/forgot-password").AssertOK().AssertJSONPath("component", "auth/ForgotPassword")
	client.Post("/forgot-password", url.Values{"email": {*user.Email}})

	sent := emails.Queued[auth.ResetPasswordEmail]()
	if len(sent) != 1 {
		t.Fatalf("queued %d reset emails, want 1", len(sent))
	}

	link, err := url.Parse(sent[0].Mailable.URL)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(link.Path, "/reset-password/")

	authInertiaGet(client, link.RequestURI()).AssertOK().AssertJSONPath("component", "auth/ResetPassword")
	client.Post("/reset-password", url.Values{
		"token":                 {token},
		"email":                 {*user.Email},
		"password":              {"new-strong-password"},
		"password_confirmation": {"new-strong-password"},
	}).AssertRedirect("/login?method=email")

	client.Refresh(&user)
	if !hash.Check("new-strong-password", user.Password) {
		t.Fatal("expected password to be updated")
	}
}

func TestPasswordConfirmationAndTwoFactorLifecycle(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	team, _ := policies.PersonalTeam(client.Context(), &user)

	// Unconfirmed password blocks 2FA management endpoints.
	client.ActingAs(&user).GetJSON("/user/confirmed-password-status").
		AssertOK().
		AssertJSONPath("confirmed", false)

	client.ActingAs(&user).PostJSON("/user/two-factor-authentication", map[string]any{}).
		AssertStatus(http.StatusLocked)

	client.ActingAs(&user).Get("/user/two-factor-qr-code").
		AssertRedirect("/user/confirm-password")

	client.ActingAs(&user).PostJSON("/user/confirm-password", map[string]any{
		"password": "password",
	}).AssertCreated().AssertJSONPath("confirmed", true)

	// Enable 2FA (must encrypt secret and recovery codes).
	confirmedSession := map[string]any{appmw.PasswordConfirmedAtSessionKey: time.Now().Unix()}
	client.ActingAs(&user).WithSession(confirmedSession).
		PostJSON("/user/two-factor-authentication", map[string]any{}).
		AssertNoContent()

	client.Refresh(&user)
	if user.TwoFactorSecret == nil || user.TwoFactorRecoveryCodes == nil || user.TwoFactorConfirmedAt != nil {
		t.Fatalf("unexpected 2FA state after enable: confirmed=%v", user.TwoFactorConfirmedAt)
	}

	// Secret key and QR SVG endpoints match useTwoFactorAuth.ts contract.
	secretRes := client.ActingAs(&user).WithSession(confirmedSession).GetJSON("/user/two-factor-secret-key").AssertOK()
	var secretPayload struct {
		SecretKey string `json:"secretKey"`
	}
	if err := json.Unmarshal([]byte(secretRes.Body), &secretPayload); err != nil || secretPayload.SecretKey == "" {
		t.Fatalf("expected secretKey JSON, got %s (%v)", secretRes.Body, err)
	}
	if *user.TwoFactorSecret == secretPayload.SecretKey {
		t.Fatal("two_factor_secret must be encrypted at rest")
	}

	qrRes := client.ActingAs(&user).WithSession(confirmedSession).GetJSON("/user/two-factor-qr-code").AssertOK()
	var qrPayload struct {
		SVG string `json:"svg"`
		URL string `json:"url"`
	}
	if err := json.Unmarshal([]byte(qrRes.Body), &qrPayload); err != nil || !strings.HasPrefix(qrPayload.SVG, "<svg") || !strings.HasPrefix(qrPayload.URL, "otpauth://") {
		t.Fatalf("unexpected qr payload: %s (%v)", qrRes.Body, err)
	}

	codesRes := client.ActingAs(&user).WithSession(confirmedSession).GetJSON("/user/two-factor-recovery-codes").AssertOK()
	var recoveryCodes []string
	if err := json.Unmarshal([]byte(codesRes.Body), &recoveryCodes); err != nil || len(recoveryCodes) != 8 {
		t.Fatalf("expected 8 recovery codes, got %s (%v)", codesRes.Body, err)
	}

	// Confirm 2FA rejects invalid code and accepts real TOTP code.
	client.ActingAs(&user).WithSession(confirmedSession).
		PostJSON("/user/confirmed-two-factor-authentication", map[string]any{"code": "000000"}).
		AssertUnprocessable()

	validCode, err := totp.GenerateCode(secretPayload.SecretKey, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&user).WithSession(confirmedSession).
		PostJSON("/user/confirmed-two-factor-authentication", map[string]any{"code": validCode}).
		AssertNoContent()

	// Login redirects to 2FA challenge.
	client.Post("/login", url.Values{
		"email":    {*user.Email},
		"password": {"password"},
	}).AssertRedirect("/two-factor-challenge").AssertSessionHas(appmw.TwoFactorLoginIDSessionKey, user.ID)

	// Invalid recovery code fails; valid recovery code logs in and is consumed (single-use).
	client.WithSession(map[string]any{appmw.TwoFactorLoginIDSessionKey: user.ID}).
		PostJSON("/two-factor-challenge", map[string]any{"recovery_code": "invalid-code"}).
		AssertUnprocessable()

	client.WithSession(map[string]any{appmw.TwoFactorLoginIDSessionKey: user.ID}).
		Post("/two-factor-challenge", url.Values{"recovery_code": {recoveryCodes[0]}}).
		AssertRedirect("/" + team.Slug + "/dashboard")

	client.Refresh(&user)
	afterCodesRes := client.ActingAs(&user).WithSession(confirmedSession).GetJSON("/user/two-factor-recovery-codes").AssertOK()
	var remainingCodes []string
	if err := json.Unmarshal([]byte(afterCodesRes.Body), &remainingCodes); err != nil || len(remainingCodes) != 7 {
		t.Fatalf("expected 7 remaining recovery codes after consuming one, got %d", len(remainingCodes))
	}

	// Reusing consumed recovery code fails.
	client.WithSession(map[string]any{appmw.TwoFactorLoginIDSessionKey: user.ID}).
		PostJSON("/two-factor-challenge", map[string]any{"recovery_code": recoveryCodes[0]}).
		AssertUnprocessable()

	// Disable 2FA clears all columns.
	client.ActingAs(&user).WithSession(confirmedSession).
		DeleteJSON("/user/two-factor-authentication").
		AssertNoContent()

	client.Refresh(&user)
	if user.TwoFactorSecret != nil || user.TwoFactorRecoveryCodes != nil || user.TwoFactorConfirmedAt != nil {
		t.Fatal("expected all two-factor columns to be cleared after disable")
	}
}

func TestPasskeyEndpointsMatchLaravelPasskeysProtocol(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	other := client.Create(factories.User)
	confirmedSession := map[string]any{appmw.PasswordConfirmedAtSessionKey: time.Now().Unix()}

	// Login options return {"options": {...}} expected by @laravel/passkeys.
	loginOptsRes := client.GetJSON("/passkeys/login/options").AssertOK()
	var loginOpts struct {
		Options map[string]any `json:"options"`
	}
	if err := json.Unmarshal([]byte(loginOptsRes.Body), &loginOpts); err != nil || loginOpts.Options["challenge"] == nil {
		t.Fatalf("unexpected passkey login options: %s (%v)", loginOptsRes.Body, err)
	}

	// Registration options require auth + password confirmation and return {"options": {...}}.
	client.GetJSON("/user/passkeys/options").AssertUnauthorized()

	regOptsRes := client.ActingAs(&user).WithSession(confirmedSession).
		GetJSON("/user/passkeys/options").AssertOK()
	var regOpts struct {
		Options map[string]any `json:"options"`
	}
	if err := json.Unmarshal([]byte(regOptsRes.Body), &regOpts); err != nil || regOpts.Options["challenge"] == nil || regOpts.Options["rp"] == nil || regOpts.Options["user"] == nil {
		t.Fatalf("unexpected passkey registration options: %s (%v)", regOptsRes.Body, err)
	}

	// Empty credential objects fail required check, not "must be a list".
	emptyRegRes := client.ActingAs(&user).WithSession(confirmedSession).
		PostJSON("/user/passkeys", map[string]any{"name": "Laptop", "credential": map[string]any{}}).
		AssertUnprocessable()
	if strings.Contains(emptyRegRes.Body, "must be a list") || !strings.Contains(emptyRegRes.Body, "The passkey credential payload is required.") {
		t.Fatalf("unexpected empty registration credential error: %s", emptyRegRes.Body)
	}
	emptyLoginRes := client.PostJSON("/passkeys/login", map[string]any{"credential": map[string]any{}}).
		AssertUnprocessable()
	if strings.Contains(emptyLoginRes.Body, "must be a list") || !strings.Contains(emptyLoginRes.Body, "The passkey credential payload is required.") {
		t.Fatalf("unexpected empty login credential error: %s", emptyLoginRes.Body)
	}

	// Realistic non-empty credential JSON objects without a ceremony session reach the session check.
	sampleCredential := map[string]any{
		"id":                      "cred-1",
		"rawId":                   "cred-1",
		"type":                    "public-key",
		"authenticatorAttachment": "platform",
		"clientExtensionResults":  map[string]any{},
		"response": map[string]any{
			"clientDataJSON":    "e30",
			"authenticatorData": "AAAA",
			"signature":         "AAAA",
			"userHandle":        nil,
			"transports":        []string{"internal", "hybrid"},
		},
	}
	expiredRegRes := client.ActingAs(&user).WithSession(confirmedSession).
		PostJSON("/user/passkeys", map[string]any{"name": "Android PWA", "credential": sampleCredential}).
		AssertUnprocessable()
	if !strings.Contains(expiredRegRes.Body, "The passkey registration session has expired.") {
		t.Fatalf("expected expired registration session error, got %s", expiredRegRes.Body)
	}
	expiredLoginRes := client.PostJSON("/passkeys/login", map[string]any{"credential": sampleCredential}).
		AssertUnprocessable()
	if !strings.Contains(expiredLoginRes.Body, "The passkey login session has expired.") {
		t.Fatalf("expected expired login session error, got %s", expiredLoginRes.Body)
	}

	// List and ownership-scoped delete.
	pk := models.Passkey{
		UserID:       user.ID,
		Name:         "MacBook Pro",
		CredentialID: "cred-1",
		Credential:   db.NewJSON(map[string]any{"secret": "raw"}),
	}
	if err := model.Create(client.Context(), &pk); err != nil {
		t.Fatal(err)
	}

	listRes := client.ActingAs(&user).WithSession(confirmedSession).
		GetJSON("/user/passkeys").AssertOK()
	if strings.Contains(string(listRes.Body), "raw") {
		t.Fatalf("expected raw credential payload to stay hidden, got %s", listRes.Body)
	}

	client.ActingAs(&other).WithSession(confirmedSession).
		DeleteJSON("/user/passkeys/" + strconv.FormatInt(pk.ID, 10)).
		AssertNotFound()

	client.ActingAs(&user).WithSession(confirmedSession).
		DeleteJSON("/user/passkeys/" + strconv.FormatInt(pk.ID, 10)).
		AssertNoContent()

	client.AssertDatabaseMissing("passkeys", db.Values{"id": pk.ID})
}

func TestPasskeyLoginVerifiesSignedAssertionObject(t *testing.T) {
	const testOrigin = "https://app.farmwell.test"
	const testAppKey = "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	client := tests.New(t, laraveltest.Env(map[string]string{
		"APP_URL": testOrigin,
		"APP_KEY": testAppKey,
	}))
	user := client.Create(factories.User)

	privKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	xBytes := make([]byte, 32)
	yBytes := make([]byte, 32)
	privKey.PublicKey.X.FillBytes(xBytes)
	privKey.PublicKey.Y.FillBytes(yBytes)

	coseKey := webauthncose.EC2PublicKeyData{
		PublicKeyData: webauthncose.PublicKeyData{
			KeyType:   int64(webauthncose.EllipticKey),
			Algorithm: int64(webauthncose.AlgES256),
		},
		Curve:  1, // P-256
		XCoord: xBytes,
		YCoord: yBytes,
	}
	pubKeyBytes, err := webauthncbor.Marshal(coseKey)
	if err != nil {
		t.Fatal(err)
	}

	rawCredID := []byte("farmwell-pwa-test-credential-id")
	encodedCredID := base64.RawURLEncoding.EncodeToString(rawCredID)
	cred := webauthn.Credential{
		ID:        rawCredID,
		PublicKey: pubKeyBytes,
		Flags: webauthn.CredentialFlags{
			UserPresent:    true,
			UserVerified:   true,
			BackupEligible: true,
			BackupState:    true,
		},
		Authenticator: webauthn.Authenticator{
			SignCount: 1,
		},
	}
	credJSON, err := json.Marshal(cred)
	if err != nil {
		t.Fatal(err)
	}
	var credMap map[string]any
	if err := json.Unmarshal(credJSON, &credMap); err != nil {
		t.Fatal(err)
	}

	pk := models.Passkey{
		UserID:       user.ID,
		Name:         "Chrome on Android",
		CredentialID: encodedCredID,
		Credential:   db.NewJSON(credMap),
	}
	if err := model.Create(client.Context(), &pk); err != nil {
		t.Fatal(err)
	}

	optsRes := client.GetJSON("/passkeys/login/options").AssertOK()
	var optsPayload struct {
		Options struct {
			Challenge string `json:"challenge"`
			RPID      string `json:"rpId"`
		} `json:"options"`
	}
	if err := json.Unmarshal([]byte(optsRes.Body), &optsPayload); err != nil {
		t.Fatalf("failed to parse login options: %v (%s)", err, optsRes.Body)
	}
	if optsPayload.Options.Challenge == "" || optsPayload.Options.RPID != "app.farmwell.test" {
		t.Fatalf("unexpected login options: %s", optsRes.Body)
	}

	clientDataJSON, err := json.Marshal(map[string]any{
		"type":        "webauthn.get",
		"challenge":   optsPayload.Options.Challenge,
		"origin":      testOrigin,
		"crossOrigin": false,
	})
	if err != nil {
		t.Fatal(err)
	}

	rpIDHash := sha256.Sum256([]byte(optsPayload.Options.RPID))
	authData := make([]byte, 37)
	copy(authData[:32], rpIDHash[:])
	authData[32] = 0x1d // UP | UV | BE | BS
	binary.BigEndian.PutUint32(authData[33:37], 2)

	clientDataHash := sha256.Sum256(clientDataJSON)
	signedData := append(append([]byte{}, authData...), clientDataHash[:]...)
	digest := sha256.Sum256(signedData)
	signature, err := ecdsa.SignASN1(rand.Reader, privKey, digest[:])
	if err != nil {
		t.Fatal(err)
	}

	mac := hmac.New(sha256.New, []byte(testAppKey))
	mac.Write([]byte("farmwell-passkey-user:"))
	mac.Write([]byte(strconv.FormatInt(user.ID, 10)))
	userHandle := mac.Sum(nil)

	assertion := map[string]any{
		"id":                      encodedCredID,
		"rawId":                   encodedCredID,
		"type":                    "public-key",
		"authenticatorAttachment": "platform",
		"clientExtensionResults":  map[string]any{},
		"response": map[string]any{
			"clientDataJSON":    base64.RawURLEncoding.EncodeToString(clientDataJSON),
			"authenticatorData": base64.RawURLEncoding.EncodeToString(authData),
			"signature":         base64.RawURLEncoding.EncodeToString(signature),
			"userHandle":        base64.RawURLEncoding.EncodeToString(userHandle),
		},
	}

	loginRes := client.PostJSON("/passkeys/login", map[string]any{
		"credential": assertion,
	}).AssertOK()

	var loginBody struct {
		Redirect string `json:"redirect"`
	}
	if err := json.Unmarshal([]byte(loginRes.Body), &loginBody); err != nil || loginBody.Redirect == "" {
		t.Fatalf("expected redirect JSON from passkey login, got %s (%v)", loginRes.Body, err)
	}

	client.Refresh(&pk)
	if pk.LastUsedAt == nil {
		t.Fatalf("expected passkey last_used_at to be updated after login")
	}

	profileRes := client.Get("/settings/profile").AssertOK()
	if !strings.Contains(profileRes.Body, *user.Email) {
		t.Fatalf("expected authenticated profile page for %s after passkey login", *user.Email)
	}
}

func TestPhoneOTPLoginWithInfobipAndKudiSMS(t *testing.T) {
	t.Run("disabled returns 404", func(t *testing.T) {
		client := tests.New(t)
		client.Get("/login/phone").AssertNotFound()
	})

	t.Run("standard host uses Infobip", func(t *testing.T) {
		client := tests.New(t)
		httpFake := httpclienttest.New(client).
			Respond("https://abc.api.infobip.com/2fa/2/pin?ncNeeded=false", httpclienttest.JSON(map[string]any{
				"smsStatus": "MESSAGE_SENT",
				"pinId":     "pin-123",
			})).
			Respond("https://abc.api.infobip.com/2fa/2/pin/pin-123/verify", httpclienttest.JSON(map[string]any{
				"verified": true,
			}))

		configurePhoneServices(client, services.PhoneLoginConfig{
			Enabled:       true,
			Provider:      "infobip",
			AllowedNumber: "+2348012345678",
		})

		phone := "+2348012345678"
		user := client.Create(factories.User)
		if err := model.Update(client.Context(), &user, db.Values{
			"phone":             phone,
			"phone_verified_at": time.Now().UTC(),
		}); err != nil {
			t.Fatal(err)
		}
		team, _ := policies.PersonalTeam(client.Context(), &user)

		authInertiaGet(client, "/login/phone").AssertOK().AssertJSONPath("component", "auth/PhoneLogin")
		client.Post("/login/phone/code", url.Values{"phone": {phone}}).AssertRedirect("/login/phone")

		// 60-second cooldown rejects immediate resend.
		client.PostJSON("/login/phone/code", map[string]any{"phone": phone}).AssertUnprocessable()

		// Verify logs in and redirects to dashboard.
		client.Post("/login/phone/verify", url.Values{"otp": {"123456"}}).
			AssertRedirect("/" + team.Slug + "/dashboard")

		httpFake.AssertSentCount(2)
	})

	t.Run("pilot host uses KudiSMS for Nigeria and enforces daily SMS limit", func(t *testing.T) {
		client := tests.New(t)
		httpFake := httpclienttest.New(client).
			Respond("https://my.kudisms.net/api/sendotp", httpclienttest.JSON(map[string]any{
				"status":          "success",
				"error_code":      "000",
				"verification_id": "kudi-ver-1",
			})).
			Respond("https://my.kudisms.net/api/verifyotp", httpclienttest.JSON(map[string]any{
				"status":          "success",
				"error_code":      "000",
				"verification_id": "kudi-ver-1",
			}))

		configurePhoneServices(client, services.PhoneLoginConfig{
			Enabled:               true,
			Provider:              "infobip",
			PilotHost:             "pilot.farmwell.test",
			PilotSMSDailyLimit:    1,
			NigerianPilotProvider: "kudisms",
		})

		team := client.Create(factories.Team)
		inviter := client.Create(factories.User)
		ngPhone := "+2348099990001"
		expires := time.Now().UTC().Add(48 * time.Hour)
		invite := models.TeamInvitation{
			TeamID:    team.ID,
			Phone:     &ngPhone,
			Role:      enums.TeamRoleOperator.String(),
			InvitedBy: inviter.ID,
			ExpiresAt: &expires,
		}
		if err := model.Create(client.Context(), &invite); err != nil {
			t.Fatal(err)
		}

		authInertiaGet(client, "https://pilot.farmwell.test/login/phone?invite="+invite.Code).AssertOK().AssertJSONPath("component", "auth/PhoneLogin")
		client.Post("https://pilot.farmwell.test/login/phone/code", url.Values{
			"phone":  {ngPhone},
			"invite": {invite.Code},
		}).AssertRedirect("/login/phone?invite=" + invite.Code)

		client.Post("https://pilot.farmwell.test/login/phone/verify", url.Values{
			"name": {"Field Lead"},
			"otp":  {"654321"},
		}).AssertRedirect("/"+team.Slug+"/dashboard").
			AssertCookie("phone_country", "NG")

		created, err := model.Query[models.User]().WhereEq("phone", ngPhone).First(client.Context())
		if err != nil {
			t.Fatalf("expected invited phone user to be created: %v", err)
		}
		client.AssertDatabaseHas("team_members", db.Values{
			"team_id": team.ID,
			"user_id": created.ID,
			"role":    "operator",
		})

		// Log out so the guest phone login endpoint is reachable again, then verify daily SMS limit suppresses send.
		client.Post("https://pilot.farmwell.test/logout", nil).AssertRedirect("/")
		client.Travel(2 * time.Minute)
		client.Post("https://pilot.farmwell.test/login/phone/code", url.Values{
			"phone": {ngPhone},
		}).AssertRedirect("/login/phone")

		httpFake.AssertSentCount(2)
	})
}

func TestMiddlewareGuards(t *testing.T) {
	t.Run("EnsureContactIsVerified allows verified phone-only user and blocks unverified email", func(t *testing.T) {
		client := tests.New(t)
		phone := "+97455551234"
		verifiedAt := time.Now().UTC()
		phoneUser := models.User{
			Name:            "Phone Only",
			Phone:           &phone,
			PhoneVerifiedAt: &verifiedAt,
			Password:        "x",
		}
		if err := model.Create(client.Context(), &phoneUser); err != nil {
			t.Fatal(err)
		}

		res := runMiddleware(client.Context(), appmw.EnsureContactIsVerified{}, &phoneUser, "/settings/teams", nil)
		if res.Status != http.StatusOK {
			t.Fatalf("expected verified phone-only user to pass, got %d", res.Status)
		}

		unverified := client.Create(factories.User.State(factories.Unverified))
		res = runMiddleware(client.Context(), appmw.EnsureContactIsVerified{}, &unverified, "/settings/teams", nil)
		if res.Status != http.StatusFound {
			t.Fatalf("expected unverified email user redirect, got %d", res.Status)
		}
	})

	t.Run("EnsureTeamMembership enforces membership, MinimumRole, unknown slug 404, and Super Admin read-only elevation", func(t *testing.T) {
		client := tests.New(t)
		owner := client.Create(factories.User)
		outsider := client.Create(factories.User)
		superAdmin := client.Create(factories.User)
		superRole := enums.PlatformRoleSuperAdmin.String()
		if err := model.Update(client.Context(), &superAdmin, db.Values{"platform_role": superRole}); err != nil {
			t.Fatal(err)
		}

		team := client.Create(factories.Team)
		membership := models.Membership{
			TeamID: team.ID,
			UserID: owner.ID,
			Role:   enums.TeamRoleMember.String(),
		}
		if err := model.Create(client.Context(), &membership); err != nil {
			t.Fatal(err)
		}

		// Outsider is blocked with 403.
		res := runTeamMiddleware(client.Context(), appmw.EnsureTeamMembership{}, &outsider, team.Slug, http.MethodGet, "dashboard", nil)
		if res.Status != http.StatusForbidden {
			t.Fatalf("expected outsider 403, got %d", res.Status)
		}

		// Unknown slug returns 404.
		res = runTeamMiddleware(client.Context(), appmw.EnsureTeamMembership{}, &owner, "missing-team-slug", http.MethodGet, "dashboard", nil)
		if res.Status != http.StatusNotFound {
			t.Fatalf("expected missing team 404, got %d", res.Status)
		}

		// Member passes default check and fails MinimumRole=admin.
		var sawTeamID string
		req := makeRequest(client.Context(), &owner, http.MethodGet, "/"+team.Slug+"/dashboard", "dashboard", map[string]string{"current_team": team.Slug}, nil)
		okRes := (appmw.EnsureTeamMembership{}).Handle(req, func(r *web.Request) *web.Response {
			sawTeamID = permission.TeamID(r.Context())
			if cur := appmw.CurrentTeam(r.Context()); cur == nil || cur.ID != team.ID {
				return web.Abort(http.StatusInternalServerError)
			}
			return web.Text("ok")
		})
		if okRes.Status != http.StatusOK || sawTeamID != strconv.FormatInt(team.ID, 10) {
			t.Fatalf("expected member OK with permission team %d, got status=%d team=%q", team.ID, okRes.Status, sawTeamID)
		}

		res = runTeamMiddleware(client.Context(), appmw.EnsureTeamMembership{MinimumRole: "admin"}, &owner, team.Slug, http.MethodGet, "dashboard", nil)
		if res.Status != http.StatusForbidden {
			t.Fatalf("expected member to fail MinimumRole=admin, got %d", res.Status)
		}

		// Super Admin read-only elevation allows safe listed route and logs audit event; blocks write.
		access := support.PlatformAccessContext{
			ID:        "acc-1",
			UserID:    superAdmin.ID,
			TeamID:    team.ID,
			TeamName:  team.Name,
			TeamSlug:  team.Slug,
			Reason:    "Support review",
			ExpiresAt: time.Now().Add(time.Hour).Unix(),
		}
		res = runTeamMiddleware(client.Context(), appmw.EnsureTeamMembership{}, &superAdmin, team.Slug, http.MethodGet, "dashboard", map[string]any{
			support.PlatformAccessSessionKey: access,
		})
		if res.Status != http.StatusOK {
			t.Fatalf("expected super admin read-only elevation 200, got %d", res.Status)
		}
		client.AssertDatabaseHas("audit_events", db.Values{
			"team_id":  team.ID,
			"actor_id": superAdmin.ID,
			"action":   "platform.workspace_viewed",
		})

		res = runTeamMiddleware(client.Context(), appmw.EnsureTeamMembership{}, &superAdmin, team.Slug, http.MethodPost, "dashboard", map[string]any{
			support.PlatformAccessSessionKey: access,
		})
		if res.Status != http.StatusForbidden {
			t.Fatalf("expected write under platform access to return 403, got %d", res.Status)
		}
	})

	t.Run("EnsurePlatformImpersonationValid restores expired impersonator and logs out revoked impersonator", func(t *testing.T) {
		client := tests.New(t)
		admin := client.Create(factories.User)
		target := client.Create(factories.User)
		superRole := enums.PlatformRoleSuperAdmin.String()
		if err := model.Update(client.Context(), &admin, db.Values{"platform_role": superRole}); err != nil {
			t.Fatal(err)
		}

		imp := support.NewPlatformImpersonationContext("imp-1", admin.ID, admin.Name, target.ID, target.Name, target.Email, "Debug issue", time.Now().UTC())
		client.Travel(61 * time.Minute)
		client.ActingAs(&target).
			WithSession(map[string]any{support.PlatformImpersonationSessionKey: imp}).
			Get("/settings/profile").
			AssertRedirect("/platform")

		client.AssertDatabaseHas("audit_events", db.Values{
			"actor_id": admin.ID,
			"action":   "platform.impersonation_ended",
		})

		// Revoking super_admin logs the impersonated session out to /login.
		revokedAdmin := client.Create(factories.User)
		revokedImp := support.NewPlatformImpersonationContext("imp-2", revokedAdmin.ID, revokedAdmin.Name, target.ID, target.Name, target.Email, "Revoked", time.Now().UTC())
		client.ActingAs(&target).
			WithSession(map[string]any{support.PlatformImpersonationSessionKey: revokedImp}).
			Get("/settings/profile").
			AssertRedirect("/login")
	})

	t.Run("EnsurePilotPhoneAccess redirects home/login and restricts uninvited teams", func(t *testing.T) {
		client := tests.New(t)
		configurePhoneServices(client, services.PhoneLoginConfig{
			Enabled:   true,
			Provider:  "infobip",
			PilotHost: "pilot.farmwell.test",
		})

		client.Get("https://pilot.farmwell.test/").AssertRedirect("/login/phone")
		client.Get("https://pilot.farmwell.test/login").AssertRedirect("/login/phone")
		client.Get("https://pilot.farmwell.test/two-factor-challenge").AssertForbidden()

		user := client.Create(factories.User)
		phone := "+97455550000"
		verifiedAt := time.Now().UTC()
		if err := model.Update(client.Context(), &user, db.Values{
			"phone":             phone,
			"phone_verified_at": verifiedAt,
		}); err != nil {
			t.Fatal(err)
		}
		invitedTeam := client.Create(factories.Team)
		otherTeam := client.Create(factories.Team)
		acceptedAt := time.Now().UTC()
		inv := models.TeamInvitation{
			TeamID:     invitedTeam.ID,
			Phone:      &phone,
			Role:       enums.TeamRoleOperator.String(),
			InvitedBy:  user.ID,
			AcceptedAt: &acceptedAt,
		}
		if err := model.Create(client.Context(), &inv); err != nil {
			t.Fatal(err)
		}
		if err := model.Create(client.Context(), &models.Membership{
			TeamID: invitedTeam.ID,
			UserID: user.ID,
			Role:   enums.TeamRoleOperator.String(),
		}); err != nil {
			t.Fatal(err)
		}

		reqAllowed := makeRequest(client.Context(), &user, http.MethodGet, "https://pilot.farmwell.test/"+invitedTeam.Slug+"/dashboard", "dashboard", map[string]string{"current_team": invitedTeam.Slug}, map[string]any{
			appmw.PilotPhoneUserSessionKey: user.ID,
		})
		allowedRes := (appmw.EnsurePilotPhoneAccess{}).Handle(reqAllowed, func(*web.Request) *web.Response { return web.Text("ok") })
		if allowedRes.Status != http.StatusOK {
			t.Fatalf("expected invited pilot team 200, got %d", allowedRes.Status)
		}

		reqBlocked := makeRequest(client.Context(), &user, http.MethodGet, "https://pilot.farmwell.test/"+otherTeam.Slug+"/dashboard", "dashboard", map[string]string{"current_team": otherTeam.Slug}, map[string]any{
			appmw.PilotPhoneUserSessionKey: user.ID,
		})
		blockedRes := (appmw.EnsurePilotPhoneAccess{}).Handle(reqBlocked, func(*web.Request) *web.Response { return web.Text("ok") })
		if blockedRes.Status != http.StatusForbidden {
			t.Fatalf("expected uninvited pilot team 403, got %d", blockedRes.Status)
		}
	})
}

func TestTeamPolicyPermissionsAndTeamIsolation(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	owner := client.Create(factories.User)
	admin := client.Create(factories.User)
	member := client.Create(factories.User)
	operator := client.Create(factories.User)
	investor := client.Create(factories.User)

	personalTeam, _ := policies.PersonalTeam(ctx, &owner)
	teamA := client.Create(factories.Team)
	teamB := client.Create(factories.Team)

	for _, entry := range []struct {
		user *models.User
		role enums.TeamRole
	}{
		{&owner, enums.TeamRoleOwner},
		{&admin, enums.TeamRoleAdmin},
		{&member, enums.TeamRoleMember},
		{&operator, enums.TeamRoleOperator},
		{&investor, enums.TeamRoleInvestor},
	} {
		if err := model.Create(ctx, &models.Membership{
			TeamID: teamA.ID,
			UserID: entry.user.ID,
			Role:   entry.role.String(),
		}); err != nil {
			t.Fatal(err)
		}
		if err := policies.SyncMembershipRole(ctx, entry.user, teamA.ID, entry.role.String()); err != nil {
			t.Fatal(err)
		}
	}

	// Owner cannot delete personal team, can delete non-personal team.
	if err := policies.DeleteTeam(personalTeam)(ctx, &owner); err == nil {
		t.Fatal("expected owner to be denied deleting personal team")
	}
	if err := policies.DeleteTeam(&teamA)(ctx, &owner); err != nil {
		t.Fatalf("expected owner to delete non-personal team: %v", err)
	}

	// Role checks match TeamPolicy.php.
	if err := policies.ManageFinance(&teamA)(ctx, &admin); err != nil {
		t.Fatalf("expected admin ManageFinance: %v", err)
	}
	if err := policies.ViewAuditEvents(&teamA)(ctx, &admin); err == nil {
		t.Fatal("expected admin denied ViewAuditEvents")
	}
	if err := policies.ViewFieldWork(&teamA)(ctx, &member); err != nil {
		t.Fatalf("expected member ViewFieldWork: %v", err)
	}
	if err := policies.ManageFieldWork(&teamA)(ctx, &operator); err != nil {
		t.Fatalf("expected operator ManageFieldWork: %v", err)
	}
	if err := policies.ViewFarmOperations(&teamA)(ctx, &operator); err == nil {
		t.Fatal("expected operator denied ViewFarmOperations")
	}
	if err := policies.ViewInvestorPortal(&teamA)(ctx, &investor); err != nil {
		t.Fatalf("expected investor ViewInvestorPortal: %v", err)
	}

	// Team A role does not grant permissions on Team B.
	if err := policies.ManageFinance(&teamB)(ctx, &admin); err == nil {
		t.Fatal("expected Team A admin denied ManageFinance on Team B")
	}
	if err := policies.ViewTeam(&teamB)(ctx, &owner); err == nil {
		t.Fatal("expected Team A owner denied ViewTeam on Team B")
	}
}

func configurePhoneServices(client *laraveltest.Client, cfg services.PhoneLoginConfig) {
	svc := services.From(client.Context())
	svc.PhoneLogin = cfg
	svc.Infobip = services.NewInfobipClient(services.InfobipConfig{
		BaseURL:       "https://abc.api.infobip.com",
		Key:           "infobip-secret",
		ApplicationID: "app-id",
		MessageID:     "msg-id",
	}, cfg)
	svc.KudiSMS = services.NewKudiSMSClient(services.KudiSMSConfig{
		Key:             "kudi-secret",
		Sender:          "Farmwell",
		ApplicationCode: "app-code",
		TemplateCode:    "tpl-code",
	})
}

func makeRequest(ctx context.Context, user *models.User, method, target, routeName string, pathValues map[string]string, sessionData map[string]any) *web.Request {
	httpReq := httptest.NewRequest(method, target, nil)
	for k, v := range pathValues {
		httpReq.SetPathValue(k, v)
	}
	req := web.NewRequest(httpReq)
	req = req.WithContext(auth.WithUser(ctx, user))
	req.SetRoute(web.Route{Name: routeName, Methods: []string{method}})
	req.SetSession(session.New("", nil))
	if sessionData != nil {
		for k, v := range sessionData {
			req.Session().Put(k, v)
		}
	}
	return req
}

func authInertiaGet(client *laraveltest.Client, target string) *webtest.Response {
	version, _ := vite.From(client.Context()).ManifestHash()
	return client.
		WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", version).
		Get(target)
}

func runMiddleware(ctx context.Context, mw web.Middleware, user *models.User, path string, sessionData map[string]any) *web.Response {
	req := makeRequest(ctx, user, http.MethodGet, path, "", nil, sessionData)
	return mw.Handle(req, func(*web.Request) *web.Response {
		return web.Text("ok")
	})
}

func runTeamMiddleware(ctx context.Context, mw web.Middleware, user *models.User, slug, method, routeName string, sessionData map[string]any) *web.Response {
	req := makeRequest(ctx, user, method, "/"+slug+"/dashboard", routeName, map[string]string{"current_team": slug}, sessionData)
	return mw.Handle(req, func(*web.Request) *web.Response {
		return web.Text("ok")
	})
}

func TestTeamPathRewriteAndRouteCoexistence(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	team, err := policies.PersonalTeam(client.Context(), &user)
	if err != nil || team == nil {
		t.Fatalf("expected personal team: team=%v err=%v", team, err)
	}

	// Direct internal prefix access is rejected with 404.
	client.Get("/_t/" + team.Slug + "/notifications").AssertNotFound()
	client.Get("/_t/" + team.Slug + "/notifications/count").AssertNotFound()
	client.Get("/_t").AssertNotFound()

	// Unauthenticated visit stores external path (without /_t) in url.intended.
	externalPath := appmw.TeamPath(team.Slug, "notifications")
	client.Get(externalPath).
		AssertRedirect("/login").
		AssertSessionHas("url.intended", "http://example.com"+externalPath)

	// Authenticated team route works without leaking /_t into JSON/page URL.
	countRes := client.ActingAs(&user).GetJSON(appmw.TeamPath(team.Slug, "notifications/count")).AssertOK()
	if strings.Contains(countRes.Body, "/_t") {
		t.Fatalf("expected no /_t leak in response body, got %s", countRes.Body)
	}

	// Conflicting-shape routes coexist cleanly alongside /_t/{current_team}/...
	authInertiaGet(client, "/reset-password/sample-token?email=test%40example.com").AssertOK().AssertJSONPath("component", "auth/ResetPassword")
	client.ActingAs(&user).Get("/email/verify/1/invalid").AssertForbidden()
	client.ActingAs(&user).Get("/invitations/missing-code/accept").AssertNotFound()
}

func TestAuthenticatedRedirectsOnGuestRoutesAndPilotHome(t *testing.T) {
	t.Run("authenticated owner redirects to team dashboard on guest routes", func(t *testing.T) {
		client := tests.New(t)
		configurePhoneServices(client, services.PhoneLoginConfig{
			Enabled:  true,
			Provider: "infobip",
		})
		owner := client.Create(factories.User)
		team, err := policies.PersonalTeam(client.Context(), &owner)
		if err != nil || team == nil {
			t.Fatalf("expected personal team: team=%v err=%v", team, err)
		}

		expected := "/" + team.Slug + "/dashboard"
		for _, path := range []string{"/login", "/register", "/forgot-password", "/login/phone"} {
			res := client.ActingAs(&owner).WithoutRedirects().Get(path)
			res.AssertRedirect(expected)
			if strings.Contains(res.Header.Get("Location"), "/_t/") {
				t.Fatalf("redirect leaked internal /_t/ prefix: %s", res.Header.Get("Location"))
			}
		}

		client.ActingAs(&owner).Get(expected).AssertOK()
	})

	t.Run("authenticated investor-only user redirects to investor portal", func(t *testing.T) {
		client := tests.New(t)
		investor := client.Create(factories.User)
		team := client.Create(factories.Team)
		if err := model.Create(client.Context(), &models.Membership{
			TeamID: team.ID,
			UserID: investor.ID,
			Role:   enums.TeamRoleInvestor.String(),
		}); err != nil {
			t.Fatalf("create investor membership: %v", err)
		}
		if err := model.Update(client.Context(), &investor, db.Values{"current_team_id": team.ID}); err != nil {
			t.Fatalf("set current team: %v", err)
		}

		expected := "/" + team.Slug + "/investor-portal"
		client.ActingAs(&investor).WithoutRedirects().Get("/login").AssertRedirect(expected)
	})

	t.Run("full-workspace pilot host home redirects authenticated users directly and guests to login", func(t *testing.T) {
		client := tests.New(t)
		configurePhoneServices(client, services.PhoneLoginConfig{
			Enabled:       true,
			Provider:      "infobip",
			PilotHost:     "app.farmwell.test",
			FullWorkspace: true,
		})

		owner := client.Create(factories.User)
		ownerTeam, err := policies.PersonalTeam(client.Context(), &owner)
		if err != nil || ownerTeam == nil {
			t.Fatalf("expected owner team: team=%v err=%v", ownerTeam, err)
		}

		investor := client.Create(factories.User)
		invTeam := client.Create(factories.Team)
		if err := model.Create(client.Context(), &models.Membership{
			TeamID: invTeam.ID,
			UserID: investor.ID,
			Role:   enums.TeamRoleInvestor.String(),
		}); err != nil {
			t.Fatalf("create investor membership: %v", err)
		}
		if err := model.Update(client.Context(), &investor, db.Values{"current_team_id": invTeam.ID}); err != nil {
			t.Fatalf("set investor current team: %v", err)
		}

		// Authenticated users launch PWA start_url "/" directly to their workspace home.
		client.ActingAs(&owner).WithoutRedirects().Get("https://app.farmwell.test/").
			AssertRedirect("/" + ownerTeam.Slug + "/dashboard")
		client.ActingAs(&investor).WithoutRedirects().Get("https://app.farmwell.test/").
			AssertRedirect("/" + invTeam.Slug + "/investor-portal")

		// Guest with Infobip enabled -> /login/phone; with Infobip disabled -> /login.
		client.WithoutRedirects().Get("https://app.farmwell.test/").AssertRedirect("/login/phone")
		services.From(client.Context()).Infobip = nil
		client.WithoutRedirects().Get("https://app.farmwell.test/").AssertRedirect("/login")
	})

	t.Run("authenticated user with no active teams redirects safely without 500", func(t *testing.T) {
		client := tests.New(t)
		regular := client.Create(factories.User)
		if _, err := db.Table("team_members").WhereEq("user_id", regular.ID).Delete(client.Context()); err != nil {
			t.Fatalf("remove regular memberships: %v", err)
		}
		if err := model.Update(client.Context(), &regular, db.Values{"current_team_id": nil}); err != nil {
			t.Fatalf("clear regular current team: %v", err)
		}
		client.ActingAs(&regular).WithoutRedirects().Get("/login").AssertRedirect("/settings/teams")

		superRole := enums.PlatformRoleSuperAdmin.String()
		admin := client.Create(factories.User)
		if _, err := db.Table("team_members").WhereEq("user_id", admin.ID).Delete(client.Context()); err != nil {
			t.Fatalf("remove admin memberships: %v", err)
		}
		if err := model.Update(client.Context(), &admin, db.Values{
			"current_team_id": nil,
			"platform_role":   superRole,
		}); err != nil {
			t.Fatalf("update super admin: %v", err)
		}
		client.ActingAs(&admin).WithoutRedirects().Get("/login").AssertRedirect("/platform")
	})

	t.Run("restricted pilot host redirects verified pilot user to invited team and blocks others", func(t *testing.T) {
		client := tests.New(t)
		configurePhoneServices(client, services.PhoneLoginConfig{
			Enabled:       true,
			Provider:      "infobip",
			PilotHost:     "pilot.farmwell.test",
			FullWorkspace: false,
		})

		user := client.Create(factories.User)
		phone := "+97455551111"
		verifiedAt := time.Now().UTC()
		if err := model.Update(client.Context(), &user, db.Values{
			"phone":             phone,
			"phone_verified_at": verifiedAt,
		}); err != nil {
			t.Fatalf("update phone user: %v", err)
		}

		uninvitedTeam := client.Create(factories.Team)
		invitedTeam := client.Create(factories.Team)
		acceptedAt := time.Now().UTC()
		inv := models.TeamInvitation{
			TeamID:     invitedTeam.ID,
			Phone:      &phone,
			Role:       enums.TeamRoleOperator.String(),
			InvitedBy:  user.ID,
			AcceptedAt: &acceptedAt,
		}
		if err := model.Create(client.Context(), &inv); err != nil {
			t.Fatalf("create invitation: %v", err)
		}
		for _, tm := range []models.Team{uninvitedTeam, invitedTeam} {
			if err := model.Create(client.Context(), &models.Membership{
				TeamID: tm.ID,
				UserID: user.ID,
				Role:   enums.TeamRoleOperator.String(),
			}); err != nil {
				t.Fatalf("create membership: %v", err)
			}
		}
		// Even if user's current_team_id points to an uninvited team, redirect must stay on invitedTeam.
		if err := model.Update(client.Context(), &user, db.Values{"current_team_id": uninvitedTeam.ID}); err != nil {
			t.Fatalf("set current team to uninvited: %v", err)
		}

		expected := "/" + invitedTeam.Slug + "/dashboard"
		for _, tc := range []struct {
			path  string
			route string
			mw    web.Middleware
		}{
			{path: "https://pilot.farmwell.test/", route: "home", mw: appmw.EnsurePilotPhoneAccess{}},
			{path: "https://pilot.farmwell.test/login", route: "login", mw: appmw.EnsurePilotPhoneAccess{}},
			{path: "https://pilot.farmwell.test/login/phone", route: "phone-login.show", mw: appmw.RedirectIfAuthenticated{}},
		} {
			reqAllowed := makeRequest(client.Context(), &user, http.MethodGet, tc.path, tc.route, nil, map[string]any{
				appmw.PilotPhoneUserSessionKey: user.ID,
			})
			resAllowed := tc.mw.Handle(reqAllowed, func(*web.Request) *web.Response { return web.Text("next") })
			if resAllowed.Status != http.StatusFound || resAllowed.Header.Get("Location") != expected {
				t.Fatalf("%s with pilot session: got status=%d location=%q, want 302 %q", tc.path, resAllowed.Status, resAllowed.Header.Get("Location"), expected)
			}

			reqNoPilot := makeRequest(client.Context(), &user, http.MethodGet, tc.path, tc.route, nil, nil)
			resNoPilot := tc.mw.Handle(reqNoPilot, func(*web.Request) *web.Response { return web.Text("next") })
			if resNoPilot.Status != http.StatusForbidden {
				t.Fatalf("%s without pilot session: got status=%d, want 403", tc.path, resNoPilot.Status)
			}
		}
	})
}
