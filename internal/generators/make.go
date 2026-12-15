package generators

import (
	"context"
	"flag"
	"fmt"
	"go/ast"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
)

// MakeResource is `make:alfakit-resource NAME`: a resource in the panel's package,
// registered on the panel.
type MakeResource struct {
	panel, table, nested string
	generate, view       bool
	softDeletes, force   bool
}

func (*MakeResource) Name() string        { return "make:alfakit-resource" }
func (*MakeResource) Description() string { return "Create an AlfaKit resource" }

func (m *MakeResource) Flags(flags *flag.FlagSet) {
	flags.StringVar(&m.panel, "panel", "admin", "The panel's `id`")
	flags.StringVar(&m.table, "table", "", "The database `table` (default: the name in snake case, plural)")
	flags.BoolVar(&m.generate, "generate", false, "Generate the form fields, table columns and entries from the table's columns")
	flags.BoolVar(&m.view, "view", false, "Give the resource a view page with an infolist")
	flags.BoolVar(&m.softDeletes, "soft-deletes", false, "Show trashed records (default with --generate: when the table has deleted_at)")
	flags.StringVar(&m.nested, "nested", "", "Nest the resource under a `parent` resource (--nested=Post): /posts/{record}/comments")
	flags.BoolVar(&m.force, "force", false, "Overwrite the file if it exists")
}

func (*MakeResource) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "NAME", Description: "The record's name, such as Post or BlogPost", Required: true}}
}

func (m *MakeResource) Run(ctx context.Context, c *console.Console) error {
	return finish(c, m.run(ctx, c))
}

func (m *MakeResource) run(ctx context.Context, c *console.Console) error {
	n, ok := newNames(c.Args[0], "Resource")
	if !ok {
		return failf("`%s` can't be a resource name: use letters and digits, such as Post or BlogPost", c.Args[0])
	}
	a, err := appOf(ctx, c)
	if err != nil {
		return err
	}
	panel, files, ok := a.panelOf(m.panel)
	if !ok {
		return exit()
	}
	var parent *names
	if m.nested != "" {
		p, ok := newNames(m.nested, "Resource")
		if !ok {
			return failf("--nested: name the parent resource with letters and digits, such as --nested=Post")
		}
		parent = &p
	}

	table := m.table
	if table == "" {
		table = n.snakePlural()
	}
	typeName := n.studly + "Resource"
	source := n.camel + "Source"
	file := panel.file.relative[:strings.LastIndexByte(panel.file.relative, '/')+1] + n.snake + "_resource.go"
	if err := clash(files, file, typeName, source); err != nil {
		return err
	}

	data := resourceData{
		Package: panel.file.file.Name.Name, Type: typeName, Source: source, Table: table, Path: panel.path(),
		Slug: n.kebabPlural(), Label: n.label, Plural: n.plural, View: m.view,
		Fields:     "\t\t// alfakit.NewTextInput(\"name\").Required(),",
		Columns:    "\t\t// alfakit.NewTextColumn(\"name\").Searchable().Sortable(),",
		Entries:    "\t\t// alfakit.NewTextEntry(\"name\"),",
		TableChain: tableChain(m.softDeletes),
	}
	if m.softDeletes {
		data.SourceChain = ".\n\tSoftDeletes()"
	}
	relatedCasts := ""
	if m.generate {
		info, found, err := inspect(ctx, table)
		if err != nil {
			return err
		}
		if !found {
			return failf("the table `%s` doesn't exist: run `laravel migrate` first, or pass --table", table)
		}
		if m.softDeletes && !info.softDeletes() {
			c.Warnf("--soft-deletes: `%s` has no deleted_at column, so the resource is generated without it.", table)
		}
		showColumns(c, info)
		if parent != nil {
			// The parent's key is the route's record, not a field.
			info.columns = without(info.columns, parent.snake+"_id")
		}
		data.Fields = lines(mapColumns(formColumns(info), field), 2)
		data.Columns = lines(mapColumns(tableColumns(info), tableColumn), 2)
		data.Entries = lines(mapColumns(entryColumns(info), entry), 2)
		data.SourceChain = sourceChain(info)
		data.Title = info.titleAttribute()
		data.TableChain = generatedTableChain(info)
		relatedCasts = castChain(info, ".")
	}
	if parent != nil {
		parentType := a.resourceType(files, *parent)
		data.Parent, data.ParentLabel, data.ParentSlug = true, parent.label, a.resourceSlug(files, parentType, *parent)
	}

	if _, err := a.write(file, render("resource.go.stub", data), m.force); err != nil {
		return err
	}
	if err := a.register(panel, "Resource("+typeName+"{})", typeName+"{}"); err != nil {
		return err
	}
	if parent != nil {
		parentType := a.resourceType(a.goFiles(dirOf(file)), *parent)
		call := fmt.Sprintf("HasMany(%q, alfakit.NewTableSource(%q)%s, %q)", table, table, relatedCasts, parent.snake+"_id")
		if err := a.addToSource(dirOf(file), parentType, call, fmt.Sprintf("HasMany(%q", table)); err != nil {
			return err
		}
		c.Linef("  Open %s's %s at /%s/%s/{record}/%s (after `npm run build` and `laravel serve`).", withArticle(parent.label), n.plural, panel.path(), data.ParentSlug, data.Slug)
		return nil
	}
	c.Linef("  Open /%s/%s (after `npm run build` and `laravel serve`).", panel.path(), data.Slug)
	return nil
}

