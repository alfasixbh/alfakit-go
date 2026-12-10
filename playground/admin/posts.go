package admin

import (
	"fmt"
	"strings"

	alfakit "github.com/alfasixbh/alfakit-go"
	"go.laravel.com/web"
)

// posts is the posts table; `author` is the user who wrote a post, `comments` its comments
// and `tags` its tags (linked through post_tag, with a note).
var posts = alfakit.NewTableSource("posts").
	BelongsTo("author", "users", "author_id", "name").
	HasMany("comments", alfakit.NewTableSource("comments"), "post_id").
	HasMany("notes", alfakit.NewTableSource("notes"), "post_id").
	BelongsToMany("tags", alfakit.NewTableSource("tags"), "post_tag", "post_id", "tag_id", "name", "note")

// Posts is the posts table, managed at /admin/posts.
type Posts struct{}

func (Posts) Slug() string                           { return "posts" }
func (Posts) ModelLabel() string                     { return "post" }
func (Posts) NavigationIcon() string                 { return "file-text" }
func (Posts) NavigationGroup() string                { return "Content" }
func (Posts) GloballySearchableAttributes() []string { return []string{"title"} }
func (Posts) RecordTitleAttribute() string           { return "title" }
func (Posts) Source() alfakit.DataSource             { return posts }

func (Posts) Form(s *alfakit.Scope) *alfakit.Form {
	return alfakit.NewForm(
		alfakit.NewSection("Content",
			alfakit.NewTextInput("title").Label("posts.fields.title").TranslateLabel().Required().MaxLength(120).HintAction(suggestTitle()),
			alfakit.NewSelect("status").Required().Options(
				alfakit.Option{Value: "draft", Label: "Draft"},
				alfakit.Option{Value: "review", Label: "Review"},
				alfakit.Option{Value: "published", Label: "Published"},
			),
			alfakit.NewTextarea("body").Rows(6).ColumnSpanFull(),
		),
		alfakit.NewSection("Settings",
			alfakit.NewSelect("author_id").Relationship("author", "name").Searchable(),
			alfakit.NewToggle("is_featured"),
		).Columns(2),
	)
}

// HeaderActions: on the list a "New post" button, a CSV download and a modal form that
// sends a notification; on the view page Edit; on the create and edit pages View, an archive
// action that asks for the password (remembered for a minute) and runs at most twice a
// minute, and Delete (View and Delete need a record, so the create page hides them).
func (Posts) HeaderActions(page string, s *alfakit.Scope) []alfakit.ActionItem {
	if page == "view" {
		return []alfakit.ActionItem{alfakit.NewEditAction()}
	}
	if page != "list" {
		return []alfakit.ActionItem{
			alfakit.NewViewAction(),
			alfakit.NewAction("archive").Label("Archive").Icon("archive").Color("warning").
				RequiresPasswordConfirmation(1).RateLimit(2, 60).SuccessNotificationTitle("Archived").
				Action(func(call *alfakit.ActionCall) (alfakit.ActionResult, error) {
					if call.Record == nil {
						return alfakit.ActionResult{}, &web.Error{Status: 404}
					}
					return alfakit.ActionResult{}, call.Source.Update(call.Context(), call.Record.Key, map[string]any{"status": "draft"})
				}),
			alfakit.NewDeleteAction(),
		}
	}
	return []alfakit.ActionItem{
		alfakit.NewCreateAction(),
		// A file: the browser downloads it from a one-time link.
		alfakit.NewAction("export").Label("Export CSV").Icon("download").Color("gray").
			Action(func(call *alfakit.ActionCall) (alfakit.ActionResult, error) {
				records, err := call.Source.List(call.Context(), alfakit.ListQuery{Page: 1, PerPage: 1000})
				if err != nil {
					return alfakit.ActionResult{}, err
				}
				var csv strings.Builder
				csv.WriteString("id,title\n")
				for _, record := range records {
					fmt.Fprintf(&csv, "%s,%s\n", record.KeyString(), strings.ReplaceAll(record.Text("title"), ",", " "))
				}
				call.Download("posts.csv", "text/csv", []byte(csv.String()))
				return alfakit.ActionResult{}, nil
			}),
		// A modal form: its validated data reaches the handler.
		alfakit.NewAction("notify").Label("Send a notification").Icon("bell").Color("gray").Button().
			Form(
				alfakit.NewTextInput("title").Required().MaxLength(80),
				alfakit.NewTextarea("message"),
			).
			FillForm(map[string]any{"title": "Hello from the playground"}).
			ModalDescription("It goes to your bell, and shows as a toast now.").
			ModalSubmitActionLabel("Send").
			Action(func(call *alfakit.ActionCall) (alfakit.ActionResult, error) {
				title, _ := call.Data["title"].(string)
				notification := alfakit.NewNotification().Title(title).Success()
				if message, _ := call.Data["message"].(string); message != "" {
					notification.Body(message)
				}
				if err := notification.SendToDatabase(call.Context(), alfakit.UserNotifiable(call.Scope.User.Key)); err != nil {
					return alfakit.ActionResult{}, err
				}
				call.Notify(alfakit.NewNotification().Title("Sent: " + title).Success())
				return alfakit.ActionResult{}, nil
			}),
		// Another site: a success URL on another host needs external (true); without it the
		// URL is ignored and the browser stays on the list.
		alfakit.NewAction("docs").Label("AlfaKit docs").Icon("book-open").Color("gray").
			Action(func(*alfakit.ActionCall) (alfakit.ActionResult, error) { return alfakit.ActionResult{}, nil }).
			SuccessRedirectURL("https://alfakit.dev/docs", true),
	}
}

