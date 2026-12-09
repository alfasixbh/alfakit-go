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
	user      func(r *web.Request) (PanelUser, bool)

	// databaseNotifications turns the bell on; pollingInterval refreshes it ("" never).
	databaseNotifications bool
	pollingInterval       string
	notifiableType        string
}

// NewPanel returns a panel for the application's user model U, which *U implements
// [HasPanelUser]: `alfakit.NewPanel[models.User]("admin")`. The panel reads the signed-in
// user with `r.User[U]()`, so the web middleware must authenticate U (`auth.Session[U]`).
func NewPanel[U any, P interface {
	*U
	HasPanelUser
}](id string) *Panel {
	notifiableType := DefaultNotifiableType
	if typed, ok := any(P(new(U))).(NotifiableTyped); ok {
		notifiableType = typed.NotifiableType()
	}
	return &Panel{
		id:             id,
		path:           id,
		brand:          "AlfaKit",
		rootView:       "app",
		notifiableType: notifiableType,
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

// RootView is the template the panel's pages render in on a first visit (default "app"):
// it must load the frontend entry that calls `createAlfakit()`.
func (p *Panel) RootView(view string) *Panel { p.rootView = view; return p }

// LoginURL is where guests sign in (default: the panel's `/login`).
func (p *Panel) LoginURL(url string) *Panel { p.loginURL = url; return p }

// ErrorPage is the Inertia component that renders the panel's error responses (403, 404),
// such as the application's "Error" page; "" uses the application's error handler.
func (p *Panel) ErrorPage(component string) *Panel { p.errorPage = component; return p }

// DatabaseNotifications shows the bell with the user's database notifications, refreshed
// every 30 seconds (create the table with CreateNotificationsTable; send with
// Notification.SendToDatabase).
func (p *Panel) DatabaseNotifications() *Panel {
	p.databaseNotifications, p.pollingInterval = true, "30s"
	return p
}

// DatabaseNotificationsPolling sets how often the bell refreshes (`30s`, `2m`; "" never).
func (p *Panel) DatabaseNotificationsPolling(interval string) *Panel {
	p.databaseNotifications, p.pollingInterval = true, interval
	return p
}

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
func (p *Panel) shared(r *web.Request, user PanelUser) (Map, error) {
	current := r.URL.RequestURI()
	path := r.URL.Path

	type group struct {
		label string
		items []Map
	}
	var groups []*group
	resources := slices.Clone(p.resources)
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

	var bell any
	if p.databaseNotifications {
		unread, err := UnreadNotificationsCount(r, Notifiable{Type: p.notifiableType, Key: user.Key})
		if err != nil {
			return nil, err
		}
		var interval any
		if p.pollingInterval != "" {
			interval = p.pollingInterval
		}
		bell = Map{"pollingInterval": interval, "unreadCount": unread}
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
			"action":                  p.URL("_alfakit/actions"),
			"modal":                   p.URL("_alfakit/actions/modal"),
			"logout":                  p.URL("logout"),
			"notifications":           p.URL("_alfakit/notifications"),
			"notificationsReadAll":    p.URL("_alfakit/notifications/read-all"),
			"notificationsDestroyAll": p.URL("_alfakit/notifications"),
		},
		"databaseNotifications": bell,
		"auth":                  Map{"login": p.login(), "register": nil, "passwordReset": nil},
		"flashKey":              "alfakitNotifications",
		"localization": Map{
			"code": "en", "tag": "en", "label": "English", "direction": "ltr", "fallbackLocale": "en",
			"firstDayOfWeek": 0, "currency": "USD", "timezone": "UTC", "switcher": false,
			"switcherPosition": "user-menu", "locales": []any{},
		},
		"csrf": csrf,
		// Every renderer string has an English default in the client.
		"translations": Map{},
	}, nil
}
