package alfakit

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// The cases of the action fixtures, each built with the Go API (or skipped with a reason).

func noopHandler(*ActionCall) (ActionResult, error) { return ActionResult{}, nil }

func goAction() *Action { return NewAction("go").Action(noopHandler) }

func nameForm() []Component { return []Component{NewTextInput("name")} }

func recordTitle(c *ActionContext) string {
	if c.Record == nil {
		return ""
	}
	return c.Record.Text("title")
}

var actionCases = map[string]actionBuilder{
	"default":                      one(NewAction("go")),
	"with handler (hasAction)":     one(goAction()),
	"label":                        one(NewAction("go").Label("Go now")),
	"label closure":                one(NewAction("go").LabelUsing(func(*ActionContext) string { return "Computed " + strings.ToUpper("x") })),
	"hiddenLabel":                  one(NewAction("go").Icon("rocket").HiddenLabel()),
	"labeledFrom":                  one(NewAction("go").Icon("rocket").LabeledFrom("md")),
	"icon + iconPosition after":    one(NewAction("go").Icon("rocket").IconPosition("after")),
	"icon enum-ish heroicon alias": one(NewAction("go").Icon("heroicon-o-pencil")),
	"color danger":                 one(NewAction("go").Color("danger")),
	"color enum":                   one(NewAction("go").Color("success")),
	"color custom hex":             one(NewAction("go").Color("#ff0000")),
	"button":                       one(NewAction("go").Button()),
	"link":                         one(NewAction("go").Link()),
	"ghost":                        one(NewAction("go").Ghost()),
	"iconButton":                   one(NewAction("go").Icon("rocket").IconButton()),
	"variant outline enum":         one(NewAction("go").Variant("outline")),
	"outlined":                     one(NewAction("go").Button().Outlined()),
	"size sm":                      one(NewAction("go").Size("sm")),
	"size xl":                      one(NewAction("go").Size("xl")),
	"badge":                        one(NewAction("go").Badge(5)),
	"badge trigger (no value)":     one(NewAction("go").BadgeTrigger()),
	"badge + badgeColor closure": one(NewAction("go").Badge(12).BadgeColorUsing(func(badge any) string {
		if n, _ := badge.(int); n > 10 {
			return "danger"
		}
		return "gray"
	})),
	"tooltip":                            one(NewAction("go").Tooltip("Does the thing")),
	"keyBindings":                        one(NewAction("go").KeyBindings("mod+g", "shift+g")),
	"extraAttributes":                    one(NewAction("go").ExtraAttributes(Map{"class": "x", "data-test": "go"})),
	"extraAttributes merge":              one(NewAction("go").ExtraAttributes(Map{"class": "a"}).ExtraAttributes(Map{"data-x": "1"})),
	"sort order of two actions":          items(NewAction("b").Sort(2), NewAction("a").Sort(1)),
	"hidden":                             items(NewAction("go").Hidden(), NewAction("other")),
	"visible false":                      items(NewAction("go").VisibleWhen(func(*ActionContext) bool { return false }), NewAction("other")),
	"visible closure":                    one(NewAction("go").VisibleWhen(func(c *ActionContext) bool { return keyString(c.Scope.User.Key) == "1" })),
	"disabled":                           one(NewAction("go").Disabled()),
	"disabled closure":                   one(goAction().DisabledWhen(func(*ActionContext) bool { return true })),
	"url":                                one(NewAction("go").URL("https://example.com/docs")),
	"url new tab":                        one(NewAction("go").URL("https://example.com").OpenURLInNewTab()),
	"openUrlInNewTab":                    one(NewAction("go").URL("/fx/posts").OpenURLInNewTab()),
	"url closure":                        one(NewAction("go").URLUsing(func(*ActionContext) string { return "http://localhost/fx/posts" })),
	"postToUrl":                          one(NewAction("go").URL("/fx/posts").PostToURL()),
	"download":                           one(NewAction("go").URL("/files/report.csv").Download()),
	"url javascript: is sanitised?":      one(NewAction("go").URL("javascript:alert(1)")),
	"requiresConfirmation (modal)":       one(goAction().RequiresConfirmation()),
	"requiresConfirmation closure false": one(goAction().RequiresConfirmationWhen(func(*ActionContext) bool { return false })),
	"confirmation with color and icon":   one(goAction().RequiresConfirmation().Color("danger").Icon("trash-2")),
	"modalHeading/Description/Icon/IconColor": one(goAction().Modal(Modal{
		Heading: "Really?", Description: "This cannot be undone.", Icon: "alert-triangle", IconColor: "warning",
	})),
	"modalWidth enum":                 one(goAction().Form(nameForm()...).ModalWidth("5xl")),
	"modalWidth string":               one(goAction().RequiresConfirmation().ModalWidth("sm")),
	"slideOver":                       one(goAction().Form(nameForm()...).SlideOver()),
	"slideOver start":                 one(goAction().Form(nameForm()...).SlideOver().SlideOverPosition("start")),
	"modalAlignment center":           one(goAction().RequiresConfirmation().ModalAlignment("center")),
	"modalFooterActionsAlignment end": one(goAction().RequiresConfirmation().ModalFooterActionsAlignment("end")),
	"sticky header/footer":            one(goAction().Form(nameForm()...).StickyModalHeader().StickyModalFooter()),
	"modalClickThrough":               one(goAction().RequiresConfirmation().ModalClickThrough()),
	"window/overlay attributes": one(goAction().RequiresConfirmation().
		ExtraModalWindowAttributes(Map{"class": "w"}).ExtraModalOverlayAttributes(Map{"class": "o"})),
	"modalAutofocus false, closeModalByClickingAway false, closeModalByEscaping false, modalCloseButton false": one(goAction().
		RequiresConfirmation().ModalAutofocus(false).CloseModalByClickingAway(false).CloseModalByEscaping(false).ModalCloseButton(false)),
	"submit/cancel labels":       one(goAction().RequiresConfirmation().ModalSubmitActionLabel("Yes, do it").ModalCancelActionLabel("No")),
	"modalSubmitAction false":    one(goAction().RequiresConfirmation().ModalSubmitAction(false)),
	"modalCancelAction false":    one(goAction().RequiresConfirmation().ModalCancelAction(false)),
	"modalHidden":                one(goAction().Form(nameForm()...).ModalHidden()),
	"modalContent text + footer": one(goAction().ModalContentView("Plain content", nil).ModalContentFooterHTML("<b>footer</b>")),
	"unsavedChangesAlert":        one(goAction().Form(nameForm()...).UnsavedChangesAlert()),
	"form in modal":              one(goAction().Form(NewTextInput("name").Required(), NewToggle("notify"))),
	"schema() alias + fillForm":  one(goAction().Schema(nameForm()...).FillForm(map[string]any{"name": "prefilled"})),
	"fillForm closure from record (edit page)": one(goAction().Form(NewTextInput("title")).FillFormUsing(func(c *ActionContext) map[string]any {
		return map[string]any{"title": c.Record.Get("title")}
	})),
	"disabledForm": one(goAction().Form(nameForm()...).FillForm(map[string]any{"name": "x"}).DisabledForm()),
	"mountUsing": one(goAction().Form(nameForm()...).MountUsing(func(call *ActionCall) error {
		call.Fill(map[string]any{"name": "mounted"})
		return nil
	})),
	"mountUsing cancel -> {cancelled}": one(goAction().RequiresConfirmation().MountUsing(func(call *ActionCall) error {
		call.Notify(NewNotification().Title("Nope").Danger())
		return call.Cancel()
	})),
	"extraModalFooterActions + makeModalSubmitAction": func(*fxApp) []ActionItem {
		action := goAction().Form(nameForm()...)
		another := action.MakeModalSubmitAction("another", map[string]any{"another": true}).Label("Save & another")
		return []ActionItem{action.ExtraModalFooterActions(another, NewAction("help").URL("https://example.com/help"))}
	},
	"nested modal action (registerModalActions) + child modal": one(goAction().Form(nameForm()...).RegisterModalActions(
		NewAction("child").RequiresConfirmation().OverlayParentActions().CancelParentActionsOnClose().Action(noopHandler),
	)),
	"cancelParentActions on run": one(goAction().RequiresConfirmation().RegisterModalActions(
		NewAction("child").CancelParentActions().Action(noopHandler),
	)),
	"submitsModal arguments in footer": one(goAction().RequiresConfirmation().ExtraModalFooterActions(
		NewAction("publish").SubmitsModal().Arguments(map[string]any{"publish": true}),
	)),
	"openDatabaseNotifications":              one(NewAction("go").OpenDatabaseNotifications()),
	"formId (submits a page form)":           one(NewAction("go").FormID("form")),
	"authorize false (hidden)":               items(NewAction("go").Authorize(false), NewAction("other")),
	"authorize false + authorizationTooltip": one(goAction().Authorize(false).AuthorizationTooltip().AuthorizationMessage("Admins only")),
	"authorize false + authorizationNotification (run)": one(goAction().Authorize(false).AuthorizationNotification().
		AuthorizationMessage("Admins only")),
	"run: handler returns nothing (redirect back + alfakitAction flash)": one(goAction()),
	"run: successNotificationTitle":                                      one(goAction().SuccessNotificationTitle("Done!")),
	"run: successNotification custom":                                    one(goAction().SuccessNotification(NewNotification().Title("Custom").Body("Body").Success())),
	"run: failureNotificationTitle after halt": one(NewAction("go").FailureNotificationTitle("Failed!").Action(func(call *ActionCall) (ActionResult, error) {
		call.SendFailureNotification()
		return ActionResult{}, call.Halt()
	})),
	"run: failureNotification custom": one(NewAction("go").FailureNotification(NewNotification().Title("Custom failure").Danger()).
		Action(func(call *ActionCall) (ActionResult, error) {
			call.SendFailureNotification()
			return ActionResult{}, call.Halt()
		})),
	"run: halt":               one(NewAction("go").Action(func(*ActionCall) (ActionResult, error) { return ActionResult{}, ErrHalt })),
	"run: cancel":             one(NewAction("go").Action(func(*ActionCall) (ActionResult, error) { return ActionResult{}, ErrCancel })),
	"run: successRedirectUrl": one(goAction().SuccessRedirectURL("/fx/posts")),
	"run: successRedirectUrl external is sanitised?": one(goAction().SuccessRedirectURL("https://evil.example/x")),
	"run: handler returns redirect()": one(NewAction("go").Action(func(call *ActionCall) (ActionResult, error) {
		call.Redirect("/fx/posts")
		return ActionResult{}, nil
	})),
	"run: handler returns a download": one(NewAction("go").Action(func(call *ActionCall) (ActionResult, error) {
		call.Download("report.csv", "application/octet-stream", []byte("a,b"))
		return ActionResult{}, nil
	})),
	"run: closeModal false": one(goAction().RequiresConfirmation().CloseModal(false)),
	"run: replaceMountedAction": items(
		NewAction("go").RequiresConfirmation().Action(func(call *ActionCall) (ActionResult, error) {
			call.ReplaceMountedAction("next", map[string]any{"step": 2})
			return ActionResult{}, nil
		}),
		NewAction("next").RequiresConfirmation().Action(noopHandler),
	),
	"run: form validation error": one(goAction().Form(NewTextInput("name").Required().MaxLength(3))),
	"run: form data reaches handler, mutateFormDataUsing": one(NewAction("go").Form(nameForm()...).
		MutateFormDataUsing(func(data map[string]any) map[string]any {
			name, _ := data["name"].(string)
			data["name"] = strings.ToUpper(name)
			return data
		}).
		Action(func(call *ActionCall) (ActionResult, error) {
			call.Notify(NewNotification().Title(fmt.Sprint("Got ", call.Data["name"])))
			return ActionResult{}, nil
		})),
	"run: lifecycle hooks order": one(goAction().Form(nameForm()...)),
	"run: arguments": one(NewAction("go").Action(func(call *ActionCall) (ActionResult, error) {
		raw, _ := json.Marshal(call.Arguments)
		call.Notify(NewNotification().Title(string(raw)))
		return ActionResult{}, nil
	})),
	"run: url action cannot be executed (400)":           one(NewAction("go").URL("/fx/posts")),
	"requiresPasswordConfirmation modal":                 one(goAction().RequiresPasswordConfirmation(0)),
	"run: requiresPasswordConfirmation without password": one(goAction().RequiresPasswordConfirmation(0)),
	"run: requiresPasswordConfirmation wrong password":   one(goAction().RequiresPasswordConfirmation(0)),
	"closure injection: record, model, arguments on edit page": one(goAction().LabelUsing(func(c *ActionContext) string {
		return recordTitle(c) + " / Post"
	})),
	// PHP's page record names it: the fixture shows "Delete Hello", not the `recordTitle()`.
	"recordTitle": one(goAction().RequiresConfirmation().ModalHeadingUsing(func(c *ActionContext) string { return "Delete " + c.RecordTitle() })),
	"record action (table row) with record key": one(goAction().RequiresConfirmation()),
	// A key without a record is not sent.
	"recordKey only": one(NewAction("go")),
	"record + recordKey on a custom page": func(app *fxApp) []ActionItem {
		return []ActionItem{goAction().Record(app.post(2)).RequiresConfirmation().
			ModalHeadingUsing(func(c *ActionContext) string { return "About " + recordTitle(c) })}
	},
	"model() on custom page":                   one(NewAction("go").Label("Post")),
	"accessSelectedRecords on a header action": one(goAction().AccessSelectedRecords()),
	"combined": one(goAction().Label("Publish").Icon("send").Color("success").Button().Size("lg").Badge(3).
		Tooltip("Publish it").KeyBindings("mod+p").ExtraAttributes(Map{"data-x": 1}).Form(NewTextInput("note")).
		ModalHeading("Publish post").ModalDescription("Goes live now").ModalWidth("lg").ModalSubmitActionLabel("Publish").
		SlideOver().StickyModalFooter()),
}

