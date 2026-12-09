package alfakit

import (
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/web"
)

// The tables' side of the panel's HTTP layer: the list page's state (query string and
// session), the internal endpoints the renderers call (`_alfakit/table/cell`,
// `_alfakit/table/reorder`, `_alfakit/table/columns`); bulk actions run on the action
// endpoint (endpoints.go) with the records the table selects. Every endpoint acts on the table its context token names (a resource's
// list page) and reads records through it, so a request reaches only records the table
// lists.

// tableRequest is the body of the table endpoints.
type tableRequest struct {
	Token      string `json:"token"`
	Component  string `json:"component"`
	Record     any    `json:"record"`
	Column     string `json:"column"`
	State      any    `json:"state"`
	Order      []any  `json:"order"`
	Columns    []any  `json:"columns"`
	TableQuery string `json:"tableQuery"`
}

// tableStateKeysOfQuery are the keys of a page's query string that are table state
// (PHP's TableQueryString).
var tableStateKeysOfQuery = []string{"sort", "direction", "search", "filters", "columnSearch", "columns", "perPage", "group", "groupDirection", "activeTab", "reordering", "view"}

// tableQuery is the table-state part of a page's query string (`tableQuery`).
func tableQuery(raw string) string {
	var kept []string
	for pair := range strings.SplitSeq(strings.TrimPrefix(raw, "?"), "&") {
		key, _, _ := strings.Cut(pair, "=")
		base, _, _ := strings.Cut(urlDecode(key), "[")
		name := base
		if i := strings.LastIndexByte(base, '_'); i > 0 {
			name = base[i+1:]
		}
		for _, state := range tableStateKeysOfQuery {
			if base == state || name == state {
				kept = append(kept, pair)
				break
			}
		}
	}
	return strings.Join(kept, "&")
}

// persistenceKey is the session key a table's state persists under.
func (p *Panel) persistenceKey(slug string, user PanelUser, table *Table) string {
	return "alfakit.tables." + p.id + "." + sha1Hex(strings.Join([]string{"", user.KeyString(), slug, table.identifier}, "|"))
}

// columnOrderKey is the session key of a table's column order.
func (p *Panel) columnOrderKey(slug string, user PanelUser, table *Table) string {
	return "alfakit.tables." + sha1Hex(strings.Join([]string{p.id, user.KeyString(), slug, table.identifier}, "|")) + ".columns"
}

// withColumnOrder gives a reorderable-columns table the user's stored order.
func (p *Panel) withColumnOrder(r *web.Request, slug string, user PanelUser, table *Table) *Table {
	if !table.reorderableColumns || !r.HasSession() {
		return table
	}
	if order, ok := r.Session().Value[[]string](p.columnOrderKey(slug, user, table)); ok {
		table.WithColumnOrder(order)
	}
	return table
}

// tableState is a list page's table state: the query string's, with what the session
// keeps.
func (p *Panel) tableState(r *web.Request, slug string, user PanelUser, table *Table) TableState {
	state := ParseTableState(r.URL.RawQuery, table.identifier)
	state.LoadDeferred = r.Header.Get("X-Inertia-Partial-Component") != ""
	if !table.PersistsState() || !r.HasSession() {
		return state
	}
	key := p.persistenceKey(slug, user, table)
	stored, _ := r.Session().Value[map[string]any](key)
	state, store := table.ApplyPersistedState(state, stored)
	if store != nil {
		r.Session().Put(key, store)
	}
	return state
}

// resolveTable opens a table request's token: the list page of a resource, its table.
func (p *Panel) resolveTable(r *web.Request, body tableRequest) (*pageRequest, *Table, *web.Response) {
	c, _, fail := p.openContext(r, body.Token)
	if fail != nil {
		return nil, nil, fail
	}
	// A resource's own list only: nested lists and relation managers have no table endpoints.
	if c.Page != "list" || c.Parent != nil || (body.Component != "" && body.Component != "table") {
		return nil, nil, web.Abort(http.StatusNotFound)
	}
	req, fail := p.resolve(r, c.Resource)
	if fail != nil {
		return nil, nil, fail
	}
	table := p.withColumnOrder(r, req.resource.Slug(), req.user, p.tableFor(req.resource, req.scope))
	return req, table, nil
}

