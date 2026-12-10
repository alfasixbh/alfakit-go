package alfakit

import (
	"context"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

// Rule is one validation rule of a field: Laravel Go's rule, and the name PHP's rules list
// writes it as (`max:120`), which tests compare with the fixtures. A rule PHP lists under
// another path (a multiple select's `tags.*` items) has no name.
type Rule struct {
	Name  string
	Check validation.Rule
}

// NewRule names a Laravel Go rule: `alfakit.NewRule("alpha", rule.Alpha)`.
func NewRule(name string, check validation.Rule) Rule {
	return Rule{Name: name, Check: check}
}

// FieldRules are the rules of one field and the label its messages name it by.
type FieldRules struct {
	// Label is the field's label; messages use it in a sentence ("The title field …").
	Label string
	// Required is true for `required`, false for `nullable`.
	Required bool
	Rules    []Rule
	// Nested are the rules of paths under the field (`title.en`, `items.0.name`), by path
	// relative to it.
	Nested []NestedRules
	// OmitPresence leaves out `nullable` (a builder item's own `array` rule).
	OmitPresence bool
}

// NestedRules are the rules of a path under a field.
type NestedRules struct {
	Path  string
	Rules FieldRules
}

// Nest adds the rules of a path under the field.
func (r *FieldRules) Nest(path string, rules FieldRules) {
	r.Nested = append(r.Nested, NestedRules{Path: path, Rules: rules})
}

// Flatten is the field's rules and its nested rules by absolute path.
func (r FieldRules) Flatten(path string, into map[string]FieldRules) {
	own := r
	own.Nested = nil
	into[path] = own
	for _, nested := range r.Nested {
		nested.Rules.Flatten(path+"."+nested.Path, into)
	}
}

// Add appends rules; a named rule already there is not added twice.
func (r *FieldRules) Add(rules ...Rule) {
	for _, added := range rules {
		if added.Name != "" && r.Has(added.Name) {
			continue
		}
		r.Rules = append(r.Rules, added)
	}
}

// Has reports whether a rule of that name is there.
func (r FieldRules) Has(name string) bool {
	for _, existing := range r.Rules {
		if existing.Name == name {
			return true
		}
	}
	return false
}

// Names lists the rules as PHP's validator does: `["required", "string", "max:120"]`.
func (r FieldRules) Names() []string {
	names := []string{"nullable"}
	switch {
	case r.Required:
		names[0] = "required"
	case r.OmitPresence:
		names = names[:0]
	}
	for _, rule := range r.Rules {
		if rule.Name != "" {
			names = append(names, rule.Name)
		}
	}
	return names
}

func (r FieldRules) checks() []validation.Rule {
	var checks []validation.Rule
	if r.Required {
		checks = append(checks, rule.Required)
	}
	for _, rule := range r.Rules {
		if rule.Check != nil {
			checks = append(checks, rule.Check)
		}
	}
	return checks
}

// Errors are a form's validation errors: the messages of each failed state path, ordered
// by path.
type Errors = validation.Errors

// Validate checks data, keyed by state path (nested maps for dotted paths), against each
// field's rules with Laravel Go's validator, so messages are Laravel's own, in English.
// [ValidateIn] gives them in a language.
//
// Laravel Go validates structs. A form is described at runtime, so Validate builds a struct
// type for it with reflect.StructOf: one `any` field per state path, tagged with the path's
// JSON name, nested for dotted paths. The second result is a rule that could not run (such
// as a failed query), not invalid data.
func Validate(ctx context.Context, data map[string]any, rules map[string]FieldRules) (Errors, error) {
	return ValidateIn(ctx, Translator{}, data, rules)
}

// ValidateIn is [Validate] with Laravel's messages in the translator's language (the
// request's: `scope.Translator()`), as PHP reads them from the app's
// `lang/<locale>/validation.php`; a line the language lacks stays English. Fields are named
// by their labels.
func ValidateIn(ctx context.Context, t Translator, data map[string]any, rules map[string]FieldRules) (Errors, error) {
	paths := make([]string, 0, len(rules))
	for path, field := range rules {
		if field.Required || len(field.Rules) > 0 {
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 {
		return nil, nil
	}
	sort.Strings(paths)
	if data == nil {
		data = map[string]any{}
	}

	// A path with rules of its own and rules below it (a list and its items) is checked in
	// an earlier pass than its children: in one pass each path is a field of the generated
	// struct, either a value or a struct of children.
	var all Errors
	for len(paths) > 0 {
		var pass, rest []string
		for _, path := range paths {
			if hasDescendant(paths, path) {
				rest = append(rest, path)
			} else {
				pass = append(pass, path)
			}
		}
		failed, err := validatePass(ctx, t, data, rules, pass)
		if err != nil {
			return nil, err
		}
		all = append(all, failed...)
		paths = rest
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Field < all[j].Field })
	return all, nil
}

func hasDescendant(paths []string, path string) bool {
	for _, other := range paths {
		if strings.HasPrefix(other, path+".") {
			return true
		}
	}
	return false
}

func validatePass(ctx context.Context, t Translator, data map[string]any, rules map[string]FieldRules, paths []string) (Errors, error) {
	tree := buildTree(paths)
	target := reflect.New(tree.structType())
	tree.fill(target.Elem(), data)

	specs := make([]validation.FieldRules, 0, len(paths))
	for _, path := range paths {
		field := rules[path]
		specs = append(specs, fieldSpec{
			ptr:   tree.pointer(target.Elem(), strings.Split(path, ".")),
			rules: translateRules(t, field.checks()),
			label: forSentence(field.Label, t.Locale()),
		})
	}
	return validation.Validator{}.Validate(ctx, validation.Input{Target: target.Interface(), Data: data, Fields: specs})
}

// FirstMessages is each failed path's first message, as Inertia's forms show them.
func FirstMessages(errors Errors) map[string]string {
	messages := map[string]string{}
	for path, list := range errors.All() {
		if len(list) > 0 {
			messages[path] = list[0]
		}
	}
	return messages
}

type fieldSpec struct {
	ptr   any
	rules []validation.Rule
	label string
}

func (f fieldSpec) FieldSpec() (any, []validation.Rule, string, string) {
	return f.ptr, f.rules, f.label, ""
}

// node is a level of the generated struct: leaves are `any` fields, inner nodes structs.
type node struct {
	names    []string
	children map[string]*node
}

func buildTree(paths []string) *node {
	root := &node{children: map[string]*node{}}
	for _, path := range paths {
		current := root
		for part := range strings.SplitSeq(path, ".") {
			next, ok := current.children[part]
			if !ok {
				next = &node{children: map[string]*node{}}
				current.children[part] = next
				current.names = append(current.names, part)
			}
			current = next
		}
	}
	return root
}

func (n *node) structType() reflect.Type {
	fields := make([]reflect.StructField, 0, len(n.names))
	for i, name := range n.names {
		child := n.children[name]
		typ := reflect.TypeFor[any]()
		if len(child.names) > 0 {
			typ = child.structType()
		}
		fields = append(fields, reflect.StructField{
			Name: "F" + strconv.Itoa(i),
			Type: typ,
			Tag:  reflect.StructTag(`json:"` + strings.ReplaceAll(name, `"`, "") + `"`),
		})
	}
	return reflect.StructOf(fields)
}

func (n *node) fill(value reflect.Value, data map[string]any) {
	for i, name := range n.names {
		child := n.children[name]
		item, present := data[name]
		if !present {
			continue
		}
		if len(child.names) > 0 {
			switch nested := item.(type) {
			case map[string]any:
				child.fill(value.Field(i), nested)
			case []any:
				child.fill(value.Field(i), indexed(nested))
			}
			continue
		}
		if item != nil {
			value.Field(i).Set(reflect.ValueOf(item))
		}
	}
}

func (n *node) pointer(value reflect.Value, parts []string) any {
	for i, name := range n.names {
		if name != parts[0] {
			continue
		}
		if len(parts) == 1 {
			return value.Field(i).Addr().Interface()
		}
		return n.children[name].pointer(value.Field(i), parts[1:])
	}
	return nil
}

// indexed is a list as a map by index ("0", "1"…), for paths through list items.
func indexed(items []any) map[string]any {
	out := make(map[string]any, len(items))
	for i, item := range items {
		out[strconv.Itoa(i)] = item
	}
	return out
}
