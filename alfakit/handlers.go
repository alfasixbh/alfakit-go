package alfakit

import (
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/web"
)

const component = "Alfakit/Page"

// User is who the panel shows in its user menu.
type User struct {
	ID    int64
	Name  string
	Email string
}

// CurrentUser reads the signed-in user; the application sets it (it owns the user model).
var CurrentUser func(r *web.Request) *User

// Routes registers the panel's pages and internal endpoints, for signed-in users only.
func (p *Panel) Routes(route *routing.Router) {
	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Get(p.URL(""), p.dashboard)
		route.Post(p.URL("logout"), p.logout)
		route.Post(p.URL("_alfakit/actions"), p.action)
		route.Get(p.URL("_alfakit/actions/modal"), p.modal)
		route.Get(p.URL("{resource}"), p.list)
		route.Get(p.URL("{resource}/create"), p.create)
		route.Get(p.URL("{resource}/{record}/edit"), p.edit)
	})
}

// ---------------------------------------------------------------- pages

func (p *Panel) dashboard(*web.Request) *web.Response {
	if len(p.Resources) == 0 {
		return web.Abort(http.StatusNotFound)
	}
	return web.Redirect(p.URL(p.Resources[0].Slug()))
}

func (p *Panel) list(r *web.Request) *web.Response {
	resource := p.find(r.PathValue("resource"))
	if resource == nil {
		return web.Abort(http.StatusNotFound)
	}
	user := CurrentUser(r)
	query := r.URL.Query()
	columns := resource.Columns()

	search := strings.TrimSpace(query.Get("search"))
	// A column name from the request is used only when the resource declares it sortable.
	sort := ""
	if name := query.Get("sort"); name != "" {
		if i := slices.IndexFunc(columns, func(c Column) bool { return c.Sortable && c.Name == name }); i >= 0 {
			sort = columns[i].Name
		}
	}
	direction := "asc"
	if query.Get("direction") == "desc" {
		direction = "desc"
	}
	perPage := p.PerPage
	if perPage == 0 {
		perPage = 10
	}
	requested, _ := strconv.Atoi(query.Get("page"))

	rows := db.Table(resource.Table())
	if search != "" {
		rows = rows.WhereGroup(func(q *db.Query) *db.Query {
			for _, c := range columns {
				if c.Searchable {
					q = q.OrWhereLike(c.Name, "%"+escapeLike(search)+"%", false)
				}
			}
			return q
		})
	}

	total, err := rows.Count(r)
	if err != nil {
		return web.Fail(err)
	}
	lastPage := max(1, int(math.Ceil(float64(total)/float64(perPage))))
	page := min(max(requested, 1), lastPage)

	ordered := rows.OrderByDesc("id")
	if sort != "" {
		ordered = rows.OrderBy(sort)
		if direction == "desc" {
			ordered = rows.OrderByDesc(sort)
		}
	}
	found, err := rowsOf(r, ordered.Limit(perPage).Offset((page-1)*perPage))
	if err != nil {
		return web.Fail(err)
	}

	records := make([]map[string]any, 0, len(found))
	for _, row := range found {
		key := toInt(row["id"])
		cells := map[string]any{}
		for _, c := range columns {
			cells[c.Name] = map[string]any{"state": readText(row[c.Name])}
		}
		editURL := p.URL(fmt.Sprintf("%s/%d/edit", resource.Slug(), key))
		records = append(records, map[string]any{
			"key": key, "url": editURL, "cells": cells,
			"actions": []map[string]any{
				{"type": "Action", "name": "edit", "label": "Edit", "icon": "pencil", "iconPosition": "before", "color": "primary", "url": editURL, "record": key},
				{"type": "Action", "name": "delete", "label": "Delete", "icon": "trash-2", "iconPosition": "before", "color": "danger", "hasModal": true, "hasAction": true, "record": key},
			},
		})
	}

	from, to := 0, 0
	if total > 0 {
		from = (page-1)*perPage + 1
		to = from + len(records) - 1
	}

	columnSchemas, names := []map[string]any{}, []string{}
	searchable := false
	for _, c := range columns {
		columnSchemas = append(columnSchemas, c.schema())
		names = append(names, c.Name)
		searchable = searchable || c.Searchable
	}

	token, err := seal(r, pageContext{Resource: resource.Slug(), Page: "list", User: user.ID})
	if err != nil {
		return web.Fail(err)
	}

	plural := resource.PluralModelLabel()
	table := map[string]any{
		"key": "table", "component": "table", "type": "Table",
		"modelLabel": resource.ModelLabel(), "pluralModelLabel": plural,
		"columns": columnSchemas, "visibleColumns": names,
		"filtersLayout": "dropdown", "recordActionsPosition": "after-columns",
		"records":    records,
		"pagination": map[string]any{"currentPage": page, "lastPage": lastPage, "perPage": perPage, "total": total, "from": from, "to": to, "pageOptions": []int{perPage}},
		"searchable": searchable, "searchPlaceholder": "Search", "searchDebounce": 500,
		"emptyState": map[string]any{"heading": "No " + plural, "description": nil, "icon": "inbox", "actions": nil},
	}
	// The renderer reads its own state back: without `search` the box would empty itself.
	if search != "" {
		table["search"] = search
	}
	if sort != "" {
		table["sort"] = map[string]any{"column": sort, "direction": direction}
	}

	title := headline(plural)
	listURL := p.URL(resource.Slug())

	return p.render(r, user, map[string]any{
		"class": resource.Slug() + "/list", "layout": "app", "title": title, "heading": title,
		"breadcrumbs":   []map[string]any{{"label": title, "url": listURL}, {"label": "List"}},
		"headerActions": []map[string]any{{"type": "Action", "name": "create", "label": "New " + resource.ModelLabel(), "color": "primary", "variant": "button", "url": p.URL(resource.Slug() + "/create")}},
		"content":       []any{table},
		"token":         token,
	})
}

