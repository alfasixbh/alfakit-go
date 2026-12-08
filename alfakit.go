// Package alfakit is the server half of AlfaKit for Laravel Go: a proof of concept.
//
// It sends the schema contract the PHP package sends, so the published @alfakit/react renders
// it unchanged. Only what a list, create and edit page with a table and a form need is here;
// see README-ALFAKIT.md at the root of this app.
package alfakit

import (
	"strings"
	"unicode"
)

// Resource is a database table managed from the panel.
type Resource interface {
	Slug() string             // the URL segment, e.g. "posts"
	Table() string            // the database table
	ModelLabel() string       // e.g. "post"
	PluralModelLabel() string // e.g. "posts"
	Icon() string             // a Lucide icon name
	TitleColumn() string      // the column that names a record
	Columns() []Column
	Fields() []Field
}

// Panel is the panel: its path, brand and resources.
type Panel struct {
	ID        string
	Path      string
	Brand     string
	Resources []Resource
	PerPage   int
}

func (p *Panel) find(slug string) Resource {
	for _, resource := range p.Resources {
		if resource.Slug() == slug {
			return resource
		}
	}
	return nil
}

// URL is a path in the panel, e.g. "/admin/posts".
func (p *Panel) URL(path string) string {
	path = strings.TrimLeft(path, "/")
	if path == "" {
		return "/" + p.Path
	}
	return "/" + p.Path + "/" + path
}

func headline(text string) string {
	if text == "" {
		return text
	}
	runes := []rune(text)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}
