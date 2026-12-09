package alfakit

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/str"
	"go.laravel.com/web"
)

// Database notifications are rows of Laravel's `notifications` table that the panel's bell
// lists. The table and its JSON `data` are Laravel's, so a PHP application sharing the
// database sees the same notifications. Create the table in a migration with
// CreateNotificationsTable, turn the bell on with Panel.DatabaseNotifications, and send
// with Notification.SendToDatabase.

// NotificationsTable is the table, as Laravel names it.
const NotificationsTable = "notifications"

// DatabaseNotificationType is the `type` of the rows AlfaKit stores (the PHP package's class,
// for applications that share the table).
const DatabaseNotificationType = `AlfaSix\Alfakit\Notifications\DatabaseNotification`

// DefaultNotifiableType is the `notifiable_type` of users unless the user model says
// otherwise (NotifiableTyped).
const DefaultNotifiableType = `App\Models\User`

// notificationsPerPage is how many notifications one page of the bell lists.
const notificationsPerPage = 20

// NotifiableTyped is a user model whose database notifications use another morph type
// than `App\Models\User`.
type NotifiableTyped interface {
	NotifiableType() string
}

// CreateNotificationsTable creates Laravel's `notifications` table: call it from a migration.
func CreateNotificationsTable(ctx context.Context) error {
	return schema.Create(ctx, NotificationsTable, func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.String("type")
		table.String("notifiable_type")
		table.String("notifiable_id")
		table.Text("data")
		table.Timestamp("read_at").Nullable()
		table.Timestamps()
		table.Index("notifiable_type", "notifiable_id")
	})
}

// Notifiable is who a database notification belongs to: the morph type and the key.
type Notifiable struct {
	Type string
	Key  any
}

// UserNotifiable is a user of the default type (`App\Models\User`).
func UserNotifiable(key any) Notifiable { return Notifiable{Type: DefaultNotifiableType, Key: key} }

func (n Notifiable) query() *db.Query {
	return db.Table(NotificationsTable).WhereEq("notifiable_type", n.Type).WhereEq("notifiable_id", keyString(n.Key))
}

// SendToDatabase stores the notification for a notifiable, for its bell.
func (n *Notification) SendToDatabase(ctx context.Context, notifiable Notifiable) error {
	data, err := json.Marshal(n.ToArray())
	if err != nil {
		return err
	}
	now := date.Now(ctx).UTC()
	return db.Table(NotificationsTable).Insert(ctx, db.Values{
		"id": str.UUID(), "type": DatabaseNotificationType, "notifiable_type": notifiable.Type,
		"notifiable_id": keyString(notifiable.Key), "data": string(data), "read_at": nil,
		"created_at": now, "updated_at": now,
	})
}

// isoTime is a stored timestamp as ISO 8601 (`2026-01-01T12:00:00+00:00`), or nil.
func isoTime(value any) any {
	switch v := value.(type) {
	case time.Time:
		return v.UTC().Format("2006-01-02T15:04:05+00:00")
	case string:
		for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05"} {
			if t, err := time.Parse(layout, v); err == nil {
				return t.UTC().Format("2006-01-02T15:04:05+00:00")
			}
		}
	}
	return nil
}

// DatabaseNotifications is one page of a notifiable's bell: `{notifications, unreadCount,
// hasMore, page}`, latest first.
func DatabaseNotifications(ctx context.Context, notifiable Notifiable, page int) (Map, error) {
	page = max(page, 1)
	rows, err := rowsOf(ctx, notifiable.query().OrderByDesc("created_at").OrderByDesc("id").
		Limit(notificationsPerPage+1).Offset((page-1)*notificationsPerPage))
	if err != nil {
		return nil, err
	}
	hasMore := len(rows) > notificationsPerPage
	if hasMore {
		rows = rows[:notificationsPerPage]
	}
	notifications := []Map{}
	for _, row := range rows {
		data := map[string]any{}
		text, _ := textOf(row["data"])
		_ = json.Unmarshal([]byte(text), &data)
		n := NotificationFromArray(data)
		n.id = keyString(row["id"])
		if created, ok := isoTime(row["created_at"]).(string); ok {
			n.date = created
		}
		item := n.ToArray()
		item["readAt"] = isoTime(row["read_at"])
		notifications = append(notifications, item)
	}
	unread, err := UnreadNotificationsCount(ctx, notifiable)
	if err != nil {
		return nil, err
	}
	return Map{"notifications": notifications, "unreadCount": unread, "hasMore": hasMore, "page": page}, nil
}