// answered is an endpoint's answer: back for an Inertia visit, else JSON.
func (p *Panel) answered(r *web.Request, value any) *web.Response {
	if r.Header.Get("X-Inertia") != "" {
		return back(r, p.URL(""))
	}
	return web.JSON(value)
}

// tableCell is `POST _alfakit/table/cell` `{token, component, record, column, state,
// tableQuery}`: an inline edit (toggle, checkbox, text input and select columns). It
// answers `{state}`.
func (p *Panel) tableCell(r *web.Request) *web.Response {
	body, err := r.JSON[tableRequest]()
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	req, table, fail := p.resolveTable(r, body)
	if fail != nil {
		return fail
	}
	column, ok := table.Column(body.Column).(editableColumn)
	if !ok || column.IsHidden(req.scope) || !isScalar(body.Record) {
		return web.Abort(http.StatusNotFound)
	}
	source := req.resource.Source()
	records, err := table.RecordsByKeys(r, source, []any{body.Record})
	if err != nil {
		return web.Fail(err)
	}
	// Deleted rows are read-only: only records the table lists can be edited.
	var record *Record
	for _, found := range records {
		if found.Attributes["deleted_at"] == nil {
			record = found
		}
	}
	if record == nil {
		return web.Abort(http.StatusNotFound)
	}
	if !Can(req.resource, AbilityUpdate, req.scope.WithRecord(record)) {
		return web.Abort(http.StatusForbidden)
	}
	state, err := table.UpdateCell(r, source, req.scope, body.Column, record, body.State)
	if refused, ok := tableErrorOf(err); ok {
		if refused.Message != "" {
			return cellInvalid(refused.Message)
		}
		return web.Abort(refused.Status)
	}
	if err != nil {
		return web.Fail(err)
	}
	return p.answered(r, Map{"state": state})
}

func cellInvalid(message string) *web.Response {
	return web.JSON(Map{"message": message, "errors": Map{"state": []string{message}}}).WithStatus(http.StatusUnprocessableEntity)
}

// tableReorder is `POST _alfakit/table/reorder` `{token, component, order[], tableQuery}`:
// the new order of a reorderable table's records.
func (p *Panel) tableReorder(r *web.Request) *web.Response {
	body, err := r.JSON[tableRequest]()
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	req, table, fail := p.resolveTable(r, body)
	if fail != nil {
		return fail
	}
	if !table.IsReorderable() {
		return web.Abort(http.StatusNotFound)
	}
	if !Can(req.resource, AbilityUpdate, req.scope) {
		return web.Abort(http.StatusForbidden)
	}
	switch err := table.ReorderRecords(r, req.resource.Source(), body.Order); {
	case errors.Is(err, ErrRecordNotListed):
		return web.Abort(http.StatusNotFound)
	case err != nil:
		return web.Fail(err)
	}
	return p.answered(r, Map{"ok": true})
}

// tableColumns is `POST _alfakit/table/columns` `{token, component, columns[]}`: the
// user's column order, kept in the session.
func (p *Panel) tableColumns(r *web.Request) *web.Response {
	body, err := r.JSON[tableRequest]()
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	req, table, fail := p.resolveTable(r, body)
	if fail != nil {
		return fail
	}
	if !table.HasReorderableColumns() {
		return web.Abort(http.StatusNotFound)
	}
	order := table.SanitizeColumnOrder(req.scope, body.Columns)
	r.Session().Put(p.columnOrderKey(req.resource.Slug(), req.user, table), order)
	return p.answered(r, Map{"columns": order})
}
