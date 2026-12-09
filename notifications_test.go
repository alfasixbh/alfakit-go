package alfakit

import (
	"strings"
	"testing"
)

// Notifications against the PHP fixtures (Notification.json, NotificationAction.json): the
// toast JSON, the stored data and the bell's JSON.

var notificationCases = map[string]func() *Notification{
	"default (title only)": func() *Notification { return NewNotification().Title("Saved") },
	"explicit id":          func() *Notification { return NewNotification().ID("n-1").Title("Saved") },
	"id()":                 func() *Notification { return NewNotification().ID("n-2").Title("Saved") },
	"body":                 func() *Notification { return NewNotification().Title("Saved").Body("Your <b>post</b> was saved") },
	"body Htmlable":        func() *Notification { return NewNotification().Title("Saved").BodyHTML("<b>bold</b>") },
	"success":              func() *Notification { return NewNotification().Title("ok").Success() },
	"warning":              func() *Notification { return NewNotification().Title("w").Warning() },
	"danger":               func() *Notification { return NewNotification().Title("d").Danger() },
	"info":                 func() *Notification { return NewNotification().Title("i").Info() },
	"status string":        func() *Notification { return NewNotification().Title("s").Status("primary") },
	"icon + iconColor":     func() *Notification { return NewNotification().Title("i").Icon("bell").IconColor("warning") },
	"icon alias heroicon":  func() *Notification { return NewNotification().Title("i").Icon("heroicon-o-bell") },
	"color":                func() *Notification { return NewNotification().Title("c").Color("danger") },
	"color enum":           func() *Notification { return NewNotification().Title("c").Color("info") },
	"duration ms":          func() *Notification { return NewNotification().Title("d").Duration(1500) },
	"seconds":              func() *Notification { return NewNotification().Title("d").Seconds(3) },
	"persistent":           func() *Notification { return NewNotification().Title("d").Persistent() },
	"view + data":          func() *Notification { return NewNotification().Title("v").View("custom-toast", Map{"a": 1}) },
	"date":                 func() *Notification { return NewNotification().Title("d").Date("2025-12-31T10:00:00+00:00") },
	"undo": func() *Notification {
		return NewNotification().Title("u").Undo(Map{"token": "t", "seconds": 8, "url": "/fx/_alfakit/actions/undo"})
	},
	"closures": func() *Notification {
		return NewNotification().Title("Closure title").Body("Closure body").Status("success").Duration(2000)
	},
	"actions": func() *Notification {
		return NewNotification().Title("With actions").Actions(
			NewNotificationAction("view").URL("/fx/posts/1"),
			NewNotificationAction("undo").Label("Undo").Color("danger").Button().MarkAsRead().Close(),
			NewNotificationAction("ext").URL("https://example.com").OpenURLInNewTab().Icon("external-link").Size("sm").Link().
				MarkAsUnread().Dispatch("post-updated", Map{"id": 1}),
		)
	},
	"tenant / forAllTenants": func() *Notification { return NewNotification().Title("t") },
	"combined": func() *Notification {
		return NewNotification().ID("combo").Title("Post published").Body("It is live").Success().Icon("send").
			IconColor("success").Color("success").Duration(10000).Actions(NewNotificationAction("open").URL("/fx/posts/1"))
	},
}

var notificationSkipped = map[string]string{
	"broadcast(): BroadcastNotification type + payload": "broadcasting is not ported",
}

// bellItem is the bell's JSON of a stored notification: read back from its data, with the
// row's id and time and `readAt`, as DatabaseNotifications builds it.
func bellItem(t *testing.T, stored Map) Map {
	n := NotificationFromArray(normal(t, stored).(map[string]any)).ID("row").Date("2026-01-01T12:00:00+00:00")
	item := n.ToArray()
	item["readAt"] = nil
	return item
}

