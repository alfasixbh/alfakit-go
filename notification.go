package alfakit

import (
	"maps"
	"strconv"
	"sync"

	"go.laravel.com/inertia"
	"go.laravel.com/str"
	"go.laravel.com/web"
)

// NotificationsFlashKey is the flash key the renderers read toasts from (PHP
// `Notification::FLASH_KEY`).
const NotificationsFlashKey = "alfakitNotifications"

// defaultDuration is how long a toast stays, in milliseconds.
const defaultDuration = 6000

// Notification is a toast now (flashed to the next page), or a row in the user's bell later
// (SendToDatabase). PHP: Notifications\Notification.
//
//	call.Notify(alfakit.NewNotification().Title("Saved").Success())
type Notification struct {
	id         string
	title      string
	body       string
	status     string
	icon       string
	iconColor  string
	color      string
	duration   any // milliseconds (int), "persistent", or nil
	actions    []*NotificationAction
	view       string
	viewData   Map
	date       string
	undo       Map
	durationOK bool
}

// NewNotification returns a notification with a fresh UUID, shown for six seconds.
func NewNotification() *Notification {
	return &Notification{id: str.UUID(), duration: defaultDuration, durationOK: true}
}

// ID sets the notification's id (PHP `Notification::make('n-1')`).
func (n *Notification) ID(id string) *Notification { n.id = id; return n }

// GetID is the notification's id.
func (n *Notification) GetID() string { return n.id }

// Title is the toast's heading.
func (n *Notification) Title(title string) *Notification { n.title = title; return n }

// GetTitle is the title.
func (n *Notification) GetTitle() string { return n.title }

// Body is plain text under the title (escaped before it is shown as HTML).
func (n *Notification) Body(body string) *Notification { n.body = EscapeHTML(body); return n }

// BodyHTML is trusted HTML under the title, shown as is.
func (n *Notification) BodyHTML(html string) *Notification { n.body = html; return n }

// Status is `success`, `warning`, `danger`, `info` or another word the renderer styles.
func (n *Notification) Status(status string) *Notification { n.status = status; return n }

// GetStatus is the status.
func (n *Notification) GetStatus() string { return n.status }

// Icon is a Lucide icon name (or alias).
func (n *Notification) Icon(icon string) *Notification { n.icon = icon; return n }

// IconColor is the icon's color (default: the status).
func (n *Notification) IconColor(color string) *Notification { n.iconColor = color; return n }

// Color tints the toast.
func (n *Notification) Color(color string) *Notification { n.color = color; return n }

// Success is green, with a check icon.
func (n *Notification) Success() *Notification {
	return n.Status("success").Icon("alfakit::notifications.success")
}

// Warning is amber, with a warning icon.
func (n *Notification) Warning() *Notification {
	return n.Status("warning").Icon("alfakit::notifications.warning")
}

// Danger is red, with a cross icon.
func (n *Notification) Danger() *Notification {
	return n.Status("danger").Icon("alfakit::notifications.danger")
}

// Info is blue, with an info icon.
func (n *Notification) Info() *Notification {
	return n.Status("info").Icon("alfakit::notifications.info")
}

// Duration is how long the toast stays, in milliseconds.
func (n *Notification) Duration(milliseconds int) *Notification {
	n.duration, n.durationOK = milliseconds, true
	return n
}

// Seconds is how long the toast stays, in seconds.
func (n *Notification) Seconds(seconds int) *Notification { return n.Duration(seconds * 1000) }

// Persistent keeps the toast until the user closes it.
func (n *Notification) Persistent() *Notification {
	n.duration, n.durationOK = "persistent", true
	return n
}

// Actions are buttons under the text.
func (n *Notification) Actions(actions ...*NotificationAction) *Notification {
	n.actions = actions
	return n
}

// View renders the toast with a frontend component (registered with
// `createAlfakit({ components })`), with data.
func (n *Notification) View(component string, data Map) *Notification {
	n.view, n.viewData = component, data
	return n
}

// Date is when it happened, ISO 8601 (database notifications get their row's time).
func (n *Notification) Date(date string) *Notification { n.date = date; return n }

// Undo is the toast's "Undo" button: `{token, seconds, url}`.
func (n *Notification) Undo(undo Map) *Notification { n.undo = undo; return n }

