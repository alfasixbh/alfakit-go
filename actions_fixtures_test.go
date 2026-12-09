package alfakit

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The action fixtures (testdata/fixtures/actions) were captured from the PHP package's
// endpoints: each case places actions on a page (`fxa($app, slot, name)`), and records the
// button's JSON, the modal, a run's flash and where the browser went. These helpers rebuild
// the fixture app in memory and check a case the same way, without HTTP.

// fxSource is records held in memory, soft-deleting, with has-many and
// belongs-to-many links (for relation manager actions).
type fxSource struct {
	rows   []*Record
	nextID int64
}

func newFxSource(rows ...map[string]any) *fxSource {
	s := &fxSource{}
	for _, row := range rows {
		s.nextID++
		s.rows = append(s.rows, NewRecord(row["id"], row))
	}
	return s
}

func sameKey(a, b any) bool { return keyString(a) == keyString(b) }

func (s *fxSource) List(_ context.Context, query ListQuery) ([]*Record, error) {
	var found []*Record
	for _, record := range s.rows {
		keep := true
		for _, c := range query.Constraints {
			if c.Kind == ConstraintIn || c.Kind == ConstraintKeys {
				keep = keep && slices.ContainsFunc(c.Values, func(v any) bool { return sameKey(v, record.Key) })
			}
		}
		if keep {
			found = append(found, record)
		}
	}
	return found, nil
}

func (s *fxSource) Count(ctx context.Context, query ListQuery) (int, error) {
	found, _ := s.List(ctx, query)
	return len(found), nil
}

func (s *fxSource) Find(_ context.Context, key any, _ []string) (*Record, error) {
	for _, record := range s.rows {
		if sameKey(record.Key, key) {
			return record, nil
		}
	}
	return nil, nil
}

func (s *fxSource) Create(_ context.Context, attributes map[string]any) (any, error) {
	s.nextID++
	attributes = maps.Clone(attributes)
	attributes["id"] = s.nextID
	s.rows = append(s.rows, NewRecord(s.nextID, attributes))
	return s.nextID, nil
}

func (s *fxSource) Update(_ context.Context, key any, attributes map[string]any) error {
	for _, record := range s.rows {
		if sameKey(record.Key, key) {
			maps.Copy(record.Attributes, attributes)
		}
	}
	return nil
}

func (s *fxSource) Delete(ctx context.Context, key any) error {
	return s.Update(ctx, key, map[string]any{"deleted_at": "2026-01-01T12:00:00+00:00"})
}

func (s *fxSource) IsSoftDeleting() bool { return true }

func (s *fxSource) Restore(ctx context.Context, key any) error {
	return s.Update(ctx, key, map[string]any{"deleted_at": nil})
}

func (s *fxSource) ForceDelete(_ context.Context, key any) error {
	s.rows = slices.DeleteFunc(s.rows, func(r *Record) bool { return sameKey(r.Key, key) })
	return nil
}

func (s *fxSource) Associate(_ context.Context, _ string, parent any, related []any) error {
	for _, record := range s.rows {
		if slices.ContainsFunc(related, func(k any) bool { return sameKey(k, record.Key) }) {
			record.Attributes["post_id"] = parent
		}
	}
	return nil
}

func (s *fxSource) Dissociate(_ context.Context, _ string, _ any, related []any) error {
	for _, record := range s.rows {
		if slices.ContainsFunc(related, func(k any) bool { return sameKey(k, record.Key) }) {
			record.Attributes["post_id"] = nil
		}
	}
	return nil
}

func (s *fxSource) Attach(_ context.Context, _ string, parent any, related []any, pivot map[string]any) error {
	for _, key := range related {
		attributes := maps.Clone(pivot)
		if attributes == nil {
			attributes = map[string]any{}
		}
		attributes["post_id"], attributes["tag_id"] = parent, key
		s.rows = append(s.rows, NewRecord(key, attributes))
	}
	return nil
}

func (s *fxSource) Detach(_ context.Context, _ string, _ any, related []any) error {
	s.rows = slices.DeleteFunc(s.rows, func(r *Record) bool {
		return slices.ContainsFunc(related, func(k any) bool { return sameKey(k, r.Key) })
	})
	return nil
}

// fxApp is the fixture app: posts 1 "Hello" and 2 "World", comment 1 on post 1, tags 1
// "news" (attached to post 1) and 2 "tips".
type fxApp struct {
	posts, comments, tags, pivot *fxSource
}