// resourceData fills in resource.go.stub.
type resourceData struct {
	Package, Type, Source, Table, Path, Slug, Label, Plural, Title string
	SourceChain, Fields, Columns, Entries, TableChain              string
	View, Parent                                                   bool
	ParentLabel, ParentSlug                                        string
}

// generatedTableChain is what a table generated from the database declares after its
// columns: its filters (relationships, booleans, trashed) and bulk actions.
func generatedTableChain(info tableInfo) string {
	chain := tableChain(info.softDeletes())
	found := filters(info, info.softDeletes())
	if !info.softDeletes() && len(found) > 0 {
		chain = ".\n\t\tFilters(\n" + lines(found, 3) + "\n\t\t)" + chain
	} else if len(found) > 1 {
		chain = strings.Replace(chain, ".\n\t\tFilters(alfakit.NewTrashedFilter())", ".\n\t\tFilters(\n"+lines(found, 3)+"\n\t\t)", 1)
	}
	return chain
}

// tableChain is what a generated table declares after its columns.
func tableChain(softDeletes bool) string {
	if softDeletes {
		return ".\n\t\tFilters(alfakit.NewTrashedFilter()).\n\t\tBulkActions(alfakit.NewDeleteBulkAction(), alfakit.NewRestoreBulkAction(), alfakit.NewForceDeleteBulkAction())"
	}
	return ".\n\t\tBulkActions(alfakit.NewDeleteBulkAction())"
}

func mapColumns(columns []column, code func(column) string) []string {
	out := make([]string, 0, len(columns))
	for _, c := range columns {
		out = append(out, code(c))
	}
	return out
}

func without(columns []column, name string) []column {
	out := columns[:0:0]
	for _, c := range columns {
		if c.name != name {
			out = append(out, c)
		}
	}
	return out
}

func dirOf(file string) string { return file[:strings.LastIndexByte(file, '/')] }

// showColumns prints what each column becomes.
func showColumns(c *console.Console, info tableInfo) {
	c.Infof("Table %s", info.table)
	rows := make([][]string, 0, len(info.columns))
	for _, col := range info.columns {
		becomes := string(col.kind)
		if col.relation != nil {
			becomes = fmt.Sprintf("relation %s (%s.%s)", col.relation.name, col.relation.table, col.relation.title)
		}
		nullable := "no"
		if col.nullable {
			nullable = "yes"
		}
		rows = append(rows, []string{col.name, col.typeName, becomes, nullable})
	}
	c.Table([]string{"Column", "Type", "Becomes", "Nullable"}, rows)
}

