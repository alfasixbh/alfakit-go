package alfakit

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/web"
)

// ErrHalt stops an action quietly: the modal stays open (PHP `$action->halt()`).
var ErrHalt = errors.New("alfakit: the action was halted")

// ErrCancel stops an action and closes its modal (PHP `$action->cancel()`).
var ErrCancel = errors.New("alfakit: the action was cancelled")

// Download is a file a handler sends: the browser downloads it.
type Download struct {
	Name        string
	ContentType string
	Body        []byte
}

type replacement struct {
	name      string
	arguments map[string]any
}

// ActionCall is what an action's handler and hooks receive.
type ActionCall struct {
	// Scope is the request's scope (user, operation, the page's record, the form state).
	Scope *Scope
	// Record is the record of a row action, or of the page; nil otherwise.
	Record *Record
	// Data is the modal form's validated (and mutated) data; the raw state in
	// BeforeFormValidated.
	Data map[string]any
	// Source is the owner's data source (nil without an owner).
	Source DataSource
	// Arguments are the action's arguments and the request's.
	Arguments map[string]any
	// Records are the selected rows of a bulk action.
	Records []*Record
	// MountedData is the parents' modal form state of a nested action, outermost first.
	MountedData []map[string]any
	// Owner is the resource, table or relation manager the action belongs to, or nil.
	Owner *ActionOwner
	// Request is the HTTP request, or nil outside one (tests).
	Request *web.Request
	// Notifications are the toasts the next page shows.
	Notifications *Notifications

	action   *Action
	redirect string
	download *Download
	replace  *replacement
	fill     map[string]any
	failures []string
	// files are the modal form's file moves, committed when the action succeeds.
	files *FileChanges
}

func newActionCall(action *Action, c *ActionContext, notifications *Notifications, r *web.Request) *ActionCall {
	call := &ActionCall{
		Scope: c.Scope, Record: c.Record, Data: map[string]any{}, Arguments: maps.Clone(c.Arguments),
		Owner: c.Owner, Request: r, Notifications: notifications, action: action,
	}
	if c.Owner != nil {
		call.Source = c.Owner.Source
	}
	if call.Arguments == nil {
		call.Arguments = map[string]any{}
	}
	return call
}

// Context is the request's context.
func (c *ActionCall) Context() context.Context {
	if c.Request != nil {
		return c.Request
	}
	return c.Scope.Context()
}

// report hands an error the action recovered from to the application's error reporting.
func (c *ActionCall) report(err error) {
	if c.Request != nil {
		c.Request.Report(err)
	}
}

// Notify sends a toast.
func (c *ActionCall) Notify(n *Notification) { c.Notifications.Send(n) }

// Redirect goes to a URL after the action ran.
func (c *ActionCall) Redirect(url string) { c.redirect = url }

// Download sends a file: the browser downloads it.
func (c *ActionCall) Download(name, contentType string, body []byte) {
	c.download = &Download{Name: name, ContentType: contentType, Body: body}
}

// ReplaceMountedAction opens another action (a sibling) with arguments when this one finishes.
func (c *ActionCall) ReplaceMountedAction(name string, arguments map[string]any) {
	c.replace = &replacement{name: name, arguments: arguments}
}

// Fill fills the modal's form (in MountUsing).
func (c *ActionCall) Fill(data map[string]any) { c.fill = data }

// Halt stops the action: `return result, call.Halt()`.
func (c *ActionCall) Halt() error { return ErrHalt }

// Cancel stops the action and closes its modal.
func (c *ActionCall) Cancel() error { return ErrCancel }

// SendSuccessNotification sends the action's success notification.
func (c *ActionCall) SendSuccessNotification() {
	if n := c.action.successNotificationFor(c.Scope); n != nil {
		c.Notify(n)
	}
}

