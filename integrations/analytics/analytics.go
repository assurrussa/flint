// Package analytics adds site-authorized, locally stored reports to a Flint panel.
package analytics

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/schedule"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
)

const (
	moduleID     = "flint.analytics"
	page         = "Flint/Analytics"
	path         = "/analytics"
	ga4Source    = "ga4"
	searchSource = "search"
	week         = 7
	month        = 30
)

// Config belongs to the host. CanView must authorize each individual site.
type Config struct {
	Sites   []Site
	CanView func(*web.Request, string) bool
	// CanManage controls OAuth grants independently from report access.
	CanManage func(*web.Request, string) bool
	Google    *GoogleOAuth
	// Cron uses Laravel's scheduler time zone. The default is hourly.
	Cron string
	// FreshFor defaults to two hours.
	FreshFor time.Duration
}

// Site identifies one host. Hostname scopes every GA4 request, including totals.
type Site struct {
	ID, Name, Hostname, TimeZone string
	GA4                          *GA4
	SearchConsole                *SearchConsole
}

// GA4 binds a site to a numeric property ID. Increase Version when changing
// ownership or scope. A new client or rotated key for the same account can reuse it.
type GA4 struct {
	Property string
	Version  int64
	Account  ServiceAccount `json:"-"`
	// OAuth lets a manager select the property. Set Property to restrict that choice.
	OAuth bool
	// Reader replaces the Google client and owns its own credentials.
	Reader GA4Reader `json:"-"`
}

type service struct {
	sites    []binding
	view     func(*web.Request, string) bool
	manage   func(*web.Request, string) bool
	google   GoogleOAuth
	cron     string
	freshFor time.Duration
}

type binding struct {
	id, name, host, source, property string
	zone                             *time.Location
	version                          int64
	reader                           GA4Reader
	search                           *googleReader
	oauth                            bool
	configuration, generation        string
	credentials                      *GoogleOAuth
}

var (
	identifier = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	hostname   = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,251}[a-z0-9]$`)
	propertyID = regexp.MustCompile(`^[1-9][0-9]{0,19}$`)
)

// New installs only configured sources. Without sources it contributes no
// migration, route, queue handler or scheduled task.
func New(cfg Config) flint.Module {
	s, err := configure(cfg)
	m := flint.Module{ID: moduleID, Validate: func() error { return err }}
	if err != nil || len(s.sites) == 0 {
		return m
	}
	m.Package = s
	m.Migrations = migrations()
	m.Routes = []flint.Route{
		flint.Get(path, s.show).Renders(page).Policy(s.authorize).WithNavigation(flint.Navigation{
			ID: moduleID, Title: "Analytics", Titles: map[string]string{"ru": "Аналитика"}, Icon: "monitor",
		}),
	}
	if s.hasOAuth() {
		m.Migrations = append(m.Migrations, googleMigrations()...)
		m.Routes = append(m.Routes, s.connectionRoutes()...)
	}
	return m
}

func configure(cfg Config) (*service, error) {
	s := &service{view: cfg.CanView, manage: cfg.CanManage, cron: cfg.Cron, freshFor: cfg.FreshFor}
	if cfg.Google != nil {
		s.google = *cfg.Google
	}
	if s.cron == "" {
		s.cron = "0 * * * *"
	}
	if s.freshFor == 0 {
		s.freshFor = 2 * time.Hour
	}
	seen := make(map[string]bool)
	for _, site := range cfg.Sites {
		if site.GA4 == nil && site.SearchConsole == nil {
			continue
		}
		if seen[site.ID] || !identifier.MatchString(site.ID) || cfg.CanView == nil || s.freshFor < 0 {
			return nil, errors.New("analytics: expected unique site IDs, a view policy and a positive lifetime")
		}
		seen[site.ID] = true
		if site.GA4 != nil {
			b, err := configureGA4(site, *site.GA4)
			if err != nil {
				return nil, err
			}
			s.sites = append(s.sites, b)
		}
		if site.SearchConsole != nil {
			b, err := configureSearch(site, *site.SearchConsole)
			if err != nil {
				return nil, err
			}
			s.sites = append(s.sites, b)
		}
	}
	if s.hasOAuth() {
		if err := s.configureOAuth(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func configureGA4(site Site, cfg GA4) (binding, error) {
	zone, err := time.LoadLocation(site.TimeZone)
	host := strings.ToLower(site.Hostname)
	if err != nil || site.TimeZone == "" || site.TimeZone == "Local" || !hostname.MatchString(host) ||
		(!cfg.OAuth || cfg.Property != "") && !propertyID.MatchString(cfg.Property) || cfg.Version < 1 {
		return binding{}, errors.New("analytics: configure hostname, IANA time zone, GA4 property ID and binding version")
	}
	reader := cfg.Reader
	switch {
	case cfg.OAuth:
		if reader != nil || cfg.Account != (ServiceAccount{}) {
			return binding{}, errCredentials
		}
	case reader == nil:
		reader, err = cfg.Account.client()
		if err != nil {
			return binding{}, err
		}
	case cfg.Account != (ServiceAccount{}):
		return binding{}, errors.New("analytics: choose one GA4 reader or service account")
	}
	name := site.Name
	if name == "" {
		name = host
	}
	return binding{
		id: site.ID, name: name, host: host, zone: zone, source: ga4Source,
		property: cfg.Property, version: cfg.Version, reader: reader, oauth: cfg.OAuth,
	}, nil
}

func (s *service) Register(r *laravel.Registrar) error {
	cfg := r.Config().Queue
	conn, ok := cfg.Connections[cfg.Default]
	if !ok || conn.Driver == "sync" || conn.Driver == "discard" {
		return errors.New("analytics: configure a durable queue for background refresh")
	}
	r.Services(s)
	r.Jobs(refreshJob{})
	r.Schedule(func(_ context.Context, plan *schedule.Schedule) {
		plan.Call("flint:analytics:refresh", s.dispatch).Cron(s.cron).WithoutOverlapping()
	})
	return nil
}

func (b binding) key() string { return b.id + "." + b.source }

func (b binding) scope() string {
	if b.generation != "" {
		return digest(b.configuration, b.generation, b.property)
	}
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\x00%d\x00%s\x00%s\x00%s", b.key(), b.version, b.property, b.host, b.zone))
	return hex.EncodeToString(sum[:])
}