// UnreadNotificationsCount is how many of a notifiable's notifications are unread.
func UnreadNotificationsCount(ctx context.Context, notifiable Notifiable) (int, error) {
	return notifiable.query().WhereNull("read_at").Count(ctx)
}

// MarkNotification marks one notification read (or unread) and returns the unread count;
// found is false when it isn't the notifiable's.
func MarkNotification(ctx context.Context, notifiable Notifiable, id string, unread bool) (count int, found bool, err error) {
	// Notification ids are UUIDs: anything else is not found. PostgreSQL's uuid column would
	// refuse to compare it (a 500), where SQLite and MySQL find nothing.
	if !isUUID(id) {
		return 0, false, nil
	}
	exists, err := notifiable.query().WhereEq("id", id).Count(ctx)
	if err != nil || exists == 0 {
		return 0, false, err
	}
	var readAt any
	if !unread {
		readAt = date.Now(ctx).UTC()
	}
	if _, err := notifiable.query().WhereEq("id", id).Update(ctx, db.Values{"read_at": readAt}); err != nil {
		return 0, true, err
	}
	count, err = UnreadNotificationsCount(ctx, notifiable)
	return count, true, err
}

// MarkAllNotificationsRead marks every unread notification of a notifiable read.
func MarkAllNotificationsRead(ctx context.Context, notifiable Notifiable) error {
	_, err := notifiable.query().WhereNull("read_at").Update(ctx, db.Values{"read_at": date.Now(ctx).UTC()})
	return err
}

// DeleteAllNotifications deletes every notification of a notifiable.
func DeleteAllNotifications(ctx context.Context, notifiable Notifiable) error {
	_, err := notifiable.query().Delete(ctx)
	return err
}

// The bell's endpoints (PHP `NotificationsController`): list, mark read or unread, mark all
// read, delete all. Each acts on the signed-in user's notifications only.

func (p *Panel) notifiable(r *web.Request) (Notifiable, bool) {
	user := p.users.current(r)
	if user == nil {
		return Notifiable{}, false
	}
	return Notifiable{Type: p.notifiableType, Key: user.Key}, true
}

// notificationsIndex is `GET _alfakit/notifications?page=N`.
func (p *Panel) notificationsIndex(r *web.Request) *web.Response {
	notifiable, ok := p.notifiable(r)
	if !ok {
		return web.Abort(http.StatusUnauthorized)
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	list, err := DatabaseNotifications(r, notifiable, page)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(list)
}

// notificationRead is `POST _alfakit/notifications/{notification}/read` (`{unread: true}`
// marks it unread).
func (p *Panel) notificationRead(r *web.Request) *web.Response {
	notifiable, ok := p.notifiable(r)
	if !ok {
		return web.Abort(http.StatusUnauthorized)
	}
	input, _ := r.JSON[map[string]any]()
	count, found, err := MarkNotification(r, notifiable, r.PathValue("notification"), inputTruthy(input["unread"]))
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Abort(http.StatusNotFound)
	}
	return web.JSON(Map{"ok": true, "unreadCount": count})
}

// notificationsReadAll is `POST _alfakit/notifications/read-all`.
func (p *Panel) notificationsReadAll(r *web.Request) *web.Response {
	notifiable, ok := p.notifiable(r)
	if !ok {
		return web.Abort(http.StatusUnauthorized)
	}
	if err := MarkAllNotificationsRead(r, notifiable); err != nil {
		return web.Fail(err)
	}
	return web.JSON(Map{"ok": true, "unreadCount": 0})
}

// notificationsDestroyAll is `DELETE _alfakit/notifications`.
func (p *Panel) notificationsDestroyAll(r *web.Request) *web.Response {
	notifiable, ok := p.notifiable(r)
	if !ok {
		return web.Abort(http.StatusUnauthorized)
	}
	if err := DeleteAllNotifications(r, notifiable); err != nil {
		return web.Fail(err)
	}
	return web.JSON(Map{"ok": true, "unreadCount": 0})
}

// isUUID reports whether text is a UUID in its usual spelling (8-4-4-4-12 hexadecimal digits).
func isUUID(text string) bool {
	if len(text) != 36 {
		return false
	}
	for i, c := range text {
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case !('0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'):
			return false
		}
	}
	return true
}
