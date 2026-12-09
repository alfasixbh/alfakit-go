package alfakit

// Wizard shows its steps one after another; the renderer validates each step before the
// next with `POST _alfakit/schema/validate`. PHP: Schemas\Components\Wizard.
type Wizard struct {
	layoutBase[*Wizard]
	steps                    []*Step
	startStep                int
	skippable                bool
	submitActionLabel        string
	nextActionLabel          string
	previousActionLabel      string
	persistStepInQueryString string
	submitAction             *Action
	submitActionHTML         HTMLString
	modifyNextAction         func(a *Action) *Action
	modifyPreviousAction     func(a *Action) *Action
	completedIcon            string
}

// The wizard's default button labels.
const (
	wizardNext     = "Next"
	wizardPrevious = "Back"
)

// NewWizard returns a wizard of steps.
func NewWizard(steps ...*Step) *Wizard {
	c := &Wizard{steps: steps, startStep: 1}
	c.layoutBase = newLayoutBase(c)
	c.columnSpan, c.labelHidden = "full", true
	return c
}

// ComponentType is "Wizard".
func (c *Wizard) ComponentType() string { return "Wizard" }

// Steps sets the steps.
func (c *Wizard) Steps(steps ...*Step) *Wizard { c.steps = steps; return c }

// StartOnStep is the step shown first, from 1.
func (c *Wizard) StartOnStep(step int) *Wizard { c.startStep = step; return c }

// Skippable lets the user jump to any step.
func (c *Wizard) Skippable() *Wizard { c.skippable = true; return c }

// SubmitActionLabel is the label of the last step's submit button.
func (c *Wizard) SubmitActionLabel(label string) *Wizard { c.submitActionLabel = label; return c }

// NextActionLabel is the label of the "Next" button.
func (c *Wizard) NextActionLabel(label string) *Wizard { c.nextActionLabel = label; return c }

// PreviousActionLabel is the label of the "Back" button.
func (c *Wizard) PreviousActionLabel(label string) *Wizard {
	c.previousActionLabel = label
	return c
}

// PersistStepInQueryString keeps the current step in the URL's query string under key.
func (c *Wizard) PersistStepInQueryString(key string) *Wizard {
	c.persistStepInQueryString = key
	return c
}

// SubmitAction replaces the last step's submit button.
func (c *Wizard) SubmitAction(action *Action) *Wizard {
	c.submitAction, c.submitActionHTML = action, ""
	return c
}

// SubmitActionHTML replaces the last step's submit button with markup.
func (c *Wizard) SubmitActionHTML(markup HTMLString) *Wizard {
	c.submitAction, c.submitActionHTML = nil, markup
	return c
}

// NextAction customises the "Next" button: `NextAction(func(a *Action) *Action { return a.Icon("arrow-right") })`.
func (c *Wizard) NextAction(modify func(a *Action) *Action) *Wizard {
	c.modifyNextAction = modify
	return c
}

// PreviousAction customises the "Back" button.
func (c *Wizard) PreviousAction(modify func(a *Action) *Action) *Wizard {
	c.modifyPreviousAction = modify
	return c
}

// CompletedIcon is shown on completed steps.
func (c *Wizard) CompletedIcon(icon string) *Wizard { c.completedIcon = icon; return c }

// Children are the steps.
func (c *Wizard) Children() []Component {
	children := make([]Component, len(c.steps))
	for i, step := range c.steps {
		children[i] = step
	}
	return children
}

// navigationAction is the "next" or "previous" action, customised.
func navigationAction(name, label string, modify func(a *Action) *Action) *Action {
	action := NewAction(name).Label(label)
	if modify != nil {
		if modified := modify(action); modified != nil {
			action = modified
		}
	}
	return action
}

