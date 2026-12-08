package alfakit

import (
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
)

// StateUpdate is what an AfterStateUpdated callback works with: the field's new and old
// value, Get and Set on the form state (paths relative to the field's container, like PHP's
// `$get` / `$set`; a leading `/` makes a path absolute), and the scope.
type StateUpdate struct {
	// Scope is the scope the form was built for (operation, record, user).
	Scope *Scope
	// Path is the updated field's state path.
	Path string
	// Old is the value before the change.
	Old any

	state     map[string]any
	container string
}

func newStateUpdate(state map[string]any, s *Scope, path string, old any) *StateUpdate {
	container := ""
	if i := strings.LastIndexByte(path, '.'); i >= 0 {
		container = path[:i]
	}
	return &StateUpdate{Scope: s, Path: path, Old: old, state: state, container: container}
}

func (u *StateUpdate) absolute(path string) string {
	if rest, ok := strings.CutPrefix(path, "/"); ok {
		return rest
	}
	if u.container == "" {
		return path
	}
	return u.container + "." + path
}

// State is the field's new value (`$state`).
func (u *StateUpdate) State() any {
	value, _ := lookup(u.state, u.Path)
	return value
}

// Text is the field's new value as text ("" for null).
func (u *StateUpdate) Text() string {
	text, _ := textOf(u.State())
	return text
}

// Get is a value next to the field (`$get('slug')`).
func (u *StateUpdate) Get(path string) any {
	value, _ := lookup(u.state, u.absolute(path))
	return value
}

// Set changes a value next to the field (`$set('slug', …)`).
func (u *StateUpdate) Set(path string, value any) {
	setPath(u.state, u.absolute(path), value)
}

// setPath sets a value at a dotted path, creating maps on the way; list items are set by
// index (`items.0.name`).
func setPath(root map[string]any, path string, value any) {
	first, rest, nested := strings.Cut(path, ".")
	if !nested {
		root[first] = value
		return
	}
	child := root[first]
	root[first] = setIn(child, rest, value)
}

func setIn(target any, path string, value any) any {
	first, rest, nested := strings.Cut(path, ".")
	switch node := target.(type) {
	case []any:
		index, err := strconv.Atoi(first)
		if err != nil || index < 0 || index >= len(node) {
			return node
		}
		if !nested {
			node[index] = value
		} else {
			node[index] = setIn(node[index], rest, value)
		}
		return node
	case map[string]any:
		if !nested {
			node[first] = value
		} else {
			node[first] = setIn(node[first], rest, value)
		}
		return node
	}
	node := map[string]any{}
	if !nested {
		node[first] = value
	} else {
		node[first] = setIn(nil, rest, value)
	}
	return node
}

// forgetPath removes the value at a dotted path.
func forgetPath(root map[string]any, path string) {
	i := strings.LastIndexByte(path, '.')
	if i < 0 {
		delete(root, path)
		return
	}
	if parent, ok := lookup(root, path[:i]); ok {
		if node, ok := parent.(map[string]any); ok {
			delete(node, path[i+1:])
		}
	}
}

// cloneState copies a state deeply (maps and lists), so callbacks can change it freely.
func cloneState(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			out[key] = cloneState(item)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = cloneState(item)
		}
		return out
	}
	return value
}

// Now is the current time: the application's clock in a request (tests travel with it),
// the system's outside one.
func (s *Scope) Now() time.Time {
	if s.Request != nil {
		return date.Now(s.Request)
	}
	return time.Now()
}

// Slug is text as a URL slug: "Hello World" → "hello-world" (Laravel's Str::slug).
func Slug(text string) string { return slug(text) }