func (p *Panel) create(r *web.Request) *web.Response {
	resource := p.find(r.PathValue("resource"))
	if resource == nil {
		return web.Abort(http.StatusNotFound)
	}
	user := CurrentUser(r)

	state := map[string]any{}
	for _, f := range resource.Fields() {
		state[f.Name] = f.defaultState()
	}

	token, err := seal(r, pageContext{Resource: resource.Slug(), Page: "create", User: user.ID})
	if err != nil {
		return web.Fail(err)
	}

	title := "Create " + resource.ModelLabel()
	listURL := p.URL(resource.Slug())

	return p.render(r, user, map[string]any{
		"class": resource.Slug() + "/create", "layout": "app", "title": title, "heading": title,
		"breadcrumbs": []map[string]any{{"label": headline(resource.PluralModelLabel()), "url": listURL}, {"label": "Create"}},
		"content":     []any{form(resource, "create", state, "create", "Create", listURL)},
		"token":       token,
	})
}

func (p *Panel) edit(r *web.Request) *web.Response {
	resource := p.find(r.PathValue("resource"))
	record, err := r.PathInt("record")
	if resource == nil || err != nil {
		return web.Abort(http.StatusNotFound)
	}
	user := CurrentUser(r)

	row, ok := findRow(r, resource, record)
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	state := map[string]any{}
	for _, f := range resource.Fields() {
		if f.kind() == Bool {
			state[f.Name] = toInt(row[f.Name]) != 0
		} else {
			state[f.Name] = readText(row[f.Name])
		}
	}

	token, err := seal(r, pageContext{Resource: resource.Slug(), Page: "edit", Record: record, User: user.ID})
	if err != nil {
		return web.Fail(err)
	}

	name, _ := readText(row[resource.TitleColumn()]).(string)
	title := "Edit " + name
	listURL := p.URL(resource.Slug())

	return p.render(r, user, map[string]any{
		"class": resource.Slug() + "/edit", "layout": "app", "title": title, "heading": title,
		"breadcrumbs": []map[string]any{{"label": headline(resource.PluralModelLabel()), "url": listURL}, {"label": name}, {"label": "Edit"}},
		"content":     []any{form(resource, "edit", state, "save", "Save changes", listURL)},
		"token":       token,
		"record":      record,
	})
}

func form(resource Resource, operation string, state map[string]any, action, label, cancelURL string) map[string]any {
	components := []map[string]any{}
	for _, f := range resource.Fields() {
		components = append(components, f.schema())
	}

	return map[string]any{
		"type": "Form", "key": "form", "component": "form", "operation": operation,
		"components": components, "state": state,
		"columns": map[string]any{"default": 1, "lg": 2},
		"actions": []map[string]any{
			{"type": "Action", "name": action, "label": label, "color": "primary", "variant": "button", "hasAction": true, "keyBindings": []string{"mod+s"}},
			{"type": "Action", "name": "cancel", "label": "Cancel", "color": "gray", "variant": "button", "url": cancelURL},
		},
	}
}

