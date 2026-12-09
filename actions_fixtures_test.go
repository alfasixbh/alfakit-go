package alfakit

import "testing"

var noop ActionHandler = func(*ActionCall) (ActionResult, error) { return ActionResult{}, nil }

// actionCases build each case's action; record cases run on the fixtures' post 2, "World".
var actionCases = map[string]map[string]func() *Action{
	"Action.json": {
		"default":                  func() *Action { return NewAction("go") },
		"with handler (hasAction)": func() *Action { return NewAction("go").Action(noop) },
		"label":                    func() *Action { return NewAction("go").Label("Go now") },
		"color danger":             func() *Action { return NewAction("go").Color("danger") },
		"color custom hex":         func() *Action { return NewAction("go").Color("#ff0000") },
		"button":                   func() *Action { return NewAction("go").Button() },
		"keyBindings":              func() *Action { return NewAction("go").KeyBindings("mod+g", "shift+g") },
		"url":                      func() *Action { return NewAction("go").URL("https://example.com/docs") },
		"requiresConfirmation (modal)": func() *Action {
			return NewAction("go").RequiresConfirmation().Action(noop)
		},
		"confirmation with color and icon": func() *Action {
			return NewAction("go").RequiresConfirmation().Color("danger").Icon("trash-2").Action(noop)
		},
		"modalHeading/Description/Icon/IconColor": func() *Action {
			return NewAction("go").Modal(Modal{Heading: "Really?", Description: "This cannot be undone.", Icon: "alert-triangle", IconColor: "warning"}).Action(noop)
		},
		"submit/cancel labels": func() *Action {
			return NewAction("go").Modal(Modal{SubmitLabel: "Yes, do it", CancelLabel: "No"}).Action(noop)
		},
		"record action (table row) with record key": func() *Action {
			return NewAction("go").RequiresConfirmation().Action(noop)
		},
	},
	"DeleteAction.json": {
		"table row": NewDeleteAction,
	},
	"EditAction.json": {
		"table row: link to edit page": func() *Action {
			return NewEditAction(func(r *Record) string { return "http://localhost/fx/posts/" + r.KeyString() + "/edit" })
		},
	},
	"ViewAction.json": {
		"table row: link to view page": func() *Action {
			return NewViewAction(func(r *Record) string { return "http://localhost/fx/posts/" + r.KeyString() })
		},
	},
	"CreateAction.json": {
		"list page header: link to create page": func() *Action {
			return NewCreateAction("post", "http://localhost/fx/posts/create")
		},
	},
}

// TestActionFixtures compares actions and their confirmation modals with the PHP package.
func TestActionFixtures(t *testing.T) {
	world := NewRecord(int64(2), map[string]any{"id": int64(2), "title": "World"})
	for file, cases := range actionCases {
		fixture := loadCases(t, "actions/"+file)
		for name, build := range cases {
			t.Run(file+"/"+name, func(t *testing.T) {
				c := caseOf(t, fixture, name)
				want, _ := c["schema"].(map[string]any)
				var record *Record
				if _, ok := want["record"]; ok {
					record = world
				}
				action := build()
				scope := NewScope("admin", PanelUser{})
				assertJSON(t, "schema", action.ToSchema(record, scope), want)
				if modal, ok := c["modal"].(map[string]any); ok {
					assertJSON(t, "modal", action.ModalSchema(record, record.Text("title")), modal["body"])
				}
			})
		}
	}
}