func TestNotificationFixtures(t *testing.T) {
	cases := loadCases(t, "actions/Notification.json")
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if reason, skip := notificationSkipped[name]; skip {
				t.Skip(reason)
			}
			switch name {
			case "fromArray of a foreign (non-alfakit) database row sanitises body":
				got := NotificationFromArray(map[string]any{
					"title": "Foreign", "body": "<script>x</script><b>ok</b>",
					"actions": []any{map[string]any{"name": "go", "url": "javascript:alert(1)"}},
				}).ToArray()
				assertJSON(t, "toArray", normalised(t, got), normalised(t, c["toArray"]))
				return
			case "flash: send() inside an action -> session + next Inertia page":
				action := NewAction("go").Action(func(call *ActionCall) (ActionResult, error) {
					call.Notify(NewNotification().Title("One").Success())
					call.Notify(NewNotification().Title("Two").Body("second").Danger())
					return ActionResult{}, nil
				})
				notifications := &Notifications{}
				outcome, err := ExecuteAction([]*Action{action}, NewActionContext(fxScope()), RunRequest{}, RunEnv{Notifications: notifications})
				if err != nil {
					t.Fatal(err)
				}
				flash := Map{"alfakitNotifications": notifications.All(), "alfakitAction": outcome.ActionFlash(nil, "")}
				assertJSON(t, "flash", normalised(t, flash), normalised(t, c["nextPageFlash"]))
				return
			case "bell menu: unread vs read":
				unread := bellItem(t, NewNotification().Title("Unread").ToArray())
				read := bellItem(t, NewNotification().Title("Read").ToArray())
				read["readAt"] = "2026-01-01T12:00:00+00:00"
				assertJSON(t, "bell", normalised(t, []Map{unread, read}), normalised(t, c["bellMenu"]))
				return
			}
			build, ok := notificationCases[name]
			if !ok {
				t.Fatal("no Go counterpart and not skipped")
			}
			array := build().ToArray()
			assertJSON(t, "toArray", normalised(t, array), normalised(t, c["toArray"]))
			if id, _ := c["toArray"].(map[string]any)["id"].(string); id != "" && !strings.HasPrefix(id, "00000000") && id != array["id"] {
				t.Errorf("id: got %v, want %s", array["id"], id)
			}
			assertJSON(t, "stored data", normalised(t, array), normalised(t, c["storedRow"].(map[string]any)["data"]))
			if bell, ok := c["bellMenu"].([]any); ok && len(bell) > 0 {
				assertJSON(t, "bell", normalised(t, bellItem(t, array)), normalised(t, bell[0]))
			}
		})
	}
}

var notificationActionCases = map[string]func() map[string]*NotificationAction{
	"default": func() map[string]*NotificationAction {
		return map[string]*NotificationAction{"toArray": NewNotificationAction("view_post")}
	},
	"url + new tab": func() map[string]*NotificationAction {
		return map[string]*NotificationAction{"toArray": NewNotificationAction("v").URL("/fx/posts/1").OpenURLInNewTab()}
	},
	"openUrlInNewTab": func() map[string]*NotificationAction {
		return map[string]*NotificationAction{"toArray": NewNotificationAction("v").URL("/x").OpenURLInNewTab()}
	},
	"unsafe url": func() map[string]*NotificationAction {
		return map[string]*NotificationAction{"toArray": NewNotificationAction("v").URL("javascript:alert(1)")}
	},
	"markAsRead/markAsUnread/close": func() map[string]*NotificationAction {
		return map[string]*NotificationAction{"toArray": NewNotificationAction("v").MarkAsRead().MarkAsUnread().Close()}
	},
	"iconPosition": func() map[string]*NotificationAction {
		return map[string]*NotificationAction{"toArray": NewNotificationAction("v").Icon("eye").IconPosition("after")}
	},
	"button / link / size / color / icon": func() map[string]*NotificationAction {
		return map[string]*NotificationAction{
			"button": NewNotificationAction("a").Button().Size("lg").Color("primary").Icon("eye"),
			"link":   NewNotificationAction("b").Link(),
		}
	},
	"label + closures": func() map[string]*NotificationAction {
		return map[string]*NotificationAction{"toArray": NewNotificationAction("v").Label("Closure").URL("/fx")}
	},
	"dispatch": func() map[string]*NotificationAction {
		return map[string]*NotificationAction{"toArray": NewNotificationAction("v").Dispatch("refresh", Map{"x": 1})}
	},
	"fromAction": func() map[string]*NotificationAction {
		return map[string]*NotificationAction{"toArray": NotificationActionFromAction(NewAction("go").Label("Go").URL("/fx").Color("success").Icon("rocket"))}
	},
	"fromArray round trip": func() map[string]*NotificationAction {
		return map[string]*NotificationAction{"toArray": NotificationActionFromArray(map[string]any{
			"name": "x", "label": "X", "url": "/a", "openUrlInNewTab": true, "markAsRead": true, "size": "sm",
			"variant": "button", "dispatch": map[string]any{"event": "e", "data": []any{}},
		})}
	},
}

