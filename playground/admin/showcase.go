package admin

import (
	"strings"
	"unicode"

	alfakit "github.com/alfasixbh/alfakit-go"
)

// showcaseItems is the showcase table; `category` names an item's category.
var showcaseItems = alfakit.NewTableSource("showcase_items").BelongsTo("category", "categories", "category_id", "name")

// Showcase has one of each form field, at /admin/showcase-items.
type Showcase struct{}

func (Showcase) Slug() string                 { return "showcase-items" }
func (Showcase) ModelLabel() string           { return "showcase item" }
func (Showcase) NavigationIcon() string       { return "layout-grid" }
func (Showcase) RecordTitleAttribute() string { return "title" }
func (Showcase) Source() alfakit.DataSource   { return showcaseItems }

func option(value, label string) alfakit.Option { return alfakit.Option{Value: value, Label: label} }

// slugOf is text as a URL slug: lower-case words joined by dashes.
func slugOf(text string) string {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	return strings.Join(words, "-")
}

func (Showcase) Form(s *alfakit.Scope) *alfakit.Form {
	published := func(s *alfakit.Scope) bool { return s.Get("status") == "published" }

	return alfakit.NewForm(
		alfakit.NewSection("Text",
			alfakit.NewTextInput("title").Required().MaxLength(120).LiveOnBlur().
				AfterStateUpdated(func(u *alfakit.StateUpdate) { u.Set("slug", slugOf(u.Text())) }),
			// Locked while the item is in review; Regenerate shows once there is a title and is
			// disabled while the slug already follows it.
			alfakit.NewTextInput("slug").Prefix("/items/").HelperText("Filled from the title.").
				DisabledWhen(func(s *alfakit.Scope) bool { return s.Get("status") == "review" }).
				SuffixAction(alfakit.NewAction("regenerate").Label("Regenerate").Icon("arrow-path").Color("gray").
					HiddenWhen(func(c *alfakit.ActionContext) bool { title, _ := c.Scope.Get("title").(string); return title == "" }).
					DisabledWhen(func(c *alfakit.ActionContext) bool {
						title, _ := c.Scope.Get("title").(string)
						return c.Scope.Get("slug") == slugOf(title)
					}).
					Action(func(call *alfakit.ActionCall) (alfakit.ActionResult, error) {
						call.Notify(alfakit.NewNotification().Success().Title("Regenerated"))
						return alfakit.ActionResult{}, nil
					})),
			alfakit.NewTextInput("email").Email().SuffixIcon("heroicon-o-envelope"),
			alfakit.NewTextInput("quantity").Numeric().MinValue(0).MaxValue(1000),
			alfakit.NewTextarea("summary").Rows(3).Autosize().ColumnSpanFull(),
			alfakit.NewHidden("token").Default("showcase"),
		).Columns(2),
		alfakit.NewSection("Choices",
			alfakit.NewSelect("category_id").Label("Category").Relationship("category", "name").Searchable().Preload(),
			alfakit.NewSelect("status").Options(option("draft", "Draft"), option("review", "In review"), option("published", "Published")).Live(),
			alfakit.NewDateTimePicker("published_at").VisibleWhen(published).RequiredWhen(published).
				SuffixAction(alfakit.NewAction("now").Label("Now").Icon("clock").Color("gray").
					Action(func(call *alfakit.ActionCall) (alfakit.ActionResult, error) {
						call.Notify(alfakit.NewNotification().Success().Title("Now"))
						return alfakit.ActionResult{}, nil
					})),
			alfakit.NewCheckboxList("tags").Options(option("php", "PHP"), option("rust", "Rust"), option("go", "Go")).Columns(3),
			alfakit.NewRadio("kind").Options(option("article", "Article"), option("video", "Video")).Inline(),
			alfakit.NewToggleButtons("priority").Options(option("low", "Low"), option("high", "High")).
				Colors(map[string]string{"low": "gray", "high": "danger"}).Inline(),
			alfakit.NewToggle("is_active"),
			alfakit.NewCheckbox("accepted").Label("Terms accepted"),
		).Columns(2),
		alfakit.NewSection("Dates and numbers",
			alfakit.NewDatePicker("published_on"),
			alfakit.NewTimePicker("starts_at"),
			alfakit.NewColorPicker("color"),
			alfakit.NewOneTimeCodeInput("code").Length(4),
			alfakit.NewMoneyInput("amount").Currency("EUR"),
			alfakit.NewMoneyInput("amount_cents").Label("Amount (cents)").Currency("USD").MinorUnits(),
			alfakit.NewSlider("rating").Range(0, 100).Step(10).Tooltips(true),
			alfakit.NewIconPicker("icon"),
		).Columns(2),
		alfakit.NewSection("Structured",
			alfakit.NewTagsInput("keywords").Suggestions("alpha", "beta", "gamma"),
			alfakit.NewKeyValue("meta"),
			alfakit.NewCodeEditor("snippet").Language("json").ColumnSpanFull(),
			alfakit.NewTextInput("translations").Label("Title translations").Translatable("en", "ar"),
		).Columns(2),
		alfakit.NewSection("Editors",
			alfakit.NewRichEditor("body_html").Label("Rich text"),
			alfakit.NewMarkdownEditor("body_markdown").Label("Markdown"),
		),
		alfakit.NewSection("Files",
			alfakit.NewFileUpload("cover").Image().Disk("public").Directory("covers"),
			alfakit.NewFileUpload("attachments").Multiple().Disk("public").Directory("attachments").MaxFiles(3).
				AcceptedFileTypes("application/pdf", "text/plain"),
		).Columns(2),
		alfakit.NewSection("Lists",
			alfakit.NewRepeater("items").Schema(alfakit.NewTextInput("name").Required(), alfakit.NewTextInput("qty").Integer()).
				DefaultItems(0).ItemLabel(func(state map[string]any, _ int) string { name, _ := state["name"].(string); return name }),
			alfakit.NewBuilder("blocks").Blocks(
				alfakit.NewBlock("heading").Icon("heroicon-o-h1").Schema(alfakit.NewTextInput("text").Required()),
				alfakit.NewBlock("paragraph").Schema(alfakit.NewTextarea("body")),
			),
		),
	)
}

func (Showcase) Table(s *alfakit.Scope) *alfakit.Table {
	return alfakit.NewTable(
		alfakit.NewTextColumn("title").Sortable().Searchable(),
		alfakit.NewTextColumn("status"),
		alfakit.NewTextColumn("updated_at").Sortable(),
	).Paginated(10)
}