// SendFailureNotification sends the action's failure notification.
func (c *ActionCall) SendFailureNotification() {
	switch {
	case c.action.failureNotification != nil:
		c.Notify(c.action.failureNotification)
	case c.action.failureTitle != "":
		c.Notify(NewNotification().Danger().Title(c.action.failureTitle))
	}
}

// ReportBulkProcessingFailure records that a bulk action could not process a record: the
// toast says how many failed (the first message is its body).
func (c *ActionCall) ReportBulkProcessingFailure(message string) {
	c.failures = append(c.failures, message)
}

// ActionContext is the context the action runs in.
func (c *ActionCall) ActionContext() *ActionContext {
	return &ActionContext{Scope: c.Scope, Record: c.Record, Arguments: c.Arguments, Owner: c.Owner}
}

func (a *Action) successNotificationFor(s *Scope) *Notification {
	if a.successNotification != nil {
		return a.successNotification
	}
	if a.successTitle != "" {
		return NewNotification().Success().Title(translatePhrase(s, a.successTitle))
	}
	return nil
}

// RunRequest is what a request asks of an action: the modal form's data, the arguments,
// the password, the parents' form state and the selected records.
type RunRequest struct {
	Data        map[string]any
	Arguments   map[string]any
	Password    *string
	MountedData []map[string]any
	Records     []*Record
}

// RunEnv is what running needs from the request: the request itself (session, password,
// rate limits; nil in tests), a key for rate limits, and the toasts.
type RunEnv struct {
	Request *web.Request
	// RateLimitKey identifies the user and the action's place (`panel|resource|page|user`).
	RateLimitKey  string
	Notifications *Notifications
}

// RunStatus is how a run ended.
type RunStatus string

// The ways a run ends.
const (
	RunSuccess   RunStatus = "success"
	RunHalted    RunStatus = "halted"
	RunCancelled RunStatus = "cancelled"
	// RunInvalid: the form (or the password) was invalid; the outcome's Errors say why.
	RunInvalid RunStatus = "invalid"
)

// RunOutcome is the result of running an action, which the endpoint turns into a response.
type RunOutcome struct {
	Name   string
	Status RunStatus
	Errors validation.Errors
	// Redirect is where to go (the handler's own redirect or the success URL); "" for back.
	Redirect string
	// RedirectsItself: the handler redirected; the page it lands on still gets the result.
	RedirectsItself     bool
	CloseModal          bool
	DeselectRecords     *bool
	CancelParentActions any
	Download            *Download
	Result              any

	replace *replacement
}

func stopped(name string, status RunStatus) *RunOutcome {
	return &RunOutcome{Name: name, Status: status}
}

func invalid(name string, errors validation.Errors) *RunOutcome {
	return &RunOutcome{Name: name, Status: RunInvalid, Errors: errors}
}

// ActionFlash is the `alfakitAction` flash of the page the browser lands on (nil when
// invalid), with the endpoint's resolved replacement and download link.
func (o *RunOutcome) ActionFlash(replace Map, download string) Map {
	if o.Status == RunInvalid {
		return nil
	}
	flash := Map{"name": o.Name, "status": string(o.Status)}
	if o.Status != RunSuccess {
		return flash
	}
	flash["closeModal"] = replace != nil || o.CloseModal
	if o.DeselectRecords != nil {
		flash["deselectRecords"] = *o.DeselectRecords
	}
	putValue(flash, "cancelParentActions", o.CancelParentActions)
	if replace != nil {
		flash["replaceMountedAction"] = replace
	}
	putString(flash, "download", download)
	return flash
}

// PasswordConfirmedAt is the session key of the last password confirmation (Laravel's).
const PasswordConfirmedAt = "auth.password_confirmed_at"

// defaultPasswordTimeout is Laravel's `auth.password_timeout`: three hours.
const defaultPasswordTimeout = 3 * time.Hour