func (p *Panel) render(r *web.Request, user *User, page map[string]any) *web.Response {
	return inertia.Render(component, inertia.Props{
		"alfakit":            p.shared(r.URL.RequestURI(), user),
		"page":               page,
		"alfakitAppearance":  "system",
		"alfakitSidebarOpen": nil,
	})
}

// shared is the `alfakit` prop: the panel as @alfakit/react reads it (PanelSchema).
func (p *Panel) shared(current string, user *User) map[string]any {
	items := []map[string]any{}
	path := strings.SplitN(current, "?", 2)[0]
	for _, resource := range p.Resources {
		u := p.URL(resource.Slug())
		items = append(items, map[string]any{
			"label": headline(resource.PluralModelLabel()), "icon": resource.Icon(), "url": u,
			"active": path == u || strings.HasPrefix(path, u+"/"),
		})
	}

	return map[string]any{
		"id": p.ID, "schemaContract": "1.0", "path": p.Path, "url": current, "brandName": p.Brand,
		"theme": map[string]any{
			"name": "alfakit", "attribute": "alfakit", "sidebar": "inset", "density": "comfortable", "radius": "0.625rem",
			"design": map[string]string{"layout": "sidebar", "nav": "soft", "header": "plain", "surfaces": "bordered", "inputs": "outline", "buttons": "rounded", "tables": "lined", "mobile": "drawer"},
		},
		"darkMode":                    map[string]bool{"enabled": true, "forced": false},
		"sidebarCollapsibleOnDesktop": true,
		"breadcrumbs":                 true,
		"navigation":                  []map[string]any{{"collapsible": true, "items": items}},
		"user":                        map[string]any{"id": user.ID, "name": user.Name, "email": user.Email, "avatar": nil},
		"userMenu":                    map[string]any{"items": []any{}, "logoutUrl": p.URL("logout")},
		"endpoints": map[string]string{
			"action": p.URL("_alfakit/actions"), "modal": p.URL("_alfakit/actions/modal"), "logout": p.URL("logout"),
			// Not served: @alfakit/react before 0.2.13 re-renders forever when these are missing.
			// The bell stays hidden without `databaseNotifications`, so nothing calls them.
			"notifications": p.URL("_alfakit/notifications"), "notificationsReadAll": p.URL("_alfakit/notifications/read-all"), "notificationsDestroyAll": p.URL("_alfakit/notifications/destroy-all"),
		},
		"auth":     map[string]any{"login": p.URL("login"), "register": nil, "passwordReset": nil},
		"flashKey": "alfakitNotifications",
		"localization": map[string]any{
			"code": "en", "tag": "en", "label": "English", "direction": "ltr", "fallbackLocale": "en",
			"firstDayOfWeek": 0, "currency": "USD", "timezone": "UTC", "switcher": false,
			"switcherPosition": "user-menu", "locales": []any{},
		},
		"csrf": "",
		// Every renderer string has an English default in the client.
		"translations": map[string]any{},
	}
}

// ---------------------------------------------------------------- internal endpoints

// action is `POST _alfakit/actions`: runs a page or row action, as an Inertia visit.
func (p *Panel) action(r *web.Request) *web.Response {
	body, err := r.JSON[map[string]any]()
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	user := CurrentUser(r)
	token, _ := body["token"].(string)
	c, status := open(r, token, user.ID)
	if status != 0 {
		return web.Abort(status)
	}
	resource := p.find(c.Resource)
	if resource == nil {
		return web.Abort(http.StatusNotFound)
	}
	action, _ := body["action"].(string)
	data, _ := body["data"].(map[string]any)

	switch {
	case c.Page == "create" && action == "create":
		values, invalid := validated(resource, data)
		if len(invalid) > 0 {
			return web.InvalidErrors(invalid)
		}
		now := time.Now().UTC()
		values["created_at"], values["updated_at"] = now, now
		id, err := db.Table(resource.Table()).InsertGetID(r, values)
		if err != nil {
			return web.Fail(err)
		}
		notify(r, action, "Created")
		return web.Redirect(p.URL(fmt.Sprintf("%s/%d/edit", resource.Slug(), id)))

	case c.Page == "edit" && action == "save" && c.Record != 0:
		values, invalid := validated(resource, data)
		if len(invalid) > 0 {
			return web.InvalidErrors(invalid)
		}
		values["updated_at"] = time.Now().UTC()
		if _, err := db.Table(resource.Table()).WhereEq("id", c.Record).Update(r, values); err != nil {
			return web.Fail(err)
		}
		notify(r, action, "Saved")
		return web.Back()

	case c.Page == "list" && action == "delete":
		// A row action names its record; the token only says which list it came from.
		record, ok := body["record"].(float64)
		if !ok {
			return web.Abort(http.StatusBadRequest)
		}
		if _, err := db.Table(resource.Table()).WhereEq("id", int64(record)).Delete(r); err != nil {
			return web.Fail(err)
		}
		notify(r, action, "Deleted")
		return web.Back()
	}

	return web.Abort(http.StatusNotFound)
}