func newFxApp(trashFirstPost bool) *fxApp {
	var deleted any
	if trashFirstPost {
		deleted = "2026-01-01T12:00:00+00:00"
	}
	return &fxApp{
		posts: newFxSource(
			map[string]any{"id": int64(1), "title": "Hello", "slug": "hello", "author_id": int64(1), "deleted_at": deleted},
			map[string]any{"id": int64(2), "title": "World", "slug": "world", "author_id": int64(1), "deleted_at": nil},
		),
		comments: newFxSource(map[string]any{"id": int64(1), "body": "First comment", "post_id": int64(1)}),
		tags:     newFxSource(map[string]any{"id": int64(1), "name": "news"}, map[string]any{"id": int64(2), "name": "tips"}),
		pivot:    newFxSource(map[string]any{"id": int64(1), "post_id": int64(1), "tag_id": int64(1), "note": "pinned"}),
	}
}

func (a *fxApp) post(key int64) *Record {
	record, _ := a.posts.Find(context.Background(), key, nil)
	return record
}

// postsOwner is the posts resource with the fixture app's absolute URLs.
func (a *fxApp) postsOwner(pageRecord any) *ActionOwner {
	return &ActionOwner{
		ModelLabel: "post", PluralModelLabel: "posts", RecordTitleAttribute: "title", Source: a.posts,
		Form: func(*Scope) *Form {
			return NewForm(NewTextInput("title").Required().MaxLength(100), NewTextInput("slug"))
		},
		URL: func(page string, record *Record) string {
			base := "http://localhost/fx/posts"
			switch {
			case page == "index":
				return base
			case page == "create":
				return base + "/create"
			case page == "edit" && record != nil:
				return base + "/" + record.KeyString() + "/edit"
			case page == "view" && record != nil:
				return base + "/" + record.KeyString()
			}
			return ""
		},
		PageRecord: pageRecord,
	}
}

// relationOwner is a relation manager of post 1: `comments` (has many) or `tags` (belongs
// to many).
func (a *fxApp) relationOwner(name string) *ActionOwner {
	if name == "comments" {
		return &ActionOwner{
			ModelLabel: "comment", PluralModelLabel: "comments", RecordTitleAttribute: "body", Source: a.comments,
			Form: func(*Scope) *Form { return NewForm(NewTextInput("body").Required()) },
			Relationship: &Relationship{
				Name: "comments", Parent: int64(1), ParentSource: a.comments, Kind: HasMany,
				Options: []Option{{Value: int64(2), Label: "Orphan"}},
			},
		}
	}
	return &ActionOwner{
		ModelLabel: "tag", PluralModelLabel: "tags", RecordTitleAttribute: "name", Source: a.tags,
		Form: func(*Scope) *Form { return NewForm(NewTextInput("name").Required()) },
		Relationship: &Relationship{
			Name: "tags", Parent: int64(1), ParentSource: a.pivot, Kind: BelongsToMany,
			Options: []Option{{Value: "2", Label: "tips"}},
		},
	}
}

func fxScope() *Scope {
	return NewScope("fx", PanelUser{Key: int64(1), Name: "Test User", Email: "test@example.com"})
}

// contextOf is the context of a slot: `page` (a custom page), `edit`/`view` (post 1's
// pages), `record`/`list`/`toolbar`/`bulk` (the posts table, rows sorted newest first),
// `comments-…`/`tags-…` (post 1's relation managers).
func (a *fxApp) contextOf(slot string) *ActionContext {
	base := NewActionContext(fxScope())
	first := func(s *fxSource) *Record {
		if len(s.rows) == 0 {
			return nil
		}
		return s.rows[0]
	}
	switch {
	case slot == "edit" || slot == "view":
		return base.WithOwner(a.postsOwner(int64(1))).WithRecord(a.post(1))
	case slot == "record":
		return base.WithOwner(a.postsOwner(nil)).WithRecord(a.post(2))
	case slot == "list" || slot == "toolbar" || slot == "bulk":
		return base.WithOwner(a.postsOwner(nil))
	case slot == "comments-record":
		return base.WithOwner(a.relationOwner("comments")).WithRecord(first(a.comments))
	case slot == "tags-record":
		return base.WithOwner(a.relationOwner("tags")).WithRecord(first(a.tags))
	case strings.HasPrefix(slot, "comments-"):
		return base.WithOwner(a.relationOwner("comments"))
	case strings.HasPrefix(slot, "tags-"):
		return base.WithOwner(a.relationOwner("tags"))
	}
	return base
}