// resourceType is the type of a resource in a panel's package: `PostResource`, or the
// name as given (`Posts`) when that type exists instead.
func (a *app) resourceType(files []goFile, n names) string {
	if typeDeclared(files, n.studly+"Resource") {
		return n.studly + "Resource"
	}
	if typeDeclared(files, n.studly) {
		return n.studly
	}
	return n.studly + "Resource"
}

// resourceSlug is a resource's Slug(), or its name's plural slug.
func (a *app) resourceSlug(files []goFile, typeName string, n names) string {
	if _, fn, ok := methodOf(files, typeName, "Slug"); ok && len(fn.Body.List) == 1 {
		if ret, ok := fn.Body.List[0].(*ast.ReturnStmt); ok && len(ret.Results) == 1 {
			if slug, ok := quoted(ret.Results[0]); ok {
				return slug
			}
		}
	}
	return n.kebabPlural()
}

// addToSource adds a builder call (a relationship) to the TableSource a resource's Source()
// returns: a package variable or the expression itself.
func (a *app) addToSource(dir, typeName, call, marker string) error {
	hint := fmt.Sprintf("Declare the relationship on %s's source: `.%s`.", typeName, call)
	files := a.goFiles(dir)
	f, fn, ok := methodOf(files, typeName, "Source")
	if !ok || len(fn.Body.List) != 1 {
		a.c.Warn(hint)
		return nil
	}
	ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		a.c.Warn(hint)
		return nil
	}
	expr := ret.Results[0]
	if ident, ok := expr.(*ast.Ident); ok {
		f, expr, ok = varValue(files, ident.Name)
		if !ok {
			a.c.Warn(hint)
			return nil
		}
	}
	if root, ok := chainRoot(expr); !ok || calledFunction(root) != "NewTableSource" {
		a.c.Warn(hint)
		return nil
	}
	_, err := a.edit(f.relative, func(string) (string, error) {
		if strings.Contains(squash(f.text(expr)), squash(marker)) {
			return f.source, nil
		}
		updated, _ := appendToChain(f, expr, call)
		return updated, nil
	})
	return err
}

// MakePage is `make:alfakit-page NAME`: a custom page, registered on the panel.
type MakePage struct {
	panel string
	force bool
}

func (*MakePage) Name() string        { return "make:alfakit-page" }
func (*MakePage) Description() string { return "Create an AlfaKit custom page" }

func (m *MakePage) Flags(flags *flag.FlagSet) {
	flags.StringVar(&m.panel, "panel", "admin", "The panel's `id`")
	flags.BoolVar(&m.force, "force", false, "Overwrite the file if it exists")
}

func (*MakePage) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "NAME", Description: "The page's name, such as Reports", Required: true}}
}

func (m *MakePage) Run(ctx context.Context, c *console.Console) error {
	return finish(c, m.run(ctx, c))
}

func (m *MakePage) run(ctx context.Context, c *console.Console) error {
	n, ok := newNames(c.Args[0], "Page")
	if !ok {
		return failf("`%s` can't be a page name: use letters and digits, such as Reports", c.Args[0])
	}
	a, err := appOf(ctx, c)
	if err != nil {
		return err
	}
	panel, files, ok := a.panelOf(m.panel)
	if !ok {
		return exit()
	}
	typeName := n.studly + "Page"
	file := dirOf(panel.file.relative) + "/" + n.snake + "_page.go"
	if err := clash(files, file, typeName); err != nil {
		return err
	}
	slug := strings.ReplaceAll(n.snake, "_", "-")
	data := struct{ Package, Type, Path, Slug, Title string }{panel.file.file.Name.Name, typeName, panel.path(), slug, headline(n.label)}
	if _, err := a.write(file, render("page.go.stub", data), m.force); err != nil {
		return err
	}
	if err := a.register(panel, "Page("+typeName+"{})", typeName+"{}"); err != nil {
		return err
	}
	c.Linef("  Open /%s/%s (after `npm run build` and `laravel serve`).", panel.path(), slug)
	return nil
}