// passwordConfirmationRequired reports whether the action needs the password now (not
// confirmed recently enough in this session).
func passwordConfirmationRequired(a *Action, r *web.Request) bool {
	if !a.passwordRequired {
		return false
	}
	if r == nil || !r.HasSession() {
		return true
	}
	timeout := defaultPasswordTimeout
	if a.passwordMinutes > 0 {
		timeout = time.Duration(a.passwordMinutes) * time.Minute
	}
	text, ok := textOf(r.Session().Get(PasswordConfirmedAt))
	confirmed, err := strconv.ParseFloat(text, 64)
	return !ok || err != nil || date.Now(r).Sub(time.Unix(int64(confirmed), 0)) > timeout
}

func passwordError(message string) validation.Errors {
	return validation.Errors{{Field: PasswordConfirmationInput, Messages: []string{message}}}
}

// confirmPassword checks the password of RequiresPasswordConfirmation: errors, or nil.
func confirmPassword(a *Action, s *Scope, request RunRequest, env RunEnv) (validation.Errors, error) {
	r := env.Request
	if !passwordConfirmationRequired(a, r) {
		return nil, nil
	}
	if r == nil {
		return passwordError(textPasswordIncorrect(s)), nil
	}
	key := "alfakit-password-confirmation:" + env.RateLimitKey
	limit := rate.PerMinute(5)
	if _, err := rate.Check(r, key, limit); err != nil {
		var tooMany *rate.TooManyAttemptsError
		if errors.As(err, &tooMany) {
			return passwordError(textPasswordThrottled(s, waitSeconds(tooMany))), nil
		}
		return nil, err
	}
	if request.Password == nil || *request.Password == "" || !auth.CheckPassword(r, *request.Password) {
		if err := rate.Hit(r, key, limit); err != nil {
			return nil, err
		}
		return passwordError(textPasswordIncorrect(s)), nil
	}
	if err := rate.Clear(r, key); err != nil {
		return nil, err
	}
	if r.HasSession() {
		r.Session().Put(PasswordConfirmedAt, date.Now(r).Unix())
	}
	return nil, nil
}

func waitSeconds(err *rate.TooManyAttemptsError) int64 {
	return int64(max((err.RetryAfter+time.Second-1)/time.Second, 1))
}

// mountedState is the modal form's state when it opens: MountUsing, FillForm, the record
// (changed by MutateRecordDataUsing) or the fields' defaults. The error is MountUsing's.
func mountedState(a *Action, form *Form, c *ActionContext, notifications *Notifications, r *web.Request) (map[string]any, error) {
	scope := c.Scope
	if c.Record != nil {
		scope = scope.WithRecord(c.Record)
	}
	defaults := form.DefaultState(scope)
	switch {
	case a.mountUsing != nil:
		call := newActionCall(a, c, notifications, r)
		if err := a.mountUsing(call); err != nil {
			return nil, err
		}
		maps.Copy(defaults, call.fill)
		return defaults, nil
	case a.fillForm != nil:
		maps.Copy(defaults, a.fillForm(c))
		return defaults, nil
	case c.Record != nil:
		record := c.Record
		if a.mutateRecord != nil {
			record = NewRecord(record.Key, a.mutateRecord(maps.Clone(record.Attributes)))
		}
		return form.StateOf(record, scope), nil
	}
	return defaults, nil
}

func runHooks(hooks []ActionHook, call *ActionCall) error {
	for _, hook := range hooks {
		if err := hook(call); err != nil {
			return err
		}
	}
	return nil
}

// interrupted turns a handler's or hook's error into an outcome, or keeps it as a failure.
func interrupted(name string, err error) (*RunOutcome, error) {
	var input *web.InputError
	switch {
	case errors.Is(err, ErrHalt):
		return stopped(name, RunHalted), nil
	case errors.Is(err, ErrCancel):
		return stopped(name, RunCancelled), nil
	case errors.As(err, &input):
		return invalid(name, input.Fields), nil
	}
	return nil, err
}