// validated checks every field. The errors are keyed by state path, as the form shows them.
func validated(resource Resource, data map[string]any) (db.Values, validation.Errors) {
	values := db.Values{}
	var invalid validation.Errors
	for _, f := range resource.Fields() {
		value, message := f.validate(data[f.Name])
		if message != "" {
			invalid = append(invalid, validation.FieldError{Field: f.Name, Messages: []string{message}})
			continue
		}
		values[f.Name] = value
	}
	return values, invalid
}

// notify flashes the toast and the action result the next page carries in its `flash`.
func notify(r *web.Request, action, title string) {
	inertia.Flash(r, "alfakitNotifications", []map[string]any{{
		"id": strconv.FormatInt(time.Now().UnixNano(), 36), "title": title, "status": "success",
		"icon": "circle-check", "iconColor": "success", "duration": 6000, "format": "alfakit",
	}})
	inertia.Flash(r, "alfakitAction", map[string]any{"name": action, "status": "success", "closeModal": true})
}

// modal is `GET _alfakit/actions/modal`: the confirmation of a row's delete action.
func (p *Panel) modal(r *web.Request) *web.Response {
	query := r.URL.Query()
	c, status := open(r, query.Get("token"), CurrentUser(r).ID)
	if status != 0 {
		return web.Abort(status)
	}
	resource := p.find(c.Resource)
	record, err := strconv.ParseInt(query.Get("record"), 10, 64)
	if resource == nil || err != nil || c.Page != "list" || query.Get("action") != "delete" {
		return web.Abort(http.StatusNotFound)
	}
	row, ok := findRow(r, resource, record)
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	name, _ := readText(row[resource.TitleColumn()]).(string)

	return web.JSON(map[string]any{
		"name": "delete", "heading": "Delete " + name, "description": "Are you sure you would like to do this?",
		"icon": "trash-2", "iconColor": "danger", "width": "sm", "autofocus": true, "closeByClickingAway": true,
		"closeByEscaping": true, "closeButton": true, "submitLabel": "Delete", "cancelLabel": "Cancel",
		"submitColor": "danger", "requiresConfirmation": true, "record": record,
	})
}

func (p *Panel) logout(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	return web.Redirect(p.URL("login")).WithStatus(http.StatusSeeOther)
}

// ---------------------------------------------------------------- rows

func findRow(r *web.Request, resource Resource, id int64) (map[string]any, bool) {
	rows, err := rowsOf(r, db.Table(resource.Table()).WhereEq("id", id).Limit(1))
	if err != nil || len(rows) == 0 {
		return nil, false
	}
	return rows[0], true
}

// rowsOf runs a query and returns its rows as maps keyed by column name: a resource's columns
// are known only at runtime, so they can't be scanned into a struct.
func rowsOf(r *web.Request, query *db.Query) ([]map[string]any, error) {
	statement, args, err := query.ToSQL(r)
	if err != nil {
		return nil, err
	}
	rows, err := db.From(r).QueryContext(r, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	found := []map[string]any{}
	for rows.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, err
		}
		row := make(map[string]any, len(columns))
		for i, column := range columns {
			row[column] = values[i]
		}
		found = append(found, row)
	}

	return found, rows.Err()
}

func readText(value any) any {
	switch v := value.(type) {
	case nil:
		return nil
	case []byte:
		return string(v)
	case time.Time:
		return v.UTC().Format(time.RFC3339)
	default:
		return fmt.Sprint(v)
	}
}

func toInt(value any) int64 {
	switch v := value.(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case bool:
		if v {
			return 1
		}
	case float64:
		return int64(v)
	case []byte:
		n, _ := strconv.ParseInt(string(v), 10, 64)
		return n
	case string:
		n, _ := strconv.ParseInt(v, 10, 64)
		return n
	}
	return 0
}

func escapeLike(text string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(text)
}