var notPorted = map[string]string{
	"modalContent components":                                          "the Text layout component is the layout area's; ModalContent takes any Component",
	"wizard steps":                                                     "Action::steps() (a wizard in the modal) is not ported; the Wizard layout component is",
	"wizard startOnStep + skippableSteps":                              "Action::steps() (a wizard in the modal) is not ported; the Wizard layout component is",
	"authorize ability string (no policy -> allowed?)":                 "Gate abilities: Go authorises through the owner's Can (AuthorizeAbility)",
	"run: rateLimit 1 per minute, 2 runs":                              "needs the application's cache: tested over HTTP (playground actions_test.go)",
	"run: rateLimit custom notification title":                         "needs the application's cache: tested over HTTP",
	"run: rateLimitedNotification custom":                              "needs the application's cache: tested over HTTP",
	"run: requiresPasswordConfirmation right password, remember 5 min": "needs a session and the user's password: tested over HTTP",
	"run: databaseTransaction rolls back on exception":                 "databaseTransaction() is not ported: handlers open their own transaction",
	"undoable custom undo (run + undo token)":                          "undo is not ported",
	"undoable schema skipConfirmationWhenUndoable":                     "undo is not ported",
	"run: undoStrategy snapshot + undoTrackedAttributes on edit page":  "undo is not ported",
	"run: undoUsing + undoData":                                        "undo is not ported",
	"modal hooks beforeFormFilled/afterFormFilled + modifyFormUsing":   "beforeFormFilled/afterFormFilled/modifyFormUsing are plain code in Go (FormUsing, MountUsing)",
}

