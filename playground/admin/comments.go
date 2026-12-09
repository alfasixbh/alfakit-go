package admin

import (
	alfakit "github.com/alfasixbh/alfakit-go"
)

// Comments are a post's comments, nested under it: /admin/posts/{post}/comments.
type Comments struct{}

func (Comments) Slug() string                 { return "comments" }
func (Comments) ModelLabel() string           { return "comment" }
func (Comments) RecordTitleAttribute() string { return "body" }

// Parent nests the comments under the posts' `comments` relationship.
func (Comments) Parent() alfakit.ParentResource {
	return alfakit.ParentResource{Resource: "posts", Relationship: "comments"}
}

// Source is only used through the post's relationship.
func (Comments) Source() alfakit.DataSource { return alfakit.NewTableSource("comments") }

func (Comments) Form(*alfakit.Scope) *alfakit.Form {
	return alfakit.NewForm(alfakit.NewTextarea("body").Required().MaxLength(500))
}

func (Comments) Table(*alfakit.Scope) *alfakit.Table {
	return alfakit.NewTable(alfakit.NewTextColumn("body").Searchable(), alfakit.NewTextColumn("created_at").Sortable())
}