// featured reads the is_featured column (SQLite stores 0 and 1).
func featured(record *alfakit.Record) bool {
	switch value := record.Get("is_featured").(type) {
	case bool:
		return value
	case int64:
		return value != 0
	case float64:
		return value != 0
	case string:
		return value == "1" || value == "true"
	}
	return false
}

func (Posts) Table(s *alfakit.Scope) *alfakit.Table {
	return alfakit.NewTable(
		alfakit.NewTextColumn("title").Sortable().Searchable(),
		alfakit.NewTextColumn("author.name").Sortable().Searchable(),
		alfakit.NewTextColumn("status").Badge().Sortable(),
		alfakit.NewTextColumn("updated_at").Sortable(),
	).RecordActions(
		alfakit.NewViewAction(),
		alfakit.NewEditAction(),
		alfakit.NewDeleteAction(),
		alfakit.NewActionGroup(
			alfakit.NewAction("feature").Icon("star").
				LabelUsing(func(c *alfakit.ActionContext) string {
					if c.Record != nil && featured(c.Record) {
						return "Unfeature"
					}
					return "Feature"
				}).
				Action(func(call *alfakit.ActionCall) (alfakit.ActionResult, error) {
					if call.Record == nil {
						return alfakit.ActionResult{}, &web.Error{Status: 404}
					}
					was := featured(call.Record)
					if err := call.Source.Update(call.Context(), call.Record.Key, map[string]any{"is_featured": !was}); err != nil {
						return alfakit.ActionResult{}, err
					}
					if was {
						return alfakit.Notify("Unfeatured"), nil
					}
					return alfakit.Notify("Featured"), nil
				}),
			alfakit.NewReplicateAction("is_featured"),
		).Label("More"),
	).BulkActions(
		alfakit.NewBulkActionGroup(
			alfakit.NewBulkAction("publish").Label("Publish").Icon("send").RequiresConfirmation().
				ModalDescription("The selected posts go live.").
				Action(func(call *alfakit.ActionCall) (alfakit.ActionResult, error) {
					for _, record := range call.Records {
						if err := call.Source.Update(call.Context(), record.Key, map[string]any{"status": "published"}); err != nil {
							return alfakit.ActionResult{}, err
						}
					}
					call.Notify(alfakit.NewNotification().Title(fmt.Sprintf("Published %d posts", len(call.Records))).Success())
					return alfakit.ActionResult{}, nil
				}),
			alfakit.NewDeleteBulkAction(),
		),
	)
}

// ReadOnlyPosts lists the same posts without create, edit or delete.
type ReadOnlyPosts struct{ Posts }

// HeaderActions: none (the default "New post" button would be hidden by Can anyway).
func (ReadOnlyPosts) HeaderActions(string, *alfakit.Scope) []alfakit.ActionItem { return nil }

// Table is the posts table without custom row or bulk actions (Can hides edit and delete).
func (ReadOnlyPosts) Table(s *alfakit.Scope) *alfakit.Table {
	return alfakit.NewTable(
		alfakit.NewTextColumn("title").Sortable().Searchable(),
		alfakit.NewTextColumn("author.name").Sortable().Searchable(),
		alfakit.NewTextColumn("status").Badge().Sortable(),
		alfakit.NewTextColumn("updated_at").Sortable(),
	)
}