func TestActionFixtures(t *testing.T) {
	checkActionFixture(t, "Action.json", actionCases, notPorted)
}

// TestHooksRunInOrder: `run: lifecycle hooks order`, PHP's order.
func TestHooksRunInOrder(t *testing.T) {
	var order []string
	hook := func(name string) ActionHook {
		return func(*ActionCall) error { order = append(order, name); return nil }
	}
	action := NewAction("go").Form(nameForm()...).
		Before(hook("before")).BeforeFormValidated(hook("beforeFormValidated")).
		AfterFormValidated(hook("afterFormValidated")).After(hook("after")).
		Action(func(*ActionCall) (ActionResult, error) { order = append(order, "action"); return ActionResult{}, nil })
	outcome, err := ExecuteAction([]*Action{action}, NewActionContext(fxScope()), RunRequest{Data: map[string]any{"name": "x"}}, RunEnv{})
	if err != nil || outcome.Status != RunSuccess {
		t.Fatal(err, outcome)
	}
	c := caseOf(t, loadCases(t, "actions/Action.json"), "run: lifecycle hooks order")
	assertJSON(t, "hooks", order, c["after"])
}

var groupCases = map[string]actionBuilder{
	"default dropdown":            one(NewActionGroup(NewAction("a"), NewAction("b").Color("danger"))),
	"label/icon/color/tooltip":    one(NewActionGroup(NewAction("a")).Label("More").Icon("ellipsis").Color("gray").Tooltip("More actions")),
	"button variant + size":       one(NewActionGroup(NewAction("a")).Label("More").Button().Size("sm")),
	"iconButton":                  one(NewActionGroup(NewAction("a")).IconButton()),
	"variant enum + iconPosition": one(NewActionGroup(NewAction("a")).Label("X").Icon("chevron-down").Variant("outline")),
	"dropdown options": one(NewActionGroup(NewAction("a")).DropdownPlacement("bottom-end").DropdownWidth("xs").
		DropdownOffset(8).MaxHeight("200px")),
	"dropdownWidth string":    one(NewActionGroup(NewAction("a")).DropdownWidth("16rem")),
	"dropdown(false): inline": one(NewActionGroup(NewAction("a"), NewAction("b")).Dropdown(false)),
	"buttonGroup":             one(NewActionGroup(NewAction("a"), NewAction("b")).ButtonGroup()),
	"hidden group":            items(NewActionGroup(NewAction("a")).Hidden(), NewAction("other")),
	"all children hidden":     items(NewActionGroup(NewAction("a").Hidden()), NewAction("other")),
	"nested groups":           one(NewActionGroup(NewAction("a"), NewActionGroup(NewAction("b"), NewAction("c")).Dropdown(false))),
	"modal of grouped action": one(NewActionGroup(goAction().RequiresConfirmation())),
	"closure label":           one(NewActionGroup(NewAction("a")).Label("Closure")),
	"record + recordKey propagate to children": func(app *fxApp) []ActionItem {
		return []ActionItem{NewActionGroup(NewAction("a").LabelUsing(func(c *ActionContext) string { return "For " + recordTitle(c) })).Record(app.post(2))}
	},
	"record group in table row": one(NewActionGroup(NewEditAction(), NewDeleteAction())),
}

