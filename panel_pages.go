package alfakit

import (
	"net/http"
	"strings"

	"go.laravel.com/web"
)

// customPagePrefix marks a custom page's context token: `page:reports`.
const customPagePrefix = "page:"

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
	if actions := ActionSchemas(pageHeaderActions(page, s), NewActionContext(s)); len(actions) > 0 {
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

// locatePageAction finds a custom page's header action (`POST _alfakit/actions` with the
// page's token). Page actions have no owner and no records.
func (p *Panel) locatePageAction(r *web.Request, c PageContext, params actionParams) (*located, *web.Response) {
	page := p.FindPage(strings.TrimPrefix(c.Page, customPagePrefix))
	if page == nil {
		return nil, web.Abort(http.StatusNotFound)
	}
	s := p.Scope(p.visit(r))
	if !canAccessPage(page, s) {
		return nil, web.Abort(http.StatusForbidden)
	}
	if params.component != "" && params.component != "page" {
		return nil, unresolved(params.action, params.component)
	}
	found := &located{siblings: pageHeaderActions(page, s), context: NewActionContext(s)}
	return found.find(params)
}