func forbidden() error { return &web.Error{Status: http.StatusForbidden} }

// ExecuteAction runs the last action of a chain (the mounted actions, root first) in a
// context, as PHP's `Action::execute()` and the action endpoint do: authorisation, password
// confirmation, rate limit, the form's state and hooks, validation, the handler and the
// notifications. A request error (403, a failed query) is returned as the error.
func ExecuteAction(chain []*Action, c *ActionContext, request RunRequest, env RunEnv) (*RunOutcome, error) {
	if len(chain) == 0 {
		return nil, &web.Error{Status: http.StatusNotFound}
	}
	if env.Notifications == nil {
		env.Notifications = &Notifications{}
	}
	action := chain[len(chain)-1]
	name := action.name
	c = action.contextFor(c)
	arguments := maps.Clone(action.arguments)
	if arguments == nil {
		arguments = map[string]any{}
	}
	maps.Copy(arguments, request.Arguments)
	c = c.WithArguments(arguments)

	if !action.IsAuthorized(c) {
		if action.sendsAuthorizationNotification(c) {
			env.Notifications.Send(NewNotification().Danger().Title(action.authorizationMessageFor(c)))
			return stopped(name, RunHalted), nil
		}
		return nil, forbidden()
	}
	if action.IsHidden(c) || action.IsDisabled(c) {
		return nil, forbidden()
	}
	// An action inside a modal is only usable while every action it was opened from is.
	if !ancestorsAllow(chain, c) {
		return nil, forbidden()
	}

	// A bulk action runs only on the selected records the user may change.
	records, skipped := request.Records, 0
	if action.bulk && action.ability != "" && c.Owner != nil && c.Owner.Can != nil {
		records = nil
		for _, record := range request.Records {
			if c.Owner.Can(action.ability, c.Scope.WithRecord(record)) {
				records = append(records, record)
			} else {
				skipped++
			}
		}
	}

	failed, err := confirmPassword(action, c.Scope, request, env)
	if err != nil {
		return nil, err
	}
	if failed != nil {
		return invalid(name, failed), nil
	}

	var limit rate.Limit
	limitKey := ""
	if action.rateLimitMax > 0 && env.Request != nil {
		names := make([]string, len(chain))
		for i, a := range chain {
			names[i] = a.name
		}
		limit = rate.Per(action.rateLimitMax, time.Duration(action.rateLimitSeconds)*time.Second)
		limitKey = "alfakit-action:" + env.RateLimitKey + "|" + strings.Join(names, PathSeparator)
		if _, err := rate.Check(env.Request, limitKey, limit); err != nil {
			var tooMany *rate.TooManyAttemptsError
			if !errors.As(err, &tooMany) {
				return nil, err
			}
			title := action.rateLimitedTitle
			if title == "" {
				title = translatePhrase(c.Scope, textRateLimited)
			}
			env.Notifications.Send(NewNotification().Danger().Title(title).Body(textRateLimitedBody(c.Scope, waitSeconds(tooMany))))
			return stopped(name, RunHalted), nil
		}
	}

	call := newActionCall(action, c, env.Notifications, env.Request)
	call.Records = records
	call.MountedData = request.MountedData

	form := action.resolveForm(c)
	if form != nil {
		state := request.Data
		if !action.HasModal(c) {
			state, err = mountedState(action, form, c, env.Notifications, env.Request)
			if err != nil {
				return interrupted(name, err)
			}
		}
		if state == nil {
			state = map[string]any{}
		}
		scope := call.Scope
		if c.Record != nil {
			scope = scope.WithRecord(c.Record)
		}
		call.Data = state
		call.Scope = scope.WithState(state)
		if err := runHooks(action.beforeFormValidated, call); err != nil {
			return interrupted(name, err)
		}
		// Fields the browser did not send take the action's own record's values (none for a
		// create action), never the page's record a relation manager's scope carries.
		values, errs, files, err := form.ValidateForSave(call.Context(), state, call.Scope.WithRecord(c.Record))
		call.files = files
		if err == nil {
			err = call.Scope.Err()
		}
		if err != nil {
			return nil, err
		}
		if len(errs) > 0 {
			return invalid(name, errs), nil
		}
		call.Data = values
		if err := runHooks(action.afterFormValidated, call); err != nil {
			return interrupted(name, err)
		}
		if action.mutateFormData != nil {
			call.Data = action.mutateFormData(call.Data)
		}
	}

	if limitKey != "" {
		if err := rate.Hit(env.Request, limitKey, limit); err != nil {
			return nil, err
		}
	}

	sentBefore := env.Notifications.Count()
	var result ActionResult
	err = runHooks(action.before, call)
	if err == nil && action.handler != nil {
		result, err = action.handler(call)
	}
	if isConstraintViolation(err) {
		// The database refused the write (a NOT NULL column a replica left out, a duplicate
		// on a unique index): the user gets a danger toast instead of a 500; no after hooks,
		// file moves or redirect. A form's modal stays open (halted) so the input can be
		// fixed; a confirmation closes (cancelled), as the NOT NULL dissociate does. The
		// error is reported.
		call.report(err)
		env.Notifications.Send(constraintFailed(c.Scope))
		if form == nil {
			return stopped(name, RunCancelled), nil
		}
		return stopped(name, RunHalted), nil
	}
	if err == nil {
		err = runHooks(action.after, call)
	}
	if err == nil {
		// The action wrote its record: its form's uploads move into place now (on an error
		// they stay temporary and the record's old files are kept).
		err = call.files.Commit(call.Context())
	}
	if err != nil {
		return interrupted(name, err)
	}

	if skipped > 0 {
		env.Notifications.Send(NewNotification().Warning().Title(textUnauthorizedRecords(c.Scope, skipped)))
	}
	if len(call.failures) > 0 {
		total := max(len(call.Records), len(call.failures))
		n := NewNotification().Warning().Title(textBulkFailed(c.Scope, len(call.failures), total))
		if call.failures[0] != "" {
			n.Body(call.failures[0])
		}
		env.Notifications.Send(n)
	}
	if env.Notifications.Count() == sentBefore {
		if result.Notification != "" {
			env.Notifications.Send(NewNotification().Success().Title(result.Notification))
		} else if n := action.successNotificationFor(c.Scope); n != nil {
			env.Notifications.Send(n)
		}
	}

	creatingAnother := action.prebuilt == prebuiltCreate && form != nil && action.createAnother != nil &&
		action.createAnother.enabled && truthy(c.Arguments["another"])
	redirect := ""
	if !creatingAnother {
		redirect = call.redirect
		if redirect == "" {
			redirect = action.SuccessRedirectURLFor(c, call.Request)
		}
		if redirect == "" {
			redirect = result.Redirect
		}
	}
	outcome := &RunOutcome{
		Name:            name,
		Status:          RunSuccess,
		Redirect:        redirect,
		RedirectsItself: call.redirect != "" && call.download == nil,
		CloseModal:      !creatingAnother && !action.keepModalOpen,
		Download:        call.download,
		Result:          result.Result,
		replace:         call.replace,
	}
	if action.bulk {
		deselect := !action.keepSelection
		outcome.DeselectRecords = &deselect
	}
	if action.hasParent {
		outcome.CancelParentActions = action.cancelParents
	}
	return outcome, nil
}

// ancestorsAllow reports whether every action a nested action was opened from is visible
// and authorised (the last one is checked by the caller).
func ancestorsAllow(chain []*Action, c *ActionContext) bool {
	for _, parent := range chain[:len(chain)-1] {
		pc := parent.contextFor(c)
		if !parent.IsVisible(pc) || !parent.IsAuthorized(pc) {
			return false
		}
	}
	return true
}
