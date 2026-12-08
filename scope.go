package alfakit

import (
	"context"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/web"
)

// Operation is what a form page or modal does with its record.
type Operation string

// The operations of a form.
const (
	OperationCreate Operation = "create"
	OperationEdit   Operation = "edit"
	OperationView   Operation = "view"
)

// PanelUser is the signed-in user as a panel shows it (name, email, avatar) and identifies
// it (Key).
type PanelUser struct {
	Key    any
	Name   string
	Email  string
	Avatar string
}

// KeyString is the user's key as the context token stores it.
func (u PanelUser) KeyString() string {
	return keyString(u.Key)
}

// Scope is what a schema is built and evaluated for: the panel, the signed-in user, the
// page's operation and record, and the form state. Resources build their form and table per
// request from a Scope, so PHP's closures (`fn (?Post $record) => …`) become ordinary code.
type Scope struct {
	// Panel is the panel's id.
	Panel string
	// User is the signed-in user.
	User PanelUser
	// Operation is the form's operation, or "" outside a form.
	Operation Operation
	// Record is the page's record, or nil.
	Record *Record
	// State is the form's current state (what the user typed), keyed by state path.
	State map[string]any
	// Request is the HTTP request, or nil outside one (tests).
	Request *web.Request
	// Clock is the current time outside a request (tests); requests read date.Now.
	Clock func() time.Time

	ctx    context.Context
	shared *scopeShared
}

// scopeShared is what copies of a scope share: the resource's data source (for relationship
// options) and the first error of a lazy load, which the page reports after building.
type scopeShared struct {
	source  DataSource
	err     error
	options map[string][]Option
}

// NewScope returns the scope of a panel and user.
func NewScope(panel string, user PanelUser) *Scope {
	return &Scope{Panel: panel, User: user, State: map[string]any{}, shared: &scopeShared{}}
}

// WithSource returns a copy of the scope whose relationship options come from source.
func (s *Scope) WithSource(source DataSource) *Scope {
	c := *s
	c.shared = &scopeShared{source: source}
	return &c
}

// Context is the request's context, the one given with WithContext, or a background
// context.
func (s *Scope) Context() context.Context {
	if s.Request != nil {
		return s.Request
	}
	if s.ctx != nil {
		return s.ctx
	}
	return context.Background()
}

// WithContext returns a copy of the scope whose queries run on ctx (outside a request).
func (s *Scope) WithContext(ctx context.Context) *Scope {
	c := *s
	c.ctx = ctx
	return &c
}

// Now is the current time: the request's application clock, Clock, or the system's.
func (s *Scope) Now() time.Time {
	switch {
	case s.Clock != nil:
		return s.Clock()
	case s.Request != nil:
		return date.Now(s.Request)
	}
	return time.Now()
}

// Fail records an error met while building a schema (a failed query); the page answers
// with it instead of the schema.
func (s *Scope) Fail(err error) {
	if s.shared == nil {
		s.shared = &scopeShared{}
	}
	if err != nil && s.shared.err == nil {
		s.shared.err = err
	}
}

// Err is the first error recorded with Fail.
func (s *Scope) Err() error {
	if s.shared == nil {
		return nil
	}
	return s.shared.err
}

// relationOptions loads (once per request) the options of a belongs-to relationship.
func (s *Scope) relationOptions(relation, titleAttribute string) []Option {
	if s.shared == nil {
		s.shared = &scopeShared{}
	}
	key := relation + "\x00" + titleAttribute
	if options, ok := s.shared.options[key]; ok {
		return options
	}
	source, ok := s.shared.source.(OptionsSource)
	if !ok {
		return nil
	}
	options, err := source.Options(s.Context(), OptionsQuery{Relation: relation, TitleAttribute: titleAttribute})
	if err != nil {
		s.Fail(err)
		return nil
	}
	if s.shared.options == nil {
		s.shared.options = map[string][]Option{}
	}
	s.shared.options[key] = options
	return options
}

// WithOperation returns a copy of the scope for an operation.
func (s *Scope) WithOperation(operation Operation) *Scope {
	c := *s
	c.Operation = operation
	return &c
}

// WithRecord returns a copy of the scope for a record.
func (s *Scope) WithRecord(record *Record) *Scope {
	c := *s
	c.Record = record
	return &c
}

// WithState returns a copy of the scope with a form state.
func (s *Scope) WithState(state map[string]any) *Scope {
	c := *s
	c.State = state
	return &c
}

// Get is a value of the form state by dotted path (`$get` in PHP), or nil.
func (s *Scope) Get(path string) any {
	value, _ := lookup(s.State, path)
	return value
}

// lookup walks a dotted path through maps and lists.
func lookup(root map[string]any, path string) (any, bool) {
	var current any = root
	for part := range strings.SplitSeq(path, ".") {
		switch node := current.(type) {
		case map[string]any:
			value, ok := node[part]
			if !ok {
				return nil, false
			}
			current = value
		case []any:
			index, err := strconv.Atoi(part)
			if err != nil || index < 0 || index >= len(node) {
				return nil, false
			}
			current = node[index]
		default:
			return nil, false
		}
	}
	return current, true
}

// assign sets a value at a dotted path, creating the maps on the way.
func assign(root map[string]any, path string, value any) {
	parts := strings.Split(path, ".")
	node := root
	for _, part := range parts[:len(parts)-1] {
		next, ok := node[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			node[part] = next
		}
		node = next
	}
	node[parts[len(parts)-1]] = value
}
