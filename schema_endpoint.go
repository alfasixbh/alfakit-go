package alfakit

import (
	"context"
	"net/http"
	"slices"

	"go.laravel.com/web"
)

// schemaValidateRequest is the body of `POST _alfakit/schema/validate`.
type schemaValidateRequest struct {
	Token     string         `json:"token"`
	Component string         `json:"component"`
	State     map[string]any `json:"state"`
	Step      string         `json:"step"`
}

// validateStep is `POST _alfakit/schema/validate`: validates the fields of one wizard step
// (`step` is the Step's key) of a create or edit page's form with the browser's state.
// Answers 204, a 404 for an unknown step, or the step's errors (a 422 for JSON requests).
// PHP: SchemaController::validate.
func (p *Panel) validateStep(r *web.Request) *web.Response {
	body, err := r.JSON[schemaValidateRequest]()
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	c, _, fail := p.openContext(r, body.Token)
	if fail != nil {
		return fail
	}
	req, fail := p.resolve(r, c.Resource)
	if fail != nil {
		return fail
	}
	state := body.State
	if state == nil {
		state = map[string]any{}
	}

	var scope *Scope
	switch c.Page {
	case "create":
		scope = req.scope.WithOperation(OperationCreate).WithState(state)
		if !Can(req.resource, AbilityCreate, scope) {
			return web.Abort(http.StatusForbidden)
		}
	case "edit":
		record, fail := findRecord(r, req.resource, c.Record)
		if fail != nil {
			return fail
		}
		scope = req.scope.WithOperation(OperationEdit).WithRecord(record).WithState(state)
		if !Can(req.resource, AbilityUpdate, scope) {
			return web.Abort(http.StatusForbidden)
		}
	default:
		return web.Abort(http.StatusNotFound)
	}

	form := req.resource.Form(scope)
	paths, found := stepStatePaths(Schemas(form.Components, scope, ""), body.Step)
	if !found {
		return web.Abortf(http.StatusNotFound, "Wizard step not found.")
	}
	invalid, err := form.ValidateOnly(r, state, scope, paths)
	if err == nil {
		err = scope.Err()
	}
	if err != nil {
		return web.Fail(err)
	}
	if len(invalid) > 0 {
		return web.InvalidErrors(invalid)
	}
	return web.NoContent()
}

// stepStatePaths are the state paths of the fields inside the Step with this key, in a
// rendered schema, and false when there is no such step.
func stepStatePaths(schemas []Map, step string) ([]string, bool) {
	var collect func(node Map, paths []string) []string
	collect = func(node Map, paths []string) []string {
		if path, ok := node["statePath"].(string); ok {
			paths = append(paths, path)
		}
		children, _ := node["schema"].([]Map)
		for _, child := range children {
			paths = collect(child, paths)
		}
		return paths
	}
	for _, node := range schemas {
		if node["type"] == "Step" && node["key"] == step {
			return collect(node, []string{}), true
		}
		children, _ := node["schema"].([]Map)
		if paths, ok := stepStatePaths(children, step); ok {
			return paths, true
		}
	}
	return nil, false
}

// ValidateOnly checks submitted data with the rules of the visible fields at these state
// paths only (a wizard step), the way [Form.Validate] does.
func (f *Form) ValidateOnly(ctx context.Context, data map[string]any, s *Scope, paths []string) (Errors, error) {
	input := cleanInput(data).(map[string]any)
	rules := map[string]FieldRules{}
	for _, field := range f.Fields(s) {
		path := field.StatePath()
		if !slices.Contains(paths, path) {
			continue
		}
		if n, ok := field.(normalizer); ok {
			if value, present := lookup(input, path); present {
				assign(input, path, n.normalize(value))
			}
		}
		rules[path] = field.Rules(s)
	}
	return ValidateIn(ctx, translatorOf(s), input, rules)
}
