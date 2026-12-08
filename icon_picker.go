package alfakit

import (
	"context"
	"slices"
	"sort"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

// iconPickerInvalid is the message of an icon that is not offered.
const iconPickerInvalid = "The selected :attribute is not one of the available icons."

// IconPicker picks an icon name from the Lucide set (or Heroicon sets), searched on the
// server page by page. PHP: Forms\Components\IconPicker.
type IconPicker struct {
	fieldBase[*IconPicker]

	sets           []string
	searchable     bool
	gridColumns    int
	previewSize    string
	allowCustomSVG bool
	perPage        int
	allowedIcons   []string
	excludedIcons  []string
}

// NewIconPicker returns an icon picker for a state path.
func NewIconPicker(name string) *IconPicker {
	f := &IconPicker{searchable: true, gridColumns: 8, previewSize: "md", perPage: 120}
	f.fieldBase = newChoiceBase(f, name)
	return f
}

// ComponentType is "IconPicker".
func (f *IconPicker) ComponentType() string { return "IconPicker" }

// Sets are the icon sets offered: `lucide` (default), `heroicon-o`, `heroicon-s`,
// `heroicon-m`, `heroicon-c`.
func (f *IconPicker) Sets(sets ...string) *IconPicker { f.sets = sets; return f }

// Searchable(false) hides the search box.
func (f *IconPicker) Searchable(searchable bool) *IconPicker { f.searchable = searchable; return f }

// GridColumns is how many icons a row shows (1 to 16, default 8).
func (f *IconPicker) GridColumns(columns int) *IconPicker {
	f.gridColumns = min(max(columns, 1), 16)
	return f
}

// PreviewSize is `sm`, `md` (default) or `lg`.
func (f *IconPicker) PreviewSize(size string) *IconPicker {
	if size != "sm" && size != "lg" {
		size = "md"
	}
	f.previewSize = size
	return f
}

// AllowCustomSVG accepts pasted SVG markup.
func (f *IconPicker) AllowCustomSVG() *IconPicker { f.allowCustomSVG = true; return f }

// PerPage is how many icons a search page returns (1 to 500, default 120).
func (f *IconPicker) PerPage(count int) *IconPicker { f.perPage = min(max(count, 1), 500); return f }

// AllowedIcons limits the icons offered.
func (f *IconPicker) AllowedIcons(icons ...string) *IconPicker { f.allowedIcons = icons; return f }

// ExcludeIcons leaves icons out.
func (f *IconPicker) ExcludeIcons(icons ...string) *IconPicker { f.excludedIcons = icons; return f }

func isListableIconSet(set string) bool {
	return set == "lucide" || (len(set) == 10 && strings.HasPrefix(set, "heroicon-") && strings.Contains("osmc", set[9:]))
}

func iconSetLabel(set string) string {
	switch set {
	case "lucide":
		return "Lucide"
	case "heroicon-o":
		return "Heroicons (outline)"
	case "heroicon-s":
		return "Heroicons (solid)"
	case "heroicon-m":
		return "Heroicons (mini)"
	case "heroicon-c":
		return "Heroicons (micro)"
	}
	return set
}

// iconCatalog is a set's icons and their search keywords.
func iconCatalog(set string) [][2]string {
	if set == "lucide" {
		return lucideIcons
	}
	if isListableIconSet(set) {
		icons := make([][2]string, len(heroiconsTable))
		for i, row := range heroiconsTable {
			icons[i] = [2]string{set + "-" + row[0], ""}
		}
		return icons
	}
	return nil
}

func (f *IconPicker) resolvedSets() []string {
	sets := f.sets
	if sets == nil {
		sets = []string{"lucide"}
	}
	unique := []string{}
	for _, set := range sets {
		if isListableIconSet(set) && !slices.Contains(unique, set) {
			unique = append(unique, set)
		}
	}
	return unique
}

func (f *IconPicker) icons(only string) [][2]string {
	sets := f.resolvedSets()
	if only != "" && slices.Contains(sets, only) {
		sets = []string{only}
	}
	var icons [][2]string
	if f.allowedIcons != nil {
		var catalog [][2]string
		if len(sets) == 0 {
			catalog = iconCatalog("lucide")
		}
		for _, set := range sets {
			catalog = append(catalog, iconCatalog(set)...)
		}
		for _, name := range f.allowedIcons {
			index := slices.IndexFunc(catalog, func(row [2]string) bool { return row[0] == name })
			switch {
			case index >= 0:
				icons = append(icons, catalog[index])
			case only == "":
				icons = append(icons, [2]string{name, ""})
			}
		}
	} else {
		seen := map[string]bool{}
		for _, set := range sets {
			for _, icon := range iconCatalog(set) {
				if !seen[icon[0]] {
					seen[icon[0]] = true
					icons = append(icons, icon)
				}
			}
		}
	}
	return slices.DeleteFunc(icons, func(row [2]string) bool { return slices.Contains(f.excludedIcons, row[0]) })
}

func (f *IconPicker) isAllowed(value string) bool {
	if strings.HasPrefix(strings.TrimSpace(value), "<") {
		return f.allowCustomSVG
	}
	return slices.ContainsFunc(f.icons(""), func(row [2]string) bool { return row[0] == value })
}

// ToSchema is the icon picker in the schema contract.
func (f *IconPicker) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema("IconPicker", c.Scope)
	sets := []Map{}
	for _, set := range f.resolvedSets() {
		sets = append(sets, Map{"key": set, "label": iconSetLabel(set)})
	}
	m["sets"] = sets
	m["searchable"] = f.searchable
	m["gridColumns"] = f.gridColumns
	m["previewSize"] = f.previewSize
	putBool(m, "allowCustomSvg", f.allowCustomSVG)
	if value, ok := c.Scope.Get(f.StatePath()).(string); ok && value != "" {
		m["selected"] = Map{"value": value, "icon": ResolveIcon(value)}
	}
	return m
}

