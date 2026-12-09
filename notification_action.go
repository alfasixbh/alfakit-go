package alfakit

import "slices"

// NotificationAction is a button in a notification: it opens a URL, marks the notification
// read or unread, closes the toast or dispatches a browser event.
// PHP: Notifications\Actions\Action.
type NotificationAction struct {
	name          string
	label         string
	url           string
	newTab        bool
	markAsRead    bool
	markAsUnread  bool
	close         bool
	color         string
	icon          string
	iconAfter     bool
	size          string
	variant       string
	dispatch      Map
	labelFromName bool
}

// NewNotificationAction returns a button by name (its label is the name as a headline).
func NewNotificationAction(name string) *NotificationAction {
	return &NotificationAction{name: name, labelFromName: true}
}

// NotificationActionFromAction is a button with an action's name, label, URL, color and icon.
func NotificationActionFromAction(action *Action) *NotificationAction {
	button := NewNotificationAction(action.Name()).Label(action.LabelText())
	button.url = action.StaticURL()
	button.newTab = action.OpensURLInNewTab()
	button.color = action.GetColor()
	button.icon = action.GetIcon()
	return button
}

// Label is the button's text.
func (a *NotificationAction) Label(label string) *NotificationAction {
	a.label, a.labelFromName = label, false
	return a
}

// URL opens a URL.
func (a *NotificationAction) URL(url string) *NotificationAction { a.url = url; return a }

// OpenURLInNewTab opens the URL in a new tab.
func (a *NotificationAction) OpenURLInNewTab() *NotificationAction { a.newTab = true; return a }

// MarkAsRead marks the notification read when clicked.
func (a *NotificationAction) MarkAsRead() *NotificationAction { a.markAsRead = true; return a }

// MarkAsUnread marks the notification unread when clicked.
func (a *NotificationAction) MarkAsUnread() *NotificationAction { a.markAsUnread = true; return a }

// Close closes the toast when clicked.
func (a *NotificationAction) Close() *NotificationAction { a.close = true; return a }

// Color is the button's color.
func (a *NotificationAction) Color(color string) *NotificationAction { a.color = color; return a }

// Icon is the button's icon.
func (a *NotificationAction) Icon(icon string) *NotificationAction { a.icon = icon; return a }

// IconPosition is "before" (default) or "after". PHP keeps it on the action but does not
// serialise it, so the renderers always show the icon first.
func (a *NotificationAction) IconPosition(position string) *NotificationAction {
	a.iconAfter = position == "after"
	return a
}

// Size is `xs`, `sm`, `md`, `lg` or `xl`.
func (a *NotificationAction) Size(size string) *NotificationAction { a.size = size; return a }

// Button shows the action as a button (default: a link).
func (a *NotificationAction) Button() *NotificationAction { a.variant = "button"; return a }

// Link shows the action as a link (default).
func (a *NotificationAction) Link() *NotificationAction { a.variant = "link"; return a }

// Dispatch dispatches a browser event with data when clicked.
func (a *NotificationAction) Dispatch(event string, data any) *NotificationAction {
	a.dispatch = Map{"event": event, "data": data}
	return a
}

// ToArray is the button as the renderers read it.
func (a *NotificationAction) ToArray() Map {
	label := a.label
	if a.labelFromName {
		label = headline(a.name)
	}
	variant := a.variant
	if variant == "" {
		variant = "link"
	}
	m := Map{"name": a.name, "label": label, "variant": variant}
	putString(m, "url", SanitizeURL(a.url))
	putBool(m, "openUrlInNewTab", a.newTab)
	putBool(m, "markAsRead", a.markAsRead)
	putBool(m, "markAsUnread", a.markAsUnread)
	putBool(m, "close", a.close)
	putString(m, "color", a.color)
	if a.icon != "" {
		m["icon"] = resolveIcon(a.icon)
	}
	putString(m, "size", a.size)
	if a.dispatch != nil {
		m["dispatch"] = a.dispatch
	}
	return m
}

// NotificationActionFromArray reads a button back from stored JSON; values of the wrong type
// are left out.
func NotificationActionFromArray(data map[string]any) *NotificationAction {
	text := func(key string) string { v, _ := data[key].(string); return v }
	flag := func(key string) bool {
		switch v := data[key].(type) {
		case bool:
			return v
		case float64:
			return v != 0
		}
		return false
	}
	name := text("name")
	if name == "" {
		name = "action"
	}
	a := NewNotificationAction(name)
	if label, ok := data["label"].(string); ok {
		a.Label(label)
	}
	a.url = text("url")
	a.newTab = flag("openUrlInNewTab")
	a.markAsRead = flag("markAsRead")
	a.markAsUnread = flag("markAsUnread")
	a.close = flag("close")
	a.color = text("color")
	a.icon = text("icon")
	if size := text("size"); slices.Contains([]string{"xs", "sm", "md", "lg", "xl"}, size) {
		a.size = size
	}
	if variant := text("variant"); slices.Contains([]string{"button", "link", "ghost", "outline", "icon-button", "badge"}, variant) {
		a.variant = variant
	}
	if dispatch, ok := data["dispatch"].(map[string]any); ok {
		a.dispatch = dispatch
	}
	return a
}