// slotOf reads a case's slot and target: `fxa($app, 'record', 'go', …)`.
func slotOf(php string) (slot, target string) {
	_, rest, found := strings.Cut(php, "fxa($app, '")
	if !found {
		return "page", "*"
	}
	parts := strings.Split(rest, "'")
	return parts[0], parts[2]
}

// actionOption is a case's `'action' => 'go>child'`.
func actionOption(php string) string {
	_, rest, found := strings.Cut(php, "'action' => '")
	if !found {
		return ""
	}
	option, _, _ := strings.Cut(rest, "'")
	return option
}

// normalised drops notification ids (fixtures number them) from a JSON value.
func normalised(t *testing.T, value any) any {
	var walk func(v any) any
	walk = func(v any) any {
		switch v := v.(type) {
		case map[string]any:
			out := map[string]any{}
			_, notification := v["format"]
			for key, item := range v {
				if key == "id" && notification {
					continue
				}
				out[key] = walk(item)
			}
			return out
		case []any:
			out := make([]any, len(v))
			for i, item := range v {
				out[i] = walk(item)
			}
			return out
		}
		return v
	}
	return walk(normal(t, value))
}

type actionBuilder func(app *fxApp) []ActionItem

func one(item ActionItem) actionBuilder {
	return func(*fxApp) []ActionItem { return []ActionItem{item} }
}

func items(list ...ActionItem) actionBuilder { return func(*fxApp) []ActionItem { return list } }

// checkActionFixture checks every case of a fixture file: each is built here or skipped
// with a reason. A reason starting with "modal:" skips only the modal's comparison.
// Builders are functions so each case gets fresh actions.
func checkActionFixture(t *testing.T, file string, builders map[string]actionBuilder, skipped map[string]string) {
	t.Helper()
	cases := loadCases(t, "actions/"+file)
	for name := range builders {
		if _, ok := cases[name]; !ok {
			t.Errorf("%s has no case %q", file, name)
		}
	}
	for name := range skipped {
		if _, ok := cases[name]; !ok {
			t.Errorf("%s has no case %q to skip", file, name)
		}
	}
	for name, c := range cases {
		t.Run(file+"/"+name, func(t *testing.T) {
			reason, skip := skipped[name]
			skipModal := skip && strings.HasPrefix(reason, "modal:")
			if skip && !skipModal {
				t.Skip(reason)
			}
			build, ok := builders[name]
			if !ok {
				t.Fatalf("no Go counterpart and not skipped")
			}
			php, _ := c["php"].(string)
			slot, target := slotOf(php)
			app := newFxApp(strings.Contains(php, "->find(1)->delete()"))
			list := build(app)

			type part struct {
				key  string
				data map[string]any
				path string
			}
			var parts []part
			if _, ok := c["schema"]; ok {
				parts = append(parts, part{"", c, actionOption(php)})
			} else {
				for key, value := range c {
					if object, ok := value.(map[string]any); ok {
						if _, ok := object["schema"]; ok {
							path := ""
							if key == "child" {
								path = actionOption(php)
							}
							parts = append(parts, part{key, object, path})
						}
					}
				}
			}
			if len(parts) == 0 {
				t.Fatal("the case has no action to check")
			}
			for _, p := range parts {
				data := maps.Clone(p.data)
				if skipModal {
					delete(data, "modal")
				}
				partSlot, partTarget := slot, target
				if p.key != "" {
					// `['header' => fxa($app, 'toolbar', '*'), 'bulk' => fxa($app, 'bulk', '*')]`.
					partSlot, partTarget = slotOf(strings.Replace(php, "'"+p.key+"' => fxa(", "fxa(", 1)[strings.Index(php, "'"+p.key+"' => fxa("):])
				}
				checkActionPart(t, app, list, app.contextOf(partSlot), partSlot, partTarget, data, p.path, strings.Contains(php, "fxa_posts()"))
			}
		})
	}
}

func findSchema(list []any, name string) any {
	for _, item := range list {
		object, _ := item.(map[string]any)
		if object["name"] == name {
			return object
		}
		if nested, ok := object["actions"].([]any); ok {
			if found := findSchema(nested, name); found != nil {
				return found
			}
		}
	}
	return nil
}

