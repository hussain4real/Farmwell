package welcome

import (
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

const sitemapXML = `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url>
    <loc>https://farmwell.app/</loc>
  </url>
  <url>
    <loc>https://farmwell.app/pricing</loc>
  </url>
  <url>
    <loc>https://farmwell.app/privacy</loc>
  </url>
  <url>
    <loc>https://farmwell.app/terms</loc>
  </url>
</urlset>
`

func marketingProps(r *web.Request) inertia.Props {
	cfg := config.From(r)
	billingCfg := services.BillingConfig{
		TrialDays:                services.DefaultBillingTrialDays,
		StarterAIMonthlyLimit:    services.DefaultStarterAIMonthlyLimit,
		ProMonthlyNGNMinor:       services.DefaultProMonthlyNGNMinor,
		ProAnnualNGNMinor:        services.DefaultProAnnualNGNMinor,
		ProUSDDisplay:            services.DefaultProUSDDisplay,
		ProAnnualUSDDisplay:      services.DefaultProUSDDisplay * 10,
		InvestorMonthlyNGNMinor:  services.DefaultInvestorMonthlyNGNMinor,
		InvestorAnnualNGNMinor:   services.DefaultInvestorAnnualNGNMinor,
		InvestorUSDDisplay:       services.DefaultInvestorUSDDisplay,
		InvestorAnnualUSDDisplay: services.DefaultInvestorUSDDisplay * 10,
		SupportEmail:             services.DefaultMarketingSupportEmail,
	}
	if svc := services.From(r); svc != nil {
		billingCfg = svc.Billing
	}
	catalog := billingCfg.PublicCatalog()

	return inertia.Props{
		"publicAppOrigin":  cfg.App.URL,
		"pricing":          catalog,
		"trialDays":        catalog.TrialDays,
		"whatsappSalesUrl": catalog.WhatsAppSalesURL,
	}
}

func appNameFromRequest(r *web.Request) string {
	cfg := config.From(r)
	if cfg.App.Name == "" {
		return "Farmwell"
	}
	return cfg.App.Name
}

func Show(r *web.Request) *web.Response {
	return inertia.Render("Welcome", marketingProps(r))
}

func Pricing(r *web.Request) *web.Response {
	return inertia.Render("Pricing", marketingProps(r))
}

func gaMeasurementIDFromRequest(r *web.Request) string {
	if svc := services.From(r.Context()); svc != nil {
		return svc.Analytics.GAMeasurementID
	}
	return ""
}

func publicGTMContainerIDFromRequest(r *web.Request) string {
	if models.CurrentUser(r.Context()) != nil {
		return ""
	}
	if svc := services.From(r.Context()); svc != nil {
		return svc.Analytics.GTMContainerID
	}
	return ""
}

func Privacy(r *web.Request) *web.Response {
	return web.View("privacy", map[string]string{
		"AppName":         appNameFromRequest(r),
		"Locale":          "en",
		"GAMeasurementID": gaMeasurementIDFromRequest(r),
		"GTMContainerID":  publicGTMContainerIDFromRequest(r),
	})
}

func Terms(r *web.Request) *web.Response {
	return web.View("terms", map[string]string{
		"AppName":         appNameFromRequest(r),
		"Locale":          "en",
		"GAMeasurementID": gaMeasurementIDFromRequest(r),
		"GTMContainerID":  publicGTMContainerIDFromRequest(r),
	})
}

func Sitemap(*web.Request) *web.Response {
	res := web.Text(sitemapXML)
	res.Header.Set("Content-Type", "application/xml; charset=utf-8")
	return res
}
