package alfakit

import (
	"context"
	"net/http"
	"strings"

	"go.laravel.com/web"
)

// customPagePrefix marks a custom page's context token: `page:reports`.
const customPagePrefix = "page:"

// dashboardPage is `GET /{panel}`: the dashboard, or the first resource without one.
func (p *Panel) dashboardPage(r *web.Request) *web.Response {
	d := p.dashboard
	if d == nil {
		if len(p.resources) == 0 {
			return web.Abort(http.StatusNotFound)
		}
		return web.Redirect(p.URL(p.resources[0].Slug()))
	}
	v := p.visit(r)
	s := p.Scope(v)
	content := []Map{}
	if d.content != nil {
		blocks, err := d.content(s)
		if err != nil {
			return web.Fail(err)
		}
		content = list(blocks)
	}
	token, err := PageContext{Panel: p.id, Page: pageDashboard, User: userKey(v)}.Seal(r)
	if err != nil {
		return web.Fail(err)
	}
	title := d.titleFor(s)
	return p.render(s, Map{"class": pageDashboard, "layout": "app", "title": title, "heading": title, "content": content, "token": token})
}

// customPage is `GET /{panel}/{slug}` of a custom page.
func (p *Panel) customPage(r *web.Request, page Page) *web.Response {
	v := p.visit(r)
	s := p.Scope(v)
	if !canAccessPage(page, s) {
		return web.Abort(http.StatusForbidden)
	}
	title := page.Title(s)
	m := Map{"class": page.Slug(), "layout": pageLayout(page), "title": title, "heading": pageHeading(page, s, title)}
	if subheaded, ok := page.(PageSubheaded); ok {
		putString(m, "subheading", subheaded.Subheading(s))
	}
	if widthed, ok := page.(PageWidthed); ok {
		putString(m, "maxContentWidth", widthed.MaxContentWidth())
	}
	actions := []Map{}
	for _, action := range pageHeaderActions(page, s) {
		if action.IsVisible(nil, s) {
			actions = append(actions, action.ToSchema(nil, s))
		}
	}
	if len(actions) > 0 {
		m["headerActions"] = actions
	}
	content, err := page.Content(s)
	if err != nil {
		return web.Fail(err)
	}
	m["content"] = list(content)
	token, err := PageContext{Panel: p.id, Page: customPagePrefix + page.Slug(), User: userKey(v)}.Seal(r)
	if err != nil {
		return web.Fail(err)
	}
	m["token"] = token
	return p.render(s, m)
}

// pageAction runs a custom page's header action (`POST _alfakit/actions` with the page's
// token).
func (p *Panel) pageAction(r *web.Request, c PageContext, name string, data map[string]any) *web.Response {
	page := p.FindPage(strings.TrimPrefix(c.Page, customPagePrefix))
	if page == nil {
		return web.Abort(http.StatusNotFound)
	}
	s := p.Scope(p.visit(r))
	if !canAccessPage(page, s) {
		return web.Abort(http.StatusForbidden)
	}
	var action *Action
	for _, candidate := range pageHeaderActions(page, s) {
		if candidate.Name() == name {
			action = candidate
		}
	}
	switch {
	case action == nil || action.Handler() == nil:
		return web.Abort(http.StatusNotFound)
	case !action.IsVisible(nil, s):
		return web.Abort(http.StatusForbidden)
	}
	result, err := action.Handler()(&ActionCall{Scope: s, Data: data, Source: noRecords{}, Request: r})
	if err != nil {
		return web.Fail(err)
	}
	notify(r, name, result.Notification)
	if result.Redirect != "" {
		return web.Redirect(result.Redirect)
	}
	return web.Back()
}

// noRecords is the data source of a page's actions: pages have no records of their own.
type noRecords struct{}

func (noRecords) List(_ context.Context, _ ListQuery) ([]*Record, error)     { return nil, nil }
func (noRecords) Count(_ context.Context, _ ListQuery) (int, error)          { return 0, nil }
func (noRecords) Find(_ context.Context, _ any, _ []string) (*Record, error) { return nil, nil }
func (noRecords) Create(_ context.Context, _ map[string]any) (any, error) {
	return nil, ErrNotSupported
}
func (noRecords) Update(_ context.Context, _ any, _ map[string]any) error { return ErrNotSupported }
func (noRecords) Delete(_ context.Context, _ any) error                   { return ErrNotSupported }