// Infolist is the view page (/admin/posts/{id}): the post's fields formatted for reading.
func (Posts) Infolist(s *alfakit.Scope) *alfakit.Infolist {
	return alfakit.NewInfolist(
		alfakit.NewSection("Post",
			alfakit.NewTextEntry("title").Weight("bold"),
			alfakit.NewTextEntry("author.name").Label("Author").Placeholder("No author"),
			alfakit.NewTextEntry("status").Badge().ColorUsing(statusColor),
			alfakit.NewIconEntry("is_featured").Label("Featured").Boolean(),
			alfakit.NewTextEntry("created_at").Label("Created").DateTime(),
			alfakit.NewTextEntry("updated_at").Label("Updated").Since(),
		).Icon("heroicon-o-document-text").Description("What readers see").Columns(3),
		alfakit.NewSection("Body",
			alfakit.NewTextEntry("body").HiddenLabel().Placeholder("Nothing written yet").Prose().ColumnSpanFull(),
		).Collapsible(),
	)
}

// statusColor is a post status's badge colour.
func statusColor(item alfakit.EntryItem) string {
	switch item.Text() {
	case "published":
		return "success"
	case "review":
		return "warning"
	}
	return "gray"
}

// Relations are the comments, notes and tags under a post's edit page.
func (Posts) Relations() []*alfakit.RelationManager {
	return []*alfakit.RelationManager{
		alfakit.NewRelationManager("comments").ModelLabels("comment", "comments").RecordTitleAttribute("body").
			Form(func(*alfakit.Scope) *alfakit.Form {
				return alfakit.NewForm(alfakit.NewTextarea("body").Required().MaxLength(500))
			}).
			Table(func(*alfakit.Scope) *alfakit.Table {
				return alfakit.NewTable(alfakit.NewTextColumn("body").Searchable(), alfakit.NewTextColumn("created_at").Sortable()).
					HeaderActions(alfakit.NewCreateAction()).
					RecordActions(alfakit.NewEditAction(), alfakit.NewDeleteAction(), alfakit.NewDissociateAction()).
					Paginated(5, 10)
			}),
		alfakit.NewRelationManager("tags").ModelLabels("tag", "tags").RecordTitleAttribute("name").
			Form(func(*alfakit.Scope) *alfakit.Form {
				return alfakit.NewForm(alfakit.NewTextInput("name").Required().MaxLength(40))
			}).
			Table(func(*alfakit.Scope) *alfakit.Table {
				return alfakit.NewTable(alfakit.NewTextColumn("name"), alfakit.NewTextColumn("note")).
					HeaderActions(alfakit.NewAttachAction(false), alfakit.NewCreateAction()).
					RecordActions(alfakit.NewDetachAction())
			}),
		// Notes: post_id is nullable, so notes of no post can be associated and a note
		// dissociated (HasMany without a title column: the select names notes by body).
		alfakit.NewRelationManager("notes").ModelLabels("note", "notes").RecordTitleAttribute("body").
			Table(func(*alfakit.Scope) *alfakit.Table {
				return alfakit.NewTable(alfakit.NewTextColumn("body")).
					HeaderActions(alfakit.NewAssociateAction(false)).
					RecordActions(alfakit.NewDissociateAction())
			}),
	}
}

// FooterWidgets count the posts per status under the list.
func (Posts) FooterWidgets() []alfakit.Widget {
	return []alfakit.Widget{postsPerStatus()}
}

func (ReadOnlyPosts) Can(ability alfakit.Ability, _ *alfakit.Scope) bool {
	return ability == alfakit.AbilityViewAny || ability == alfakit.AbilityView
}

// suggestTitle is a hint action on the post's title: its modal has a searchable topic (options
// searched through `schema/options`) and a live angle whose afterStateUpdated fills the
// preview (`schema/refresh`), both for the form `action:field:form::title.suggestTitle`.
func suggestTitle() *alfakit.Action {
	return alfakit.NewAction("suggestTitle").Label("Suggest").Icon("sparkles").Color("gray").
		ModalHeading("Suggest a title").
		Form(
			alfakit.NewSelect("topic").Options(
				alfakit.Option{Value: "go", Label: "Go"},
				alfakit.Option{Value: "laravel", Label: "Laravel"},
				alfakit.Option{Value: "rust", Label: "Rust"},
			).Searchable().Required(),
			alfakit.NewTextInput("angle").Live().
				AfterStateUpdated(func(u *alfakit.StateUpdate) { u.Set("preview", "Why "+u.Text()) }),
			alfakit.NewTextInput("preview").ReadOnly(),
		).
		Action(func(call *alfakit.ActionCall) (alfakit.ActionResult, error) {
			call.Notify(alfakit.NewNotification().Success().Title("Suggested a title about " + fmt.Sprint(call.Data["topic"])))
			return alfakit.ActionResult{}, nil
		})
}
