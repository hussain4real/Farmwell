package support

import (
	"net/url"
	"regexp"
	"strings"
)

const (
	PilotCallingCodeNG      = "+234"
	PilotCallingCodeQA      = "+974"
	PilotPhoneNumberPattern = `^\+(?:234[1-9][0-9]{9}|974[1-9][0-9]{7})$`
)

var (
	e164PhonePattern      = regexp.MustCompile(`^\+[1-9]\d{7,14}$`)
	e164CallingCodePrefix = regexp.MustCompile(`^\+(?:[17]|2[07]|3[0-469]|4[013-9]|5[1-8]|6[0-6]|8[1246]|9[0-58]|[0-9]{3})`)
	pilotPhoneRegex       = regexp.MustCompile(PilotPhoneNumberPattern)
	pilotCountries        = map[string]string{
		"NG": PilotCallingCodeNG,
		"QA": PilotCallingCodeQA,
	}
	phoneSeparatorReplacer = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "")
)

func PhoneCallingCodeForRecipient(phone string) (string, bool) {
	if !e164PhonePattern.MatchString(phone) {
		return "", false
	}

	match := e164CallingCodePrefix.FindString(phone)
	if match == "" {
		return "", false
	}

	return match, true
}

func IsValidE164Phone(phone string) bool {
	return e164PhonePattern.MatchString(phone)
}

func NormalizePhone(raw string) string {
	cleaned := phoneSeparatorReplacer.Replace(strings.TrimSpace(raw))
	if strings.HasPrefix(cleaned, "00") && len(cleaned) > 2 {
		return "+" + cleaned[2:]
	}

	return cleaned
}

func PilotPhoneCountries() map[string]string {
	out := make(map[string]string, len(pilotCountries))
	for k, v := range pilotCountries {
		out[k] = v
	}

	return out
}

func IsValidPilotPhone(phone string) bool {
	return pilotPhoneRegex.MatchString(phone)
}

func PilotCountryForPhone(phone string) (string, bool) {
	code, ok := PhoneCallingCodeForRecipient(phone)
	if !ok {
		return "", false
	}

	for country, callingCode := range pilotCountries {
		if callingCode == code {
			return country, true
		}
	}

	return "", false
}

func IsPilotHost(host string, pilotHost string) bool {
	return pilotHost != "" && host == pilotHost
}

func PilotInvitationURL(pilotHost string, inviteCode string, fallbackBaseURL string) string {
	path := "/login/phone?invite=" + url.QueryEscape(inviteCode)
	if pilotHost != "" {
		return "https://" + pilotHost + path
	}

	base := strings.TrimRight(fallbackBaseURL, "/")
	if base == "" {
		return path
	}

	return base + path
}

func PilotCallingCode(queryCountry string, cookieCountry string, cfIPCountry string) string {
	for _, country := range []string{queryCountry, cookieCountry, cfIPCountry} {
		if code, ok := pilotCountries[country]; ok {
			return code
		}
	}

	return PilotCallingCodeNG
}
