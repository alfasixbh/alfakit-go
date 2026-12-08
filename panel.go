package alfakit

import (
	"slices"
	"strings"

	"go.laravel.com/web"
)

// HasPanelUser is what a panel shows of a user: implement it on the application's user
// model (on the pointer).
type HasPanelUser interface {
	PanelUser() PanelUser
}

// Panel is an admin panel: its path, brand and resources. An application may have several
// (`/admin`, `/team`); each registers its own routes with [Panel.Routes], with its own
// Inertia middleware (root view and shared props).
type Panel struct {
	id        string
	path      string
	brand     string
	rootView  string
	loginURL  string
	errorPage string
	resources []Resource
	board     *Dashboard
	user      func(r *web.Request) (PanelUser, bool)
}

// NewPanel returns a panel for the application's user model U, which *U implements
// [HasPanelUser]: `alfakit.NewPanel[models.User]("admin")`. The panel reads the signed-in
// user with `r.User[U]()`, so the web middleware must authenticate U (`auth.Session[U]`).
func NewPanel[U any, P interface {
	*U
	HasPanelUser
}](id string) *Panel {
	return &Panel{
		id:       id,
		path:     id,
		brand:    "AlfaKit",
		rootView: "app",
		user: func(r *web.Request) (PanelUser, bool) {
			user := r.User[U]()
			if user == nil {
				return PanelUser{}, false
			}
			return P(user).PanelUser(), true
		},
	}
}

// Path sets the URL prefix (default: the id): "admin" serves /admin.
func (p *Panel) Path(path string) *Panel { p.path = strings.Trim(path, "/"); return p }

// Brand is the name in the sidebar.
func (p *Panel) Brand(brand string) *Panel { p.brand = brand; return p }

// Resource adds resources.
func (p *Panel) Resource(resources ...Resource) *Panel {
	p.resources = append(p.resources, resources...)
	return p
}

// Dashboard is the page of widgets at the panel's root (`/admin`); without one the root
// opens the first resource.
func (p *Panel) Dashboard(dashboard *Dashboard) *Panel { p.board = dashboard; return p }

// Widgets are the dashboard's widgets (on a default dashboard when none is set).
func (p *Panel) Widgets(widgets ...Widget) *Panel {
	if p.board == nil {
		p.board = NewDashboard()
	}
	p.board.Widgets(widgets...)
	return p
}

// RootView is the template the panel's pages render in on a first visit (default "app"):
// it must load the frontend entry that calls `createAlfakit()`.
func (p *Panel) RootView(view string) *Panel { p.rootView = view; return p }

// LoginURL is where guests sign in (default: the panel's `/login`).
func (p *Panel) LoginURL(url string) *Panel { p.loginURL = url; return p }

// ErrorPage is the Inertia component that renders the panel's error responses (403, 404),
// such as the application's "Error" page; "" uses the application's error handler.
func (p *Panel) ErrorPage(component string) *Panel { p.errorPage = component; return p }

// ID is the panel's id.
func (p *Panel) ID() string { return p.id }

// Resources are the panel's resources.
func (p *Panel) Resources() []Resource { return p.resources }

// FindResource is a resource by slug, or nil.
func (p *Panel) FindResource(slug string) Resource {
	for _, resource := range p.resources {
		if resource.Slug() == slug {
			return resource
		}
	}
	return nil
}

// URL is a path in the panel: `URL("posts")` → "/admin/posts".
func (p *Panel) URL(path string) string {
	path = strings.TrimLeft(path, "/")
	if path == "" {
		return "/" + p.path
	}
	return "/" + p.path + "/" + path
}

func (p *Panel) login() string {
	if p.loginURL != "" {
		return p.loginURL
	}
	return p.URL("login")
}

// shared is the `alfakit` prop: the panel as the renderers read it (`PanelSchema`).
func (p *Panel) shared(r *web.Request, user PanelUser) Map {
	current := r.URL.RequestURI()
	path := r.URL.Path

	type group struct {
		label string
		items []Map
	}
	var groups []*group
	if p.board != nil {
		url := p.URL("")
		item := Map{"label": p.board.title, "icon": p.board.navigationIcon, "url": url, "active": path == url}
		groups = append(groups, &group{items: []Map{item}})
	}
	// Nested resources are reached through their parent's records.
	resources := slices.DeleteFunc(slices.Clone(p.resources), isNested)
	slices.SortStableFunc(resources, func(a, b Resource) int { return navigationSort(a) - navigationSort(b) })
	for _, resource := range resources {
		url := p.URL(resource.Slug())
		item := Map{
			"label":  upperFirst(PluralModelLabelOf(resource)),
			"icon":   navigationIcon(resource),
			"url":    url,
			"active": path == url || strings.HasPrefix(path, url+"/"),
		}
		label := navigationGroup(resource)
		index := slices.IndexFunc(groups, func(g *group) bool { return g.label == label })
		if index < 0 {
			groups = append(groups, &group{label: label})
			index = len(groups) - 1
		}
		groups[index].items = append(groups[index].items, item)
	}
	navigation := []Map{}
	for _, g := range groups {
		entry := Map{"collapsible": true, "items": g.items}
		putString(entry, "label", g.label)
		navigation = append(navigation, entry)
	}

	var avatar any
	if user.Avatar != "" {
		avatar = user.Avatar
	}
	csrf := ""
	if r.HasSession() {
		csrf = r.Session().Token()
	}

	return Map{
		"id":             p.id,
		"schemaContract": "1.0",
		"path":           p.path,
		"url":            current,
		"brandName":      p.brand,
		"theme": Map{
			"name": "alfakit", "attribute": "alfakit", "sidebar": "inset", "density": "comfortable", "radius": "0.625rem",
			"design": Map{"layout": "sidebar", "nav": "soft", "header": "plain", "surfaces": "bordered", "inputs": "outline", "buttons": "rounded", "tables": "lined", "mobile": "drawer"},
		},
		"darkMode":                    Map{"enabled": true, "forced": false},
		"sidebarCollapsibleOnDesktop": true,
		"breadcrumbs":                 true,
		"navigation":                  navigation,
		"user":                        Map{"id": user.Key, "name": user.Name, "email": user.Email, "avatar": avatar},
		"userMenu":                    Map{"items": []any{}, "logoutUrl": p.URL("logout")},
		"endpoints": Map{
			"action": p.URL("_alfakit/actions"),
			"modal":  p.URL("_alfakit/actions/modal"),
			"logout": p.URL("logout"),
			// Not served yet. @alfakit/react before 0.2.13 re-renders forever when these are
			// missing; the bell stays hidden without `databaseNotifications`, so nothing calls them.
			"notifications":           p.URL("_alfakit/notifications"),
			"notificationsReadAll":    p.URL("_alfakit/notifications/read-all"),
			"notificationsDestroyAll": p.URL("_alfakit/notifications"),
		},
		"auth":     Map{"login": p.login(), "register": nil, "passwordReset": nil},
		"flashKey": "alfakitNotifications",
		"localization": Map{
			"code": "en", "tag": "en", "label": "English", "direction": "ltr", "fallbackLocale": "en",
			"firstDayOfWeek": 0, "currency": "USD", "timezone": "UTC", "switcher": false,
			"switcherPosition": "user-menu", "locales": []any{},
		},
		"csrf": csrf,
		// Every renderer string has an English default in the client.
		"translations": Map{},
	}
}