// MakeWidget is `make:alfakit-widget NAME`: a stats widget, shown on the panel's dashboard
// when the panel has none of its own.
type MakeWidget struct {
	panel string
	force bool
}

func (*MakeWidget) Name() string        { return "make:alfakit-widget" }
func (*MakeWidget) Description() string { return "Create an AlfaKit stats widget" }

func (m *MakeWidget) Flags(flags *flag.FlagSet) {
	flags.StringVar(&m.panel, "panel", "admin", "The panel's `id`")
	flags.BoolVar(&m.force, "force", false, "Overwrite the file if it exists")
}

func (*MakeWidget) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "NAME", Description: "The widget's name, such as StatsOverview", Required: true}}
}

func (m *MakeWidget) Run(ctx context.Context, c *console.Console) error {
	return finish(c, m.run(ctx, c))
}

func (m *MakeWidget) run(ctx context.Context, c *console.Console) error {
	n, ok := newNames(c.Args[0], "Widget")
	if !ok {
		return failf("`%s` can't be a widget name: use letters and digits, such as StatsOverview", c.Args[0])
	}
	a, err := appOf(ctx, c)
	if err != nil {
		return err
	}
	panel, files, ok := a.panelOf(m.panel)
	if !ok {
		return exit()
	}
	fn := n.camel + "Widget"
	file := dirOf(panel.file.relative) + "/" + n.snake + "_widget.go"
	if err := clash(files, file, fn); err != nil {
		return err
	}
	data := struct{ Package, Func, ID, Headline string }{panel.file.file.Name.Name, fn, strings.ReplaceAll(n.snake, "_", "-"), headline(n.label)}
	if _, err := a.write(file, render("widget.go.stub", data), m.force); err != nil {
		return err
	}
	chain := squash(panel.file.text(panel.value))
	if strings.Contains(chain, squash(fn+"()")) {
		// An earlier run (or the developer) put it on the panel already: nothing to do.
		c.Linef("  %s() is already on the panel.", fn)
		return nil
	}
	if strings.Contains(chain, ".Dashboard(") {
		c.Linef("  The panel sets its own dashboard: add %s() to its Widgets(…), or return it from a resource's HeaderWidgets.", fn)
		return nil
	}
	if err := a.register(panel, "Dashboard(alfakit.NewDashboard().Widgets("+fn+"()))", fn+"()"); err != nil {
		return err
	}
	c.Linef("  It shows on the dashboard at /%s.", panel.path())
	return nil
}

// MakeRelationManager is `make:alfakit-relation-manager RESOURCE RELATIONSHIP`: a manager of
// a resource's has-many relationship under its edit page.
type MakeRelationManager struct {
	panel, table, foreignKey string
	force                    bool
}

func (*MakeRelationManager) Name() string { return "make:alfakit-relation-manager" }
func (*MakeRelationManager) Description() string {
	return "Create an AlfaKit relation manager for a resource"
}

func (m *MakeRelationManager) Flags(flags *flag.FlagSet) {
	flags.StringVar(&m.panel, "panel", "admin", "The panel's `id`")
	flags.StringVar(&m.table, "table", "", "The related `table` (default: the relationship in snake case)")
	flags.StringVar(&m.foreignKey, "foreign-key", "", "The related table's `column` that holds the resource's key (default: post_id for Post)")
	flags.BoolVar(&m.force, "force", false, "Overwrite the file if it exists")
}

func (*MakeRelationManager) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "RESOURCE", Description: "The resource, such as Post or PostResource", Required: true},
		{Name: "RELATIONSHIP", Description: "The relationship, such as comments", Required: true},
	}
}

func (m *MakeRelationManager) Run(ctx context.Context, c *console.Console) error {
	return finish(c, m.run(ctx, c))
}