func checkActionPart(t *testing.T, app *fxApp, list []ActionItem, c *ActionContext, slot, target string, part map[string]any, path string, postsAfter bool) {
	t.Helper()
	rendered, _ := normal(t, ActionSchemas(list, c)).([]any)
	var schema any = rendered
	if target != "*" {
		if schema = findSchema(rendered, target); schema == nil {
			schema = map[string]any{"<not rendered>": rendered}
		}
	}
	assertJSON(t, "schema", schema, part["schema"])

	if path == "" {
		path = target
	}
	chain := FindAction(list, path)
	if chain == nil {
		return
	}

	if modal, ok := part["modal"].(map[string]any); ok && modal["status"] == float64(200) {
		got, err := ActionModal(chain, c, nil)
		if err != nil {
			t.Fatalf("modal: %v", err)
		}
		assertJSON(t, "modal", normalised(t, got), normalised(t, modal["body"]))
	}

	run, ok := part["run"].(map[string]any)
	if !ok || run["status"] != float64(302) {
		return
	}
	body, _ := part["runRequest"].(map[string]any)["body"].(map[string]any)
	request := RunRequest{Data: inputObject(body["data"]), Arguments: inputObject(body["arguments"])}
	if strings.HasSuffix(slot, "bulk") {
		source := app.posts
		switch {
		case strings.HasPrefix(slot, "comments"):
			source = app.comments
		case strings.HasPrefix(slot, "tags"):
			source = app.tags
		}
		keys, _ := body["records"].([]any)
		for _, record := range source.rows {
			if body["allRecords"] != nil || slices.ContainsFunc(keys, func(k any) bool { return sameKey(k, record.Key) }) {
				request.Records = append(request.Records, record)
			}
		}
	}
	notifications := &Notifications{}
	outcome, err := ExecuteAction(chain, c, request, RunEnv{Notifications: notifications})
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	if flash, ok := run["flash"].(map[string]any); ok {
		want := map[string]any{}
		for field, messages := range flash["errors"].(map[string]any)["default"].(map[string]any) {
			want[field] = messages.([]any)[0]
		}
		got := map[string]any{}
		for _, field := range outcome.Errors {
			got[field.Field] = field.Messages[0]
		}
		if outcome.Status != RunInvalid || !reflect.DeepEqual(normal(t, got), normal(t, want)) {
			t.Errorf("errors: got %v %v, want %v", outcome.Status, got, want)
		}
		return
	}

	flash := map[string]any{}
	if sent := notifications.All(); len(sent) > 0 {
		flash["alfakitNotifications"] = sent
	}
	var replace Map
	if outcome.replace != nil {
		if next := FindAction(list, outcome.replace.name); next != nil {
			replace = Map{"name": outcome.replace.name, "arguments": outcome.replace.arguments, "hasModal": next[len(next)-1].HasModal(c)}
		}
	}
	if action := outcome.ActionFlash(replace, ""); action != nil {
		flash["alfakitAction"] = action
	}
	want, _ := normalised(t, part["nextPageFlash"]).(map[string]any)
	if action, ok := want["alfakitAction"].(map[string]any); ok {
		delete(action, "download")
	}
	assertJSON(t, "flash", normalised(t, flash), want)

	// Where the browser goes: an external redirect isn't followed by the fixture.
	pages := map[string]string{"page": "/fx/actions", "edit": "/fx/posts/1/edit", "view": "/fx/posts/1"}
	page, ok := pages[slot]
	if !ok {
		page = "/fx/posts"
		if strings.HasPrefix(slot, "comments") || strings.HasPrefix(slot, "tags") {
			page = "/fx/posts/1/edit"
		}
	}
	if went := strings.TrimPrefix(safeURL(outcome.Redirect), "http://localhost"); strings.HasPrefix(went, "/") {
		page = went
	}
	if next, _ := part["nextPage"].(string); next != page {
		t.Errorf("next page: want %s, went to %s", next, page)
	}

	if after, ok := part["after"].([]any); ok && postsAfter {
		var got []any
		for _, record := range app.posts.rows {
			got = append(got, []any{record.Key, record.Get("title"), record.Get("slug"), record.Get("deleted_at")})
		}
		if !reflect.DeepEqual(normal(t, got), normal(t, after)) {
			raw, _ := json.Marshal(got)
			t.Errorf("posts after: got %s, want %v", raw, after)
		}
	}
}
