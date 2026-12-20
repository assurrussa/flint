package analytics

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/web"
	"golang.org/x/oauth2"
	admin "google.golang.org/api/analyticsadmin/v1beta"
	data "google.golang.org/api/analyticsdata/v1beta"
	"google.golang.org/api/option"
	search "google.golang.org/api/searchconsole/v1"

	"github.com/assurrussa/flint"
)

// GoogleOAuth configures the separate, read-only Google consent flow. The
// trusted application URL is independent of the incoming Host header. An
// explicit RedirectURL must route to the same callback and panel session.
type GoogleOAuth struct {
	AppURL       string
	RedirectURL  string
	ClientID     string `json:"-"`
	ClientSecret string `json:"-"`
}

func (s *service) hasOAuth() bool {
	for _, b := range s.sites {
		if b.oauth {
			return true
		}
	}
	return false
}

func trustedURL(address string) bool {
	u, err := url.Parse(address)
	return err == nil && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" &&
		(u.Scheme == "https" || u.Scheme == "http" &&
			(u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"))
}

func (s *service) configureOAuth() error {
	cfg := &s.google
	if s.manage == nil || cfg.ClientID == "" || cfg.ClientSecret == "" ||
		cfg.RedirectURL == "" && !trustedURL(cfg.AppURL) || cfg.RedirectURL != "" && !trustedURL(cfg.RedirectURL) {
		return errors.New("analytics: configure Google OAuth credentials, trusted URL and a connection policy")
	}
	for i, b := range s.sites {
		if b.oauth {
			s.sites[i].configuration = digest(b.scope(), cfg.ClientID)
			s.sites[i].credentials = cfg
		}
	}
	return nil
}

func (s *service) callbackURL(r *web.Request) string {
	if s.google.RedirectURL != "" {
		return s.google.RedirectURL
	}
	return strings.TrimRight(s.google.AppURL, "/") + flint.PanelURL(r, callbackPath)
}

func (b binding) oauthConfig(redirect string) oauth2.Config {
	scope := data.AnalyticsReadonlyScope
	if b.source == searchSource {
		scope = search.WebmastersReadonlyScope
	}
	return oauth2.Config{
		ClientID: b.credentials.ClientID, ClientSecret: b.credentials.ClientSecret,
		RedirectURL: redirect, Scopes: []string{scope},
		Endpoint: oauth2.Endpoint{ //nolint:gosec // Public Google endpoints.
			AuthURL:  "https://accounts.google.com/o/oauth2/v2/auth",
			TokenURL: "https://oauth2.googleapis.com/token", AuthStyle: oauth2.AuthStyleInParams,
		},
	}
}

type propertyOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

const maxOptions = 500

func (b binding) options(ctx context.Context, token *oauth2.Token) ([]propertyOption, error) {
	options := []option.ClientOption{
		option.WithHTTPClient(authenticated(token).client(ctx)),
		option.WithLogger(slog.New(slog.DiscardHandler)),
	}
	if b.source == searchSource {
		return b.searchOptions(ctx, options)
	}
	return b.ga4Options(ctx, options)
}

func (b binding) ga4Options(ctx context.Context, options []option.ClientOption) ([]propertyOption, error) {
	api, err := admin.NewService(ctx, options...)
	if err != nil {
		return nil, errGrant
	}
	out := []propertyOption{}
	token := ""
	for pageIndex := 0; pageIndex < 10; pageIndex++ {
		res, err := googleCall(ctx, func() (*admin.GoogleAnalyticsAdminV1betaListAccountSummariesResponse, error) {
			return api.AccountSummaries.List().PageSize(200).PageToken(token).Context(ctx).Do()
		})
		if err != nil || res == nil {
			return nil, errGrant
		}
		out = b.appendProperties(out, res)
		if len(out) >= maxOptions {
			break
		}
		token = res.NextPageToken
		if token == "" {
			break
		}
	}
	return out, nil
}

func (b binding) searchOptions(ctx context.Context, options []option.ClientOption) ([]propertyOption, error) {
	api, err := search.NewService(ctx, options...)
	if err != nil {
		return nil, errGrant
	}
	res, err := googleCall(ctx, func() (*search.SitesListResponse, error) { return api.Sites.List().Context(ctx).Do() })
	if err != nil || res == nil {
		return nil, errGrant
	}
	out := []propertyOption{}
	for _, p := range res.SiteEntry {
		if p == nil || p.PermissionLevel == "siteUnverifiedUser" {
			continue
		}
		if searchProperty(b.host, p.SiteUrl) && (b.property == "" || b.property == p.SiteUrl) {
			out = append(out, propertyOption{p.SiteUrl, p.SiteUrl})
			if len(out) >= maxOptions {
				break
			}
		}
	}
	return out, nil
}

func googleCall[T any](ctx context.Context, call func() (T, error)) (T, error) {
	for attempt := 0; ; attempt++ {
		result, err := call()
		if err == nil || !retryGoogle(ctx, err, attempt) {
			return result, err
		}
	}
}

func revoke(ctx context.Context, refresh string) bool {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	form := url.Values{"token": {refresh}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://oauth2.googleapis.com/revoke",
		strings.NewReader(form.Encode()))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := *http.DefaultClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func (b binding) appendProperties(out []propertyOption,
	res *admin.GoogleAnalyticsAdminV1betaListAccountSummariesResponse,
) []propertyOption {
	for _, acct := range res.AccountSummaries {
		if acct == nil {
			continue
		}
		for _, p := range acct.PropertySummaries {
			if p == nil {
				continue
			}
			id, ok := strings.CutPrefix(p.Property, "properties/")
			if ok && propertyID.MatchString(id) && (b.property == "" || b.property == id) && len(p.DisplayName) <= 1024 {
				out = append(out, propertyOption{id, p.DisplayName + " (" + id + ")"})
				if len(out) >= maxOptions {
					return out
				}
			}
		}
	}

	return out
}