func (m *MakeRelationManager) run(ctx context.Context, c *console.Console) error {
	owner, ok := newNames(c.Args[0], "Resource")
	related, ok2 := newNames(c.Args[1], "")
	if !ok || !ok2 {
		return failf("use letters and digits for the resource and the relationship, such as `Post comments`")
	}
	a, err := appOf(ctx, c)
	if err != nil {
		return err
	}
	panel, files, ok := a.panelOf(m.panel)
	if !ok {
		return exit()
	}
	dir := dirOf(panel.file.relative)
	ownerType := a.resourceType(files, owner)
	if !typeDeclared(files, ownerType) {
		return failf("no %s in %s/: create it with `laravel make:alfakit-resource %s`", ownerType, dir, owner.studly)
	}
	relationship := related.snake
	table := m.table
	if table == "" {
		table = relationship
	}
	foreignKey := m.foreignKey
	if foreignKey == "" {
		foreignKey = owner.snake + "_id"
	}
	fn := owner.camel + related.studly + "RelationManager"
	file := dir + "/" + owner.snake + "_" + relationship + "_relation_manager.go"
	if err := clash(files, file, fn); err != nil {
		return err
	}
	// The manager's file declares Relations unless the resource has its own elsewhere.
	relationsIn := a.declaredIn(files, ownerType, "Relations")

	data := struct {
		Package, Func, Relationship, Table, ForeignKey, Label, Plural, TitleChain string
		Fields, Columns, ResourceLabel, ResourceType                              string
		Relations                                                                 bool
	}{
		Package: panel.file.file.Name.Name, Func: fn, Relationship: relationship, Table: table, ForeignKey: foreignKey,
		Label: singularLabel(relationship), Plural: strings.ReplaceAll(relationship, "_", " "), ResourceLabel: owner.label, ResourceType: ownerType,
		Relations: relationsIn == "" || relationsIn == file,
		Fields:    "\t\t\t\talfakit.NewTextInput(\"name\").Required(),",
		Columns:   "\t\t\t\talfakit.NewTextColumn(\"name\"),",
	}
	info, found, err := inspect(ctx, table)
	if err != nil {
		return err
	}
	relatedCasts := ""
	if found {
		relatedCasts = castChain(info, ".")
		info.columns = without(info.columns, foreignKey)
		data.Fields = lines(mapColumns(formColumns(info), field), 4)
		data.Columns = lines(mapColumns(tableColumns(info), tableColumn), 4)
		if title := info.titleAttribute(); title != "" {
			data.TitleChain = fmt.Sprintf(".\n\t\tRecordTitleAttribute(%q)", title)
		}
		for _, col := range info.columns {
			if col.relation != nil {
				// A belongs-to of the related table needs the related source's declaration.
				data.Fields = strings.ReplaceAll(data.Fields, field(col), fmt.Sprintf("alfakit.NewTextInput(%q).Integer()", col.name))
				data.Columns = strings.ReplaceAll(data.Columns, tableColumn(col), fmt.Sprintf("alfakit.NewTextColumn(%q)", col.name))
			}
		}
	} else {
		c.Warnf("The table `%s` doesn't exist yet: the manager gets an example field. Pass --table if it has another name.", table)
	}

	if _, err := a.write(file, render("relation_manager.go.stub", data), m.force); err != nil {
		return err
	}
	if !data.Relations {
		c.Warnf("%s already has a Relations method: add %s() to the managers it returns.", ownerType, fn)
	}
	call := fmt.Sprintf("HasMany(%q, alfakit.NewTableSource(%q)%s, %q)", relationship, table, relatedCasts, foreignKey)
	if err := a.addToSource(dir, ownerType, call, fmt.Sprintf("HasMany(%q", relationship)); err != nil {
		return err
	}
	c.Linef("  It shows under %s's edit page (after `npm run build` and `laravel serve`).", withArticle(owner.label))
	return nil
}

// declaredIn is the file that declares a type's method.
func (a *app) declaredIn(files []goFile, typeName, method string) string {
	f, _, ok := methodOf(files, typeName, method)
	if !ok {
		return ""
	}
	return f.relative
}

// singularLabel is a relationship's singular label: `blog_posts` → "blog post".
func singularLabel(relationship string) string {
	return strings.ReplaceAll(singular(relationship), "_", " ")
}

// exit ends a command that printed its own error.
func exit() error { return console.Exit(1) }
