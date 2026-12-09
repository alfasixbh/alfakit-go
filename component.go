package alfakit

import (
	"reflect"
	"strconv"
)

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

// SchemaContext is what a component is serialised for: the scope, the key generated from
// its place in the tree (`section-0`, `section-0.grid-1`), and what it inherits from its
// container (PHP's parent component): the parent's key and state path, `disabled()`,
// `inlineLabel()` and the heading level of sections. Fields use their state path as their key.
type SchemaContext struct {
	Scope *Scope
	// Key is the key generated from the component's type (kebab-cased) and Index.
	Key string
	// ParentKey is the parent component's key ("" at the root of a schema).
	ParentKey string
	// StatePath is the absolute state path children nest under (`statePath()`,
	// `relationship()`), "" for the root.
	StatePath string
	// Index is the component's position among its siblings of the same Go type.
	Index int
	// Disabled: the parent is disabled, so every child is.
	Disabled bool
	// InlineLabel: the parent shows its fields' labels inline.
	InlineLabel bool
	// SectionLevel is the heading level a section without its own gets here (0 means 2).
	SectionLevel int
	// Generated is a key the parent chose for a component without one (content slots:
	// `section-0::footer.0`); it wins over the generated one.
	Generated string
}

// GeneratedKey is the key PHP generates for a component of a kebab-cased class at this
// position: `section-0`, or `tabs-0.tab-1` inside a parent (HasKey::generateKey).
func (c *SchemaContext) GeneratedKey(kebab string) string {
	if c.Generated != "" {
		return c.Generated
	}
	key := kebab + "-" + strconv.Itoa(c.Index)
	parent := c.ParentKey
	if parent == "" {
		parent = c.StatePath
	}
	if parent != "" {
		return parent + "." + key
	}
	return key
}

// AbsolutePath is a state path relative to the container made absolute: `seo` → `meta.seo`.
func (c *SchemaContext) AbsolutePath(path string) string {
	if c.StatePath != "" {
		return c.StatePath + "." + path
	}
	return path
}

// Child is the context of the children of a component with this key: its own state path
// ("" to keep the container's), and whether it is disabled or shows labels inline.
func (c *SchemaContext) Child(key, statePath string, disabled, inlineLabel bool) *SchemaContext {
	if statePath == "" {
		statePath = c.StatePath
	}
	return &SchemaContext{
		Scope:        c.Scope,
		ParentKey:    key,
		StatePath:    statePath,
		Disabled:     disabled || c.Disabled,
		InlineLabel:  inlineLabel,
		SectionLevel: c.SectionLevel,
	}
}

// adopt applies what a field inherits from its container to its schema: the key and
// state path nested under the container's state path, and `disabled` / `inlineLabel` from
// the parent.
func (c *SchemaContext) adopt(m Map, isField bool) {
	if isField {
		if path, ok := m["statePath"].(string); ok && c.StatePath != "" {
			absolute := c.AbsolutePath(path)
			if m["key"] == path {
				m["key"] = absolute
			}
			m["statePath"] = absolute
		}
		if _, ok := m["inlineLabel"]; c.InlineLabel && !ok {
			m["inlineLabel"] = true
		}
	}
	if _, ok := m["disabled"]; c.Disabled && !ok {
		m["disabled"] = true
	}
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
	return SchemasIn(components, &SchemaContext{Scope: s, ParentKey: parentKey})
}

// SchemasIn serialises the visible components of a container (the context of its
// children, see [SchemaContext.Child]). Siblings are numbered per Go type, hidden ones
// included (as PHP does), so keys stay stable when one hides.
func SchemasIn(components []Component, container *SchemaContext) []Map {
	schemas := []Map{}
	counts := map[reflect.Type]int{}
	for _, component := range components {
		if component == nil {
			continue
		}
		class := reflect.TypeOf(component)
		index := counts[class]
		counts[class]++
		if !component.Visible(container.Scope) {
			continue
		}
		ctx := *container
		ctx.Index, ctx.Generated = index, ""
		ctx.Key = ctx.GeneratedKey(kebab(component.ComponentType()))
		m := component.ToSchema(&ctx)
		_, isField := component.(Field)
		ctx.adopt(m, isField)
		schemas = append(schemas, m)
	}
	return schemas
}

// Fields lists every visible field of a list of components, including those inside
// layout, in order. Fields inside a component with a state path (`statePath()`,
// `relationship()`) report their absolute state path (`meta.seo`).
func Fields(components []Component, s *Scope) []Field {
	var found []Field
	var walk func(component Component, base string, relationship bool)
	walk = func(component Component, base string, relationship bool) {
		if component == nil || !component.Visible(s) {
			return
		}
		if nester, ok := component.(stateNester); ok {
			if path, isRelationship := nester.nestedStatePath(); path != "" {
				base, relationship = joinPath(base, path), relationship || isRelationship
			}
		}
		if field, ok := component.(Field); ok {
			if base != "" {
				field = &nestedField{Field: field, path: joinPath(base, field.StatePath()), base: base, relationship: relationship}
			}
			found = append(found, field)
		}
		for _, child := range component.Children() {
			walk(child, base, relationship)
		}
	}
	for _, component := range components {
		walk(component, "", false)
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
