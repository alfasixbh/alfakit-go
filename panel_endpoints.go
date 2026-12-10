package alfakit

import (
	"strings"

	"go.laravel.com/cookie"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

// Panel-wide endpoints: the language switch, global search and the command palette.

// GloballySearchable lists the attributes global search looks in (none by default, which
// leaves the resource out of global search).
type GloballySearchable interface {
	GloballySearchableAttributes() []string
}

// GlobalSearchLimited sets how many records of the resource global search lists (default 50).
type GlobalSearchLimited interface {
	GlobalSearchResultsLimit() int
}

func globallySearchable(resource Resource) []string {
	if searchable, ok := resource.(GloballySearchable); ok {
		return searchable.GloballySearchableAttributes()
	}
	return nil
}

// switchLocale is `POST _alfakit/locale` `{locale}`: keeps the picked language in the session
// and a cookie, then back. Guests may switch too.
func (p *Panel) switchLocale(r *web.Request) *web.Response {
	body, err := r.JSON[struct {
		Locale any `json:"locale"`
	}]()
	if err != nil {
		return web.Abort(400)
	}
	var form struct {
		Locale string `json:"locale"`
	}
	form.Locale, _ = body.Locale.(string)
	var codes []string
	for _, locale := range p.localization.all() {
		codes = append(codes, locale.Code())
	}
	t := p.Scope(p.visit(r)).Translator()
	errors, err := validation.Validate(r, &form, rule.Field(&form.Locale, TranslateRules(t, rule.Required, rule.In(codes...))...))
	if err != nil {
		return web.Fail(err)
	}
	if len(errors) > 0 {
		return web.InvalidErrors(errors)
	}
	if r.HasSession() {
		r.Session().Put(LocaleSessionKey, form.Locale)
	}
	return back(r, p.URL("")).WithCookie(cookie.Forever(LocaleCookie, form.Locale))
}

// globalSearch is `GET _alfakit/global-search?search=`: matching records of every searchable
// resource the user may see, grouped by resource. Only the resources' declared attributes
// reach SQL; the search text is a bound value.
func (p *Panel) globalSearchEndpoint(r *web.Request) *web.Response {
	groups := []Map{}
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	if search == "" || !p.hasGlobalSearch() {
		return web.JSON(Map{"groups": groups})
	}
	s := p.Scope(p.visit(r))
	for _, resource := range p.resources {
		attributes := globallySearchable(resource)
		if isNested(resource) || len(attributes) == 0 || !Can(resource, AbilityViewAny, s) {
			continue
		}
		limit := 50
		if limited, ok := resource.(GlobalSearchLimited); ok && limited.GlobalSearchResultsLimit() > 0 {
			limit = limited.GlobalSearchResultsLimit()
		}
		records, err := resource.Source().List(r, ListQuery{Constraints: []Constraint{Search(attributes, search)}, Page: 1, PerPage: limit})
		if err != nil {
			return web.Fail(err)
		}
		results := []Map{}
		for _, record := range records {
			if !Can(resource, AbilityUpdate, s.WithRecord(record)) {
				continue
			}
			results = append(results, Map{"title": RecordTitle(resource, record), "url": p.editURL(resource, record)})
		}
		if len(results) > 0 {
			groups = append(groups, Map{"label": upperFirst(PluralModelLabelOf(resource)), "results": results})
		}
	}
	return web.JSON(Map{"groups": groups})
}

// commandPaletteEndpoint is `GET _alfakit/command-palette`: "New …" links of the resources
// the user may create in, and the records they opened last (RecentRecords).
func (p *Panel) commandPaletteEndpoint(r *web.Request) *web.Response {
	create, recent := []Map{}, []Map{}
	if p.commandPalette == nil || *p.commandPalette {
		visit := p.visit(r)
		s := p.Scope(visit)
		if visit.User != nil {
			recent = p.recentFor(r, s, *visit.User)
		}
		for _, resource := range p.resources {
			if isNested(resource) || !Can(resource, AbilityCreate, s) {
				continue
			}
			create = append(create, Map{
				"label":    s.T("panel.command_palette.create", "label", resource.ModelLabel()),
				"url":      p.URL(resource.Slug() + "/create"),
				"icon":     navigationIcon(resource),
				"keywords": []string{resource.Slug()},
			})
		}
	}
	return web.JSON(Map{"create": create, "recent": recent})
}
