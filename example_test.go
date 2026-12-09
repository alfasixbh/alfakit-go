package alfakit_test

import (
	"fmt"
	"sort"
	"strconv"

	alfakit "github.com/alfasixbh/alfakit-go"
	laravel "go.laravel.com"
)

// User is an application's user: Laravel Go's auth.Authenticatable, and HasPanelUser for the
// name, email and avatar the panel shows.
type User struct {
	ID       int64
	Name     string
	Email    string
	Password string
}

func (u User) AuthIdentifier() string    { return strconv.FormatInt(u.ID, 10) }
func (u User) AuthPassword() string      { return u.Password }
func (u User) AuthRememberToken() string { return "" }

func (u *User) PanelUser() alfakit.PanelUser {
	return alfakit.PanelUser{Key: u.ID, Name: u.Name, Email: u.Email}
}

var posts = alfakit.NewTableSource("posts")

// PostResource manages the posts table at /admin/posts.
type PostResource struct{}

func (PostResource) Slug() string               { return "posts" }
func (PostResource) ModelLabel() string         { return "Post" }
func (PostResource) PluralModelLabel() string   { return "Posts" }
func (PostResource) Source() alfakit.DataSource { return posts }

func (PostResource) Form(s *alfakit.Scope) *alfakit.Form {
	return alfakit.NewForm(
		alfakit.NewTextInput("title").Required().MaxLength(255),
		alfakit.NewSelect("status").Options(
			alfakit.Option{Value: "draft", Label: "Draft"},
			alfakit.Option{Value: "published", Label: "Published"},
		).Required(),
		alfakit.NewTextarea("body"),
	)
}

func (PostResource) Table(s *alfakit.Scope) *alfakit.Table {
	return alfakit.NewTable(
		alfakit.NewTextColumn("title").Searchable().Sortable(),
		alfakit.NewTextColumn("status").Badge(),
	).Paginated(10, 25, 50)
}

// A panel for the application's users, with a sign-in page and one resource. Register its
// routes in routes.Web with Panel.Routes(route).
func ExampleNewPanel() {
	panel := alfakit.NewPanel[User]("admin").
		Brand("Acme").
		RootView("alfakit").
		Login().
		Resource(PostResource{})

	fmt.Println(panel.ID(), panel.URL("posts"))
	// Output: admin /admin/posts
}

// A form's fields validate with Laravel Go's rules; Rules lists them in Laravel's notation.
func ExampleNewForm() {
	scope := alfakit.NewScope("admin", alfakit.PanelUser{Key: int64(1)}).WithOperation(alfakit.OperationCreate)
	form := PostResource{}.Form(scope)

	rules := form.Rules(scope)
	paths := make([]string, 0, len(rules))
	for path := range rules {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		fmt.Println(path, rules[path].Names())
	}
	// Output:
	// body [nullable string]
	// status [required in:"draft","published"]
	// title [required string max:255]
}

// Package gives an application AlfaKit's commands (alfakit:install, make:alfakit-resource, …):
// list it in laravel.Options.Packages in bootstrap/app.go.
func ExamplePackage() {
	options := laravel.Options{
		Packages: []laravel.Package{alfakit.Package()},
	}
	fmt.Println(len(options.Packages))
	// Output: 1
}
