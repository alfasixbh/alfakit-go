package alfakit

import "strconv"

// Component is a schema component: a field (it holds state) or a layout component (it
// arranges other components). Every component describes itself in AlfaKit's schema
// contract, the JSON the React, Vue and Svelte renderers read; the PHP package's
// `toSchema()` output is the reference (testdata/fixtures).
type Component interface {
	// ComponentType is the contract's `type` ("TextInput", "Section"). Generated keys are
	// made from it: the second Section of a form is `section-1`.
	ComponentType() string
	// ToSchema is the component in the schema contract.
	ToSchema(c *SchemaContext) Map
	// Children are the components inside this one (layout), in order; nil for a field.
	Children() []Component
	// Visible reports whether the component is shown for the scope (`hidden()` /
	// `visible()`). Hidden components are left out of the JSON, the state and validation.
	Visible(s *Scope) bool
}

// SchemaContext is what a component is serialised for: the scope, and the key generated
// from its place in the tree (`section-0`, `section-0.grid-1`). Fields use their state path
// as their key instead.
type SchemaContext struct {
	Scope *Scope
	Key   string
}

// Field is a component that holds a value of the form state.
type Field interface {
	Component
	// StatePath is the field's path in the form state: `title`, or `address.city`.
	StatePath() string
	// DefaultState is the value of a new record's form.
	DefaultState(s *Scope) any
	// Hydrate reads the field's value from a record, for an edit or view form.
	Hydrate(r *Record, s *Scope) any
	// Dehydrate is the value as it is saved, and false to leave it out (`dehydrated(false)`).
	Dehydrate(value any, s *Scope) (any, bool)
	// Rules are the field's validation rules for the scope.
	Rules(s *Scope) FieldRules
}

// Condition is a check on the scope, PHP's `fn (Get $get, ?Model $record) => …` closures.
type Condition func(s *Scope) bool

// Schemas serialises the visible components of a list, generating the keys of layout
// components from their type and their position among siblings of the same type, prefixed
// with the parent's key (PHP HasKey::generateKey).
func Schemas(components []Component, s *Scope, parentKey string) []Map {
	schemas := []Map{}
	counts := map[string]int{}
	for _, component := range components {
		if component == nil {
			continue
		}
		kind := kebab(component.ComponentType())
		index := counts[kind]
		counts[kind]++
		if !component.Visible(s) {
			continue
		}
		key := kind + "-" + strconv.Itoa(index)
		if parentKey != "" {
			key = parentKey + "." + key
		}
		schemas = append(schemas, component.ToSchema(&SchemaContext{Scope: s, Key: key}))
	}
	return schemas
}

// Fields lists every visible field of a list of components, including those inside
// layout, in order.
func Fields(components []Component, s *Scope) []Field {
	var found []Field
	var walk func(Component)
	walk = func(component Component) {
		if component == nil || !component.Visible(s) {
			return
		}
		if field, ok := component.(Field); ok {
			found = append(found, field)
		}
		for _, child := range component.Children() {
			walk(child)
		}
	}
	for _, component := range components {
		walk(component)
	}
	return found
}

// kebab is a type as a key part: "FusedGroup" → "fused-group".
func kebab(text string) string {
	out := make([]rune, 0, len(text)+4)
	for i, r := range text {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				out = append(out, '-')
			}
			r += 'a' - 'A'
		}
		out = append(out, r)
	}
	return string(out)
}
