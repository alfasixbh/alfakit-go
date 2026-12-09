package generators

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/console"
)

// app is the application the commands write to: its root and Go module path.
type app struct {
	base   string
	module string
	c      *console.Console
}

// newApp reads the application at base; it needs go.mod (for the module path).
func newApp(base string, c *console.Console) (*app, error) {
	source, err := os.ReadFile(filepath.Join(base, "go.mod"))
	if err != nil {
		return nil, failf("no go.mod in %s: run the command from a Laravel Go application", base)
	}
	module := modulePath(string(source))
	if module == "" {
		return nil, failf("go.mod has no module line")
	}
	return &app{base: base, module: module, c: c}, nil
}

var moduleLine = regexp.MustCompile(`(?m)^module\s+(\S+)`)

// modulePath is the module path of a go.mod file.
func modulePath(goMod string) string {
	match := moduleLine.FindStringSubmatch(goMod)
	if match == nil {
		return ""
	}
	return strings.Trim(match[1], `"`)
}

// path is a path relative to the application's root.
func (a *app) path(relative string) string {
	return filepath.Join(a.base, filepath.FromSlash(relative))
}

// read returns a file of the application, and whether it exists.
func (a *app) read(relative string) (string, bool) {
	data, err := os.ReadFile(a.path(relative))
	return string(data), err == nil
}

// exists reports whether a file or directory of the application exists.
func (a *app) exists(relative string) bool {
	_, err := os.Stat(a.path(relative))
	return err == nil
}

// outcome is what happened to a file.
type outcome int

const (
	created outcome = iota
	overwritten
	updated
	unchanged
	skipped
)

// write creates relative with contents, formatting Go sources first. An existing file is
// kept unless force is set (then overwritten), and reported either way.
func (a *app) write(relative, contents string, force bool) (outcome, error) {
	if strings.HasSuffix(relative, ".go") {
		formatted, err := format.Source([]byte(contents))
		if err != nil {
			return skipped, fmt.Errorf("generated %s does not parse (a bug in AlfaKit's generators): %w", relative, err)
		}
		contents = string(formatted)
	}
	current, exists := a.read(relative)
	switch {
	case exists && current == contents:
		a.c.Linef("  %s: up to date", relative)
		return unchanged, nil
	case exists && !force:
		a.c.Warnf("%s already exists, skipping (use --force to overwrite).", relative)
		return skipped, nil
	}
	if err := os.MkdirAll(filepath.Dir(a.path(relative)), 0o755); err != nil {
		return skipped, err
	}
	if err := os.WriteFile(a.path(relative), []byte(contents), 0o644); err != nil {
		return skipped, err
	}
	if exists {
		a.c.Successf("Overwrote %s", relative)
		return overwritten, nil
	}
	a.c.Successf("Created %s", relative)
	return created, nil
}

// errNoAnchor is what an edit returns when it cannot find where its change goes; the hint
// says what to do by hand.
type errNoAnchor struct{ hint string }

func (e errNoAnchor) Error() string { return e.hint }

// edit changes an existing file: change returns the new contents, the same contents when
// the file already has the change, or an [errNoAnchor] with a hint (a warning, not a
// failure). Go sources are formatted after the change.
func (a *app) edit(relative string, change func(source string) (string, error)) (outcome, error) {
	current, exists := a.read(relative)
	if !exists {
		_, err := change("")
		var hint errNoAnchor
		if errors.As(err, &hint) {
			a.c.Warnf("%s not found: %s", relative, hint.hint)
		} else {
			a.c.Warnf("%s not found.", relative)
		}
		return skipped, nil
	}
	changed, err := change(current)
	var hint errNoAnchor
	if errors.As(err, &hint) {
		a.c.Warnf("Could not update %s automatically. %s", relative, hint.hint)
		return skipped, nil
	}
	if err != nil {
		return skipped, err
	}
	if strings.HasSuffix(relative, ".go") && changed != current {
		formatted, err := format.Source([]byte(changed))
		if err != nil {
			return skipped, fmt.Errorf("the change to %s does not parse (a bug in AlfaKit's generators): %w", relative, err)
		}
		changed = string(formatted)
	}
	if changed == current {
		a.c.Linef("  %s: up to date", relative)
		return unchanged, nil
	}
	if err := os.WriteFile(a.path(relative), []byte(changed), 0o644); err != nil {
		return skipped, err
	}
	a.c.Successf("Updated %s", relative)
	return updated, nil
}