func TestActionGroupFixtures(t *testing.T) {
	checkActionFixture(t, "ActionGroup.json", groupCases, nil)
}

// TestNestedPathsResolveThroughGroups: `parent>child` through a group.
func TestNestedPathsResolveThroughGroups(t *testing.T) {
	list := []ActionItem{NewActionGroup(NewAction("go").RegisterModalActions(NewAction("child")))}
	chain := FindAction(list, "go>child")
	if len(chain) != 2 || chain[0].Name() != "go" || chain[1].Name() != "child" || !chain[1].hasParent {
		t.Fatalf("chain: %v", chain)
	}
	if FindAction(list, "go>nope") != nil || FindAction(list, "") != nil {
		t.Fatal("found an action that does not exist")
	}
	hidden := []ActionItem{NewActionGroup(NewAction("go")).Hidden()}
	if FindAction(hidden, "go") != nil {
		t.Fatal("an action of a hidden group can be run")
	}
}

func bulkNoop(name string) *Action { return NewBulkAction(name).Action(noopHandler) }

var bulkCases = map[string]actionBuilder{
	"default": one(bulkNoop("mark")),
	"requiresConfirmation + modal with selection": one(bulkNoop("mark").RequiresConfirmation()),
	"form in modal": one(bulkNoop("mark").Form(NewTextInput("reason"))),
	"run: records reach handler (deselect)": one(NewBulkAction("mark").Action(func(call *ActionCall) (ActionResult, error) {
		var titles []string
		for _, record := range call.Records {
			titles = append(titles, record.Text("title"))
		}
		call.Notify(NewNotification().Title(strings.Join(titles, ",")))
		return ActionResult{}, nil
	})),
	"run: deselectRecordsAfterCompletion false": one(bulkNoop("mark").DeselectRecordsAfterCompletion(false)),
	"run: allRecords": one(NewBulkAction("mark").Action(func(call *ActionCall) (ActionResult, error) {
		call.Notify(NewNotification().Title(fmt.Sprint(len(call.Records))))
		return ActionResult{}, nil
	})),
	"accessSelectedRecords":                       one(bulkNoop("mark").AccessSelectedRecords()),
	"run: authorizeIndividualRecords (no policy)": one(bulkNoop("mark")),
	"run: reportBulkProcessingFailure": one(NewBulkAction("mark").Action(func(call *ActionCall) (ActionResult, error) {
		call.ReportBulkProcessingFailure("One post is locked")
		return ActionResult{}, nil
	})),
	"label/icon/color": one(bulkNoop("mark").Label("Mark read").Icon("check").Color("success")),
}