// SearchIcons is a page of the icons matching a search, for the options endpoint:
// `{icons: [{value, icon}], page, hasMore, total}`.
func (f *IconPicker) SearchIcons(search, set string, page int) Map {
	if !f.searchable {
		search = ""
	}
	values := searchIcons(f.icons(set), search, set)
	page = max(page, 1)
	icons := []Map{}
	for i := (page - 1) * f.perPage; i < len(values) && i < page*f.perPage; i++ {
		icons = append(icons, Map{"value": values[i], "icon": ResolveIcon(values[i])})
	}
	return Map{"icons": icons, "page": page, "hasMore": len(values) > page*f.perPage, "total": len(values)}
}

func searchIcons(icons [][2]string, search, prefix string) []string {
	term := strings.Join(strings.FieldsFunc(strings.ToLower(strings.TrimSpace(search)), func(r rune) bool {
		return r == ' ' || r == '_' || r == '\t'
	}), "-")
	term = strings.Trim(term, "-")
	if term == "" {
		values := make([]string, len(icons))
		for i, icon := range icons {
			values[i] = icon[0]
		}
		return values
	}
	type ranked struct {
		rank  int
		value string
	}
	var found []ranked
	for _, icon := range icons {
		value, keywords := icon[0], icon[1]
		name := value
		switch {
		case prefix != "" && strings.HasPrefix(value, prefix+"-"):
			name = value[len(prefix)+1:]
		case strings.HasPrefix(value, "lucide-"):
			name = value[len("lucide-"):]
		case strings.HasPrefix(value, "heroicon-") && len(value) > len("heroicon-")+2:
			name = value[len("heroicon-")+2:]
		}
		rank := -1
		switch {
		case name == term || value == term:
			rank = 0
		case keywords != "" && slices.Contains(strings.Split(keywords, " "), term):
			rank = 1
		case strings.HasPrefix(name, term) || strings.HasPrefix(value, term):
			rank = 2
		case strings.Contains("-"+name, "-"+term):
			rank = 3
		case strings.Contains(value, term):
			rank = 4
		case keywords != "" && strings.Contains(keywords, term):
			rank = 5
		}
		if rank >= 0 {
			found = append(found, ranked{rank, value})
		}
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].rank < found[j].rank })
	values := make([]string, len(found))
	for i, item := range found {
		values[i] = item.value
	}
	return values
}

// DefaultState is the default, or null.
func (f *IconPicker) DefaultState(*Scope) any { return f.baseDefault(nil) }

// Hydrate reads the record's value.
func (f *IconPicker) Hydrate(r *Record, _ *Scope) any { return r.Get(f.StatePath()) }

// Dehydrate saves the trimmed name, or null.
func (f *IconPicker) Dehydrate(value any, s *Scope) (any, bool) {
	if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
		return strings.TrimSpace(text), f.keep(s)
	}
	return nil, f.keep(s)
}

// Rules are `string`, and the icon must be offered.
func (f *IconPicker) Rules(s *Scope) FieldRules {
	return f.baseRules(s, NewRule("string", rule.String), Rule{Check: rule.Func(func(_ context.Context, field validation.Field) error {
		if value, ok := field.Value.(string); ok && value != "" && !f.isAllowed(value) {
			return &validation.Failure{Rule: "in", Message: iconPickerInvalid}
		}
		return nil
	})})
}