// goFile is a parsed Go source of the application.
type goFile struct {
	relative string
	source   string
	fset     *token.FileSet
	file     *ast.File
}

// goFiles parses the .go files (not tests) of a directory of the application.
func (a *app) goFiles(dir string) []goFile {
	entries, err := os.ReadDir(a.path(dir))
	if err != nil {
		return nil
	}
	var files []goFile
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		relative := dir + "/" + name
		source, _ := a.read(relative)
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, relative, source, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		files = append(files, goFile{relative: relative, source: source, fset: fset, file: file})
	}
	return files
}

// allGoFiles is every .go source of the application outside node_modules, storage and
// hidden directories, with its contents.
func (a *app) allGoFiles() map[string]string {
	files := map[string]string{}
	_ = filepath.WalkDir(a.base, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := entry.Name()
		if entry.IsDir() && path != a.base && (name == "node_modules" || name == "storage" || name == "public" || strings.HasPrefix(name, ".")) {
			return filepath.SkipDir
		}
		if !entry.IsDir() && strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			data, err := os.ReadFile(path)
			if err == nil {
				relative, _ := filepath.Rel(a.base, path)
				files[filepath.ToSlash(relative)] = string(data)
			}
		}
		return nil
	})
	return files
}

// declarations are the top-level names declared in a package's files, each with its file.
func declarations(files []goFile) map[string]string {
	names := map[string]string{}
	for _, f := range files {
		for _, decl := range f.file.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				if decl.Recv == nil {
					names[decl.Name.Name] = f.relative
				}
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					switch spec := spec.(type) {
					case *ast.TypeSpec:
						names[spec.Name.Name] = f.relative
					case *ast.ValueSpec:
						for _, name := range spec.Names {
							names[name.Name] = f.relative
						}
					}
				}
			}
		}
	}
	return names
}

// clash returns an error when one of names is already declared in the package by a file
// other than the one being written.
func clash(files []goFile, writing string, names ...string) error {
	declared := declarations(files)
	for _, name := range names {
		if file, ok := declared[name]; ok && file != writing {
			return failf("%s already declares `%s`: pick another name", file, name)
		}
	}
	return nil
}

// methodOf finds the method name of the type typeName in a package's files.
func methodOf(files []goFile, typeName, name string) (goFile, *ast.FuncDecl, bool) {
	for _, f := range files {
		for _, decl := range f.file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 || fn.Name.Name != name {
				continue
			}
			if receiverType(fn.Recv.List[0].Type) == typeName {
				return f, fn, true
			}
		}
	}
	return goFile{}, nil, false
}

// receiverType is the type name of a method receiver (`T` or `*T`).
func receiverType(expr ast.Expr) string {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	if ident, ok := expr.(*ast.Ident); ok {
		return ident.Name
	}
	return ""
}

// typeDeclared reports whether a package's files declare the type name.
func typeDeclared(files []goFile, name string) bool {
	for _, f := range files {
		for _, decl := range f.file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.TYPE {
				continue
			}
			for _, spec := range gen.Specs {
				if spec.(*ast.TypeSpec).Name.Name == name {
					return true
				}
			}
		}
	}
	return false
}

// varValue finds the package-level variable name and returns its file and value.
func varValue(files []goFile, name string) (goFile, ast.Expr, bool) {
	for _, f := range files {
		for _, decl := range f.file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.VAR {
				continue
			}
			for _, spec := range gen.Specs {
				value := spec.(*ast.ValueSpec)
				for i, ident := range value.Names {
					if ident.Name == name && i < len(value.Values) {
						return f, value.Values[i], true
					}
				}
			}
		}
	}
	return goFile{}, nil, false
}

// chainRoot is the innermost call of a builder chain (`alfakit.NewPanel[U]("admin")` of
// `alfakit.NewPanel[U]("admin").Brand("A").Login()`).
func chainRoot(expr ast.Expr) (*ast.CallExpr, bool) {
	call, ok := expr.(*ast.CallExpr)
	for ok {
		selector, isSelector := call.Fun.(*ast.SelectorExpr)
		if !isSelector {
			return call, true
		}
		inner, isCall := selector.X.(*ast.CallExpr)
		if !isCall {
			return call, true
		}
		call = inner
	}
	return nil, false
}