func TestNotificationActionFixtures(t *testing.T) {
	for name, c := range loadCases(t, "actions/NotificationAction.json") {
		t.Run(name, func(t *testing.T) {
			build, ok := notificationActionCases[name]
			if !ok {
				t.Fatal("no Go counterpart")
			}
			for key, action := range build() {
				assertJSON(t, key, action.ToArray(), c[key])
			}
		})
	}
}

// TestSanitizeHTML: foreign HTML in a database notification goes through Html::sanitize()
// (SanitizeHTML, the layout area's port of it).
func TestNotificationBodiesAreSanitized(t *testing.T) {
	for in, want := range map[string]string{
		"<script>x</script><b>ok</b>":              "<b>ok</b>",
		"<svg/onload=alert(1)>hi":                  "",
		"<img src=x onerror=alert(1)>":             `<img src="x" />`,
		"<b/onclick=alert(1)>x</b>":                "<b>x</b>",
		`<a href="javascript:alert(1)">x</a>`:      `<a rel="noopener noreferrer nofollow">x</a>`,
		`<a href='/posts?a=1&b=2' onclick=x>x</a>`: `<a href="/posts?a&#61;1&amp;b&#61;2" rel="noopener noreferrer nofollow">x</a>`,
		`<a href="java&#115;cript:alert(1)">x</a>`: `<a rel="noopener noreferrer nofollow">x</a>`,
		"İİİ<script>alert(1)</script>ok":           "İİİok",
		"<SCRIPT>x</SCRIPT>ß":                      "ß",
	} {
		if got := SanitizeHTML(in); got != want {
			t.Errorf("SanitizeHTML(%q) = %q, want %q", in, got, want)
		}
	}
	n := NotificationFromArray(map[string]any{"title": "x", "body": "<script>x</script><b>ok</b>"})
	if n.body != "<b>ok</b>" {
		t.Errorf("stored body: %q", n.body)
	}
}

// TestSanitizeURL: only safe schemes survive, however they are disguised.
func TestSafeURL(t *testing.T) {
	for in, want := range map[string]string{
		"javascript:alert(1)":         "",
		"/fx/posts":                   "/fx/posts",
		"https://example.com":         "https://example.com",
		" java\tscript:x":             "",
		"java&#115;cript:alert(1)":    "",
		"javascript&#x3A;alert(1)":    "",
		"javascript&#0000058alert(1)": "",
		"javascript&colon;alert(1)":   "",
		"mailto:a@example.com":        "mailto:a@example.com",
		"data:text/html,x":            "",
	} {
		if got := safeURL(in); got != want {
			t.Errorf("safeURL(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestParseQuery reads PHP's bracket syntax as the renderers write it.
func TestParseQuery(t *testing.T) {
	got := parseQuery("token=a%2Bb&action=go&records%5B0%5D=1&records%5B1%5D=2&arguments[step]=2&bulk=1")
	assertJSON(t, "query", got, map[string]any{
		"token": "a+b", "action": "go", "records": []any{"1", "2"}, "arguments": map[string]any{"step": "2"}, "bulk": "1",
	})
}

// A notification id that isn't a UUID is not found on every database (PostgreSQL's uuid
// column would refuse to compare it).
func TestNotificationIDsAreUUIDs(t *testing.T) {
	for id, want := range map[string]bool{
		"0f8fad5b-d9cb-469f-a165-70867728950e": true,
		"0F8FAD5B-D9CB-469F-A165-70867728950E": true,
		"missing":                              false,
		"0f8fad5b-d9cb-469f-a165-70867728950":  false,
		"0f8fad5bxd9cb-469f-a165-70867728950e": false,
		"0f8fad5b-d9cb-469f-a165-70867728950g": false,
	} {
		if isUUID(id) != want {
			t.Errorf("isUUID(%q) = %v", id, !want)
		}
	}
}