// ToArray is the notification as the renderers read it (PHP `Notification::toArray()`).
func (n *Notification) ToArray() Map {
	m := Map{"id": n.id, "format": "alfakit"}
	putString(m, "title", n.title)
	putString(m, "body", n.body)
	putString(m, "status", n.status)
	if n.icon != "" {
		m["icon"] = ResolveIcon(n.icon)
	}
	if n.iconColor != "" {
		m["iconColor"] = n.iconColor
	} else {
		putString(m, "iconColor", n.status)
	}
	putString(m, "color", n.color)
	if n.durationOK && n.duration != nil {
		m["duration"] = n.duration
	}
	if len(n.actions) > 0 {
		actions := make([]Map, len(n.actions))
		for i, action := range n.actions {
			actions[i] = action.ToArray()
		}
		m["actions"] = actions
	}
	putString(m, "view", n.view)
	if len(n.viewData) > 0 {
		m["viewData"] = n.viewData
	}
	putString(m, "date", n.date)
	if n.undo != nil {
		m["undo"] = n.undo
	}
	return m
}

// NotificationFromArray reads a notification back from stored JSON (a database row's
// `data`). Values of the wrong type are left out; bodies another package stored are
// sanitised, since they may hold raw user text.
func NotificationFromArray(data map[string]any) *Notification {
	text := func(key string) string {
		switch v := data[key].(type) {
		case string:
			return v
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64)
		case int, int64:
			text, _ := textOf(v)
			return text
		case bool:
			if v {
				return "1"
			}
		}
		return ""
	}
	n := NewNotification()
	if id := text("id"); id != "" {
		n.id = id
	}
	n.title = text("title")
	if body, ok := data["body"].(string); ok {
		if data["format"] == "alfakit" {
			n.body = body
		} else {
			n.body = SanitizeHTML(body)
		}
	}
	n.status = text("status")
	n.icon = text("icon")
	n.iconColor = text("iconColor")
	n.color = text("color")
	switch v := data["duration"].(type) {
	case float64:
		n.duration = int(v)
	case int:
		n.duration = v
	case string:
		if v == "persistent" {
			n.duration = v
		} else {
			n.durationOK = false
		}
	default:
		n.durationOK = false
	}
	n.date, _ = data["date"].(string)
	n.view = text("view")
	if viewData, ok := data["viewData"].(map[string]any); ok {
		n.viewData = maps.Clone(viewData)
	}
	if actions, ok := data["actions"].([]any); ok {
		for _, action := range actions {
			if action, ok := action.(map[string]any); ok {
				n.actions = append(n.actions, NotificationActionFromArray(action))
			}
		}
	}
	return n
}

// Notifications are the toasts one request sends, in order. Handlers and hooks running for
// one action share it.
type Notifications struct {
	mu   sync.Mutex
	sent []Map
}

// Send adds a toast.
func (ns *Notifications) Send(n *Notification) {
	ns.mu.Lock()
	defer ns.mu.Unlock()
	ns.sent = append(ns.sent, n.ToArray())
}

// Count is how many were sent so far.
func (ns *Notifications) Count() int {
	ns.mu.Lock()
	defer ns.mu.Unlock()
	return len(ns.sent)
}

// All are the toasts sent, as the renderers read them.
func (ns *Notifications) All() []Map {
	ns.mu.Lock()
	defer ns.mu.Unlock()
	return append([]Map{}, ns.sent...)
}

// Take returns the toasts sent and forgets them.
func (ns *Notifications) Take() []Map {
	ns.mu.Lock()
	defer ns.mu.Unlock()
	sent := ns.sent
	ns.sent = nil
	if sent == nil {
		return []Map{}
	}
	return sent
}

// Flash flashes the toasts to the next Inertia page (`alfakitNotifications`).
func (ns *Notifications) Flash(r *web.Request) {
	if sent := ns.Take(); len(sent) > 0 {
		inertia.Flash(r, NotificationsFlashKey, sent)
	}
}

// FlashNotifications shows toasts on the next page the browser visits (PHP
// `Notification::send()` outside an action).
func FlashNotifications(r *web.Request, notifications ...*Notification) {
	var ns Notifications
	for _, n := range notifications {
		ns.Send(n)
	}
	ns.Flash(r)
}