// calledFunction is the selector name of a call (`NewPanel` of `alfakit.NewPanel[U](…)`).
func calledFunction(call *ast.CallExpr) string {
	fun := call.Fun
	switch index := fun.(type) {
	case *ast.IndexExpr:
		fun = index.X
	case *ast.IndexListExpr:
		fun = index.X
	}
	switch fun := fun.(type) {
	case *ast.SelectorExpr:
		return fun.Sel.Name
	case *ast.Ident:
		return fun.Name
	}
	return ""
}

// panelVar is a package-level `var X = alfakit.NewPanel[…]("id")…` of a panel package.
type panelVar struct {
	file  goFile
	name  string
	id    string
	value ast.Expr
}

// panelVars are the panels a package declares.
func panelVars(files []goFile) []panelVar {
	var panels []panelVar
	for _, f := range files {
		for _, decl := range f.file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.VAR {
				continue
			}
			for _, spec := range gen.Specs {
				value := spec.(*ast.ValueSpec)
				for i, ident := range value.Names {
					if i >= len(value.Values) {
						continue
					}
					root, ok := chainRoot(value.Values[i])
					if !ok || calledFunction(root) != "NewPanel" || len(root.Args) != 1 {
						continue
					}
					id := ""
					if literal, ok := root.Args[0].(*ast.BasicLit); ok && literal.Kind == token.STRING {
						id, _ = strconv.Unquote(literal.Value)
					}
					panels = append(panels, panelVar{file: f, name: ident.Name, id: id, value: value.Values[i]})
				}
			}
		}
	}
	return panels
}

// text is the source text of a node.
func (f goFile) text(node ast.Node) string {
	return f.source[f.fset.Position(node.Pos()).Offset:f.fset.Position(node.End()).Offset]
}

// appendToChain adds `.call` at the end of the builder chain expr of f, unless the chain
// already has it (compared without spaces).
func appendToChain(f goFile, expr ast.Expr, call string) (string, bool) {
	if strings.Contains(squash(f.text(expr)), squash("."+call)) {
		return f.source, false
	}
	end := f.fset.Position(expr.End()).Offset
	return f.source[:end] + ".\n\t" + call + f.source[end:], true
}

// squash removes white space, to compare code.
func squash(code string) string {
	return strings.Join(strings.Fields(code), "")
}

// addImport adds an import path to a Go source (after its last import), unless it has it.
func addImport(source, path string) (string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", source, parser.ImportsOnly|parser.ParseComments)
	if err != nil {
		return "", err
	}
	quoted := strconv.Quote(path)
	if slices.ContainsFunc(file.Imports, func(spec *ast.ImportSpec) bool { return spec.Path.Value == quoted }) {
		return source, nil
	}
	if len(file.Imports) == 0 {
		end := fset.Position(file.Name.End()).Offset
		return source[:end] + "\n\nimport " + quoted + "\n" + source[end:], nil
	}
	last := file.Imports[len(file.Imports)-1]
	end := fset.Position(last.End()).Offset
	// A single `import "x"` without parentheses becomes a block.
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if ok && gen.Tok == token.IMPORT && !gen.Lparen.IsValid() && gen.Specs[len(gen.Specs)-1] == last {
			start := fset.Position(gen.Pos()).Offset
			return source[:start] + "import (\n\t" + source[fset.Position(last.Pos()).Offset:end] + "\n\t" + quoted + "\n)" + source[end:], nil
		}
	}
	return source[:end] + "\n\t" + quoted + source[end:], nil
}

// insertBeforeLine inserts code (with the indentation of the line) before the line of
// offset in source.
func insertBeforeLine(source string, offset int, code string) string {
	start := strings.LastIndexByte(source[:offset], '\n') + 1
	indent := source[start:offset]
	if strings.TrimSpace(indent) != "" {
		indent = ""
	}
	return source[:start] + indent + code + "\n\n" + source[start:]
}

// render fills in a stub: Go templates with `[[` `]]` delimiters, so the stubs keep the
// `{{ }}` of the views they hold.
func render(stub string, data any) string {
	var out bytes.Buffer
	if err := stubTemplates.ExecuteTemplate(&out, stub, data); err != nil {
		panic("alfakit: the stub " + stub + " does not render: " + err.Error())
	}
	return out.String()
}