// ToSchema is the wizard in the schema contract.
func (c *Wizard) ToSchema(ctx *SchemaContext) Map {
	key := c.keyFor("wizard", ctx)
	inner := c.childContext(key, ctx)
	s := ctx.Scope
	steps := []Map{}
	for index, step := range c.steps {
		if step.Visible(s) {
			at := *inner
			at.Index = index
			steps = append(steps, step.ToSchema(&at))
		}
	}

	nextLabel, previousLabel := c.nextActionLabel, c.previousActionLabel
	if nextLabel == "" {
		nextLabel = wizardNext
	}
	if previousLabel == "" {
		previousLabel = wizardPrevious
	}
	next := navigationAction("next", nextLabel, c.modifyNextAction)
	previous := navigationAction("previous", previousLabel, c.modifyPreviousAction)
	navigation := func(action *Action, customised, outlined bool) any {
		if !customised {
			return nil
		}
		if !action.IsVisible(NewActionContext(s).WithRecord(s.Record)) {
			return false
		}
		m := action.ToSchema(NewActionContext(s))
		if _, ok := m["outlined"]; outlined && !ok {
			m["outlined"] = true
		}
		return m
	}

	props := Map{
		"startStep":                c.startStep,
		"skippable":                flag(c.skippable),
		"submitActionLabel":        nilIfEmpty(c.submitActionLabel),
		"submitActionHtml":         nilIfEmpty(string(c.submitActionHTML)),
		"nextActionLabel":          next.LabelText(),
		"previousActionLabel":      previous.LabelText(),
		"nextAction":               navigation(next, c.modifyNextAction != nil, false),
		"previousAction":           navigation(previous, c.modifyPreviousAction != nil, true),
		"completedIcon":            resolveIconOrNil(c.completedIcon),
		"persistStepInQueryString": nilIfEmpty(c.persistStepInQueryString),
	}
	if c.submitAction != nil && c.submitAction.IsVisible(NewActionContext(s).WithRecord(s.Record)) {
		props["submitAction"] = c.submitAction.ToSchema(NewActionContext(s))
	}
	if len(c.steps) > 0 {
		props["schema"] = steps
		props["columns"] = columnsOf(c.columns, Columns{"default": 1})
	}
	return c.render(layoutSpec{kind: "Wizard", kebab: "wizard", defaultColumns: Columns{"default": 1}}, key, ctx, props)
}

// Step is one step of a [Wizard]. PHP: Schemas\Components\Wizard\Step.
type Step struct {
	layoutBase[*Step]
	description   string
	icon          string
	completedIcon string
}

// NewStep returns a step with a label and its components.
func NewStep(label string, components ...Component) *Step {
	c := &Step{}
	c.layoutBase = newLayoutBase(c)
	c.label, c.columns, c.components = &label, Columns{"default": 1, "lg": 2}, components
	return c
}

// ComponentType is "Step".
func (c *Step) ComponentType() string { return "Step" }

// Schema sets the components (as `->schema([...])`).
func (c *Step) Schema(components ...Component) *Step { c.components = components; return c }

// Description is shown under the step's label.
func (c *Step) Description(text string) *Step { c.description = text; return c }

// Icon is the step's icon.
func (c *Step) Icon(icon string) *Step { c.icon = icon; return c }

// CompletedIcon is shown once the step is completed.
func (c *Step) CompletedIcon(icon string) *Step { c.completedIcon = icon; return c }

// StatePath nests the children's state under a path.
func (c *Step) StatePath(path string) *Step { return c.setStatePath(path) }

// Relationship nests the children under a singular relationship of the record.
func (c *Step) Relationship(name string) *Step { return c.setRelationship(name) }

// ToSchema is the step in the schema contract.
func (c *Step) ToSchema(ctx *SchemaContext) Map {
	return c.render(layoutSpec{kind: "Step", kebab: "step", defaultColumns: Columns{"default": 1}}, c.keyFor("step", ctx), ctx, Map{
		"description":   nilIfEmpty(c.description),
		"icon":          resolveIconOrNil(c.icon),
		"completedIcon": resolveIconOrNil(c.completedIcon),
	})
}

// resolveIconOrNil is the resolved icon, or nil for none.
func resolveIconOrNil(icon string) any {
	if icon == "" {
		return nil
	}
	return ResolveIcon(icon)
}
