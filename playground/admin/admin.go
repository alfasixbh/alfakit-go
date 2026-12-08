// Package admin is the application's panel, built with the AlfaKit proof of concept in ./alfakit.
package admin

import (
	"go.laravel.com/web"

	alfakit "github.com/alfasixbh/alfakit-go"
	"app/models"
)

// Panel is the /admin panel.
var Panel = &alfakit.Panel{
	ID: "admin", Path: "admin", Brand: "AlfaKit Go",
	Resources: []alfakit.Resource{Posts{}},
}

func init() {
	alfakit.CurrentUser = func(r *web.Request) *alfakit.User {
		user := models.CurrentUser(r)
		return &alfakit.User{ID: user.ID, Name: user.Name, Email: user.Email}
	}
}

// Posts is the posts table, managed at /admin/posts.
type Posts struct{}

func (Posts) Slug() string             { return "posts" }
func (Posts) Table() string            { return "posts" }
func (Posts) ModelLabel() string       { return "post" }
func (Posts) PluralModelLabel() string { return "posts" }
func (Posts) Icon() string             { return "file-text" }
func (Posts) TitleColumn() string      { return "title" }

func (Posts) Columns() []alfakit.Column {
	return []alfakit.Column{
		alfakit.TextColumn("title", "Title").MarkSortable().MarkSearchable(),
		alfakit.TextColumn("status", "Status").MarkSortable(),
		alfakit.TextColumn("updated_at", "Updated at").MarkSortable(),
	}
}

func (Posts) Fields() []alfakit.Field {
	return []alfakit.Field{
		alfakit.TextInput("title", "Title").MarkRequired().Max(120),
		alfakit.Textarea("body", "Body"),
		alfakit.Select("status", "Status",
			alfakit.Option{Value: "draft", Label: "Draft"},
			alfakit.Option{Value: "review", Label: "Review"},
			alfakit.Option{Value: "published", Label: "Published"},
		).MarkRequired(),
		alfakit.Toggle("is_featured", "Is featured"),
	}
}
