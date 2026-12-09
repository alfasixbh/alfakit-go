package generators

import (
	"context"
	"errors"
	"flag"
	"net/mail"
	"os"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/schema"
)

// PasswordEnvironmentVariable gives make:alfakit-user a password for a run without prompts,
// kept off the command line (as PHP's ALFAKIT_USER_PASSWORD).
const PasswordEnvironmentVariable = "ALFAKIT_USER_PASSWORD"

// MakeUser is `make:alfakit-user`: a user of the users table who can sign in to a panel.
type MakeUser struct {
	name, email, password string
}

func (*MakeUser) Name() string        { return "make:alfakit-user" }
func (*MakeUser) Description() string { return "Create a user that can sign in to a panel" }

func (m *MakeUser) Flags(flags *flag.FlagSet) {
	flags.StringVar(&m.name, "name", "", "The user's `name`")
	flags.StringVar(&m.email, "email", "", "The user's `email` address")
	flags.StringVar(&m.password, "password", "", "The `password` (or set "+PasswordEnvironmentVariable+"; asked when neither is given)")
}

func (m *MakeUser) Run(ctx context.Context, c *console.Console) error {
	return finish(c, m.run(ctx, c))
}

func (m *MakeUser) run(ctx context.Context, c *console.Console) error {
	exists := func(email string) (bool, error) {
		return db.Table("users").WhereEq("email", email).Exists(ctx)
	}
	name := m.name
	if name == "" {
		answer, err := c.Ask(ctx, "Name", console.Required())
		if err != nil {
			return err
		}
		name = answer
	}
	email := m.email
	if email == "" {
		answer, err := c.Ask(ctx, "Email address", console.Required(), console.Validate(func(value string) error {
			if _, err := mail.ParseAddress(value); err != nil {
				return errors.New("Invalid email address.")
			}
			if taken, err := exists(value); err != nil || taken {
				return errors.New("A user with this email address already exists.")
			}
			return nil
		}))
		if err != nil {
			return err
		}
		email = answer
	}
	if _, err := mail.ParseAddress(email); err != nil {
		return failf("%q is not an email address", email)
	}
	taken, err := exists(email)
	if err != nil {
		return err
	}
	if taken {
		c.Errorf("A user with the email address %s already exists.", email)
		return exit()
	}
	password := m.password
	if password == "" {
		password = os.Getenv(PasswordEnvironmentVariable)
	}
	if password == "" {
		answer, err := c.Secret(ctx, "Password", console.Required())
		if err != nil {
			return err
		}
		password = answer
	}
	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return err
	}
	now := date.Now(ctx)
	values := db.Values{"name": name, "email": email, "password": hashed, "created_at": now, "updated_at": now}
	// Created from the console: the address is trusted, so a panel with EmailVerification()
	// doesn't send this user to the verification prompt.
	if verified, err := schema.HasColumn(ctx, "users", "email_verified_at"); err == nil && verified {
		values["email_verified_at"] = now
	}
	if err := db.Table("users").Insert(ctx, values); err != nil {
		return err
	}
	c.Successf("User %s created.", email)
	if a, err := appOf(ctx, c); err == nil {
		for _, dir := range a.dirsWith(a.allGoFiles(), "NewPanel[") {
			for _, p := range panelVars(a.goFiles(dir)) {
				c.Linef("  Sign in at /%s/login.", p.path())
			}
		}
	}
	return nil
}