var bulkGroupCases = map[string]actionBuilder{
	"default":    one(NewBulkActionGroup(NewDeleteBulkAction(), bulkNoop("mark"))),
	"label/icon": one(NewBulkActionGroup(NewDeleteBulkAction()).Label("Bulk").Icon("list")),
}

func TestBulkActionFixtures(t *testing.T) {
	checkActionFixture(t, "BulkAction.json", bulkCases, map[string]string{
		"run: records() override":                                 "records(): a Go handler reads the records it needs itself",
		"run: fetchSelectedRecords(false) + chunkSelectedRecords": "fetchSelectedRecords()/chunkSelectedRecords() are not ported",
	})
	checkActionFixture(t, "BulkActionGroup.json", bulkGroupCases, map[string]string{
		"toolbarActions split into header and bulk": "two slots in one case: TestToolbarActionsSplit",
	})
}

// TestToolbarActionsSplit: header actions above the table, bulk ones on the selection.
func TestToolbarActionsSplit(t *testing.T) {
	c := caseOf(t, loadCases(t, "actions/BulkActionGroup.json"), "toolbarActions split into header and bulk")
	table := NewTable().ToolbarActions(NewAction("export"), NewBulkActionGroup(NewDeleteBulkAction()))
	context := newFxApp(false).contextOf("toolbar")
	assertJSON(t, "header", ActionSchemas(table.GetHeaderActions(), context), c["header"].(map[string]any)["schema"])
	assertJSON(t, "bulk", ActionSchemas(table.GetBulkActions(), context), c["bulk"].(map[string]any)["schema"])
}
