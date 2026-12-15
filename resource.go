package alfakit

// Resource is a kind of record managed from a panel: a list page (its table) and create and
// edit pages (its form). The form and table are built per request from the [Scope]
// (operation, record, user), so they can depend on them with ordinary code.
//
// A resource may also implement the optional interfaces below (PluralLabeled,
// NavigationIconed, NavigationGrouped, NavigationSorted, RecordTitled, Authorizer).
type Resource interface {
	// Slug is the URL segment: "posts".
	Slug() string
	// ModelLabel names one record: "post".
	ModelLabel() string
	// Source is where the records come from.
	Source() DataSource
	// Form is the create and edit form for the scope.
	Form(s *Scope) *Form
	// Table is the list page's table for the scope.
	Table(s *Scope) *Table
}

// PluralLabeled names several records ("posts"; default: the model label's plural).
type PluralLabeled interface {
	PluralModelLabel() string
}

// NavigationIconed sets the resource's icon in the navigation (a Lucide icon name; default
// "file-text").
type NavigationIconed interface {
	NavigationIcon() string
}

// NavigationGrouped puts the resource in a navigation group.
type NavigationGrouped interface {
	NavigationGroup() string
}

// NavigationSorted orders the resource in the navigation (lower first).
type NavigationSorted interface {
	NavigationSort() int
}

// RecordTitled names a record in headings and breadcrumbs by an attribute (default: its key).
type RecordTitled interface {
	RecordTitleAttribute() string
}

// Authorizer decides what the signed-in user may do (everything by default). The scope
// carries the user and, for View, Update and Delete, the record.
type Authorizer interface {
	Can(ability Ability, s *Scope) bool
}

// Ability is something a user may be allowed to do with a resource's records.
type Ability string

// The abilities a resource checks.
const (
	AbilityViewAny Ability = "viewAny"
	AbilityView    Ability = "view"
	AbilityCreate  Ability = "create"
	AbilityUpdate  Ability = "update"
	AbilityDelete  Ability = "delete"
	// AbilityRestore, AbilityForceDelete and AbilityReplicate are checked by the Restore,
	// ForceDelete and Replicate actions.
	AbilityRestore     Ability = "restore"
	AbilityForceDelete Ability = "forceDelete"
	AbilityReplicate   Ability = "replicate"
)

// needsRecord reports whether the ability is about one record (view, update, delete,
// restore, forceDelete, replicate), so an action that needs it has nothing to act on
// without a record.
func (a Ability) needsRecord() bool {
	switch a {
	case AbilityView, AbilityUpdate, AbilityDelete, AbilityRestore, AbilityForceDelete, AbilityReplicate:
		return true
	}
	return false
}

// HeaderActioned sets the header actions of a resource's pages (`list`, `create`,
// `edit`): by default the list has a "New …" button (CreateAction) and the others none.
// Build them for the scope; prebuilt actions read the resource from their context.
type HeaderActioned interface {
	HeaderActions(page string, s *Scope) []ActionItem
}

// WizardFormed marks a resource whose create (or edit) form is a wizard, as PHP's `HasWizard`
// on a CreateRecord page: the form block carries `wizard: true`, and the renderers show the
// page's form buttons (Create, Create & create another, Cancel; Save on edit) on the
// wizard's last step only. Return true for the operations whose form is a
// [Wizard] (`s.Operation` is OperationCreate or OperationEdit):
//
//	func (Orders) HasWizardForm(s *alfakit.Scope) bool { return s.Operation == alfakit.OperationCreate }
//
// Without it a Wizard inside the form keeps the page's buttons on every step, as in PHP.
type WizardFormed interface {
	HasWizardForm(s *Scope) bool
}

// wizardForm marks a page's form block as a wizard when the resource says so.
func wizardForm(resource Resource, block Map, s *Scope) Map {
	if formed, ok := resource.(WizardFormed); ok && formed.HasWizardForm(s) {
		block["wizard"] = true
	}
	return block
}

// headerActionsOf are a page's header actions.
func headerActionsOf(resource Resource, page string, s *Scope) []ActionItem {
	if actioned, ok := resource.(HeaderActioned); ok {
		return actioned.HeaderActions(page, s)
	}
	if page == "list" {
		return []ActionItem{NewCreateAction()}
	}
	return nil
}

// PluralModelLabelOf is the resource's plural label.
func PluralModelLabelOf(resource Resource) string {
	if labeled, ok := resource.(PluralLabeled); ok {
		return labeled.PluralModelLabel()
	}
	return Pluralize(resource.ModelLabel())
}

// Can reports whether the scope's user may do something with the resource.
func Can(resource Resource, ability Ability, s *Scope) bool {
	if authorizer, ok := resource.(Authorizer); ok {
		return authorizer.Can(ability, s)
	}
	return true
}

// RecordTitle names a record: its title attribute, or its key.
func RecordTitle(resource Resource, record *Record) string {
	if titled, ok := resource.(RecordTitled); ok {
		if title := record.Text(titled.RecordTitleAttribute()); title != "" {
			return title
		}
	}
	return record.KeyString()
}

func navigationIcon(resource Resource) string {
	if iconed, ok := resource.(NavigationIconed); ok {
		return iconed.NavigationIcon()
	}
	return "file-text"
}

func navigationGroup(resource Resource) string {
	if grouped, ok := resource.(NavigationGrouped); ok {
		return grouped.NavigationGroup()
	}
	return ""
}

func navigationSort(resource Resource) int {
	if sorted, ok := resource.(NavigationSorted); ok {
		return sorted.NavigationSort()
	}
	return 0
}
