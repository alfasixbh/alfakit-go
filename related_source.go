package alfakit

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/db"
)

// RelationKind is the kind of a [Relation].
type RelationKind int

// The relationships a [TableSource] can declare for relation managers and nested resources.
const (
	// RelationHasMany: rows of the related table whose foreign key is the parent's key.
	RelationHasMany RelationKind = iota
	// RelationBelongsToMany: rows of the related table linked to the parent through a pivot table.
	RelationBelongsToMany
)

// Relation is a has-many or belongs-to-many relationship declared on a [TableSource].
type Relation struct {
	Kind    RelationKind
	Name    string
	Related *TableSource
	// ForeignKey is a has-many's column on the related table (`post_id`).
	ForeignKey string
	// PivotTable links a belongs-to-many (`post_tag`) by ForeignPivotKey (`post_id`) and
	// RelatedPivotKey (`tag_id`).
	PivotTable      string
	ForeignPivotKey string
	RelatedPivotKey string
	// TitleColumn names a related record in the attach and associate selects (else the
	// relation manager's RecordTitleAttribute, else the key).
	TitleColumn string
	// PivotColumns are pivot table columns read with the records and written on attach.
	PivotColumns []string
}

// HasMany declares a has-many relationship: `comments` → the `comments` table by `post_id`.
// titleColumn (optional) names a related record in Associate's select; without it the select
// names records by the relation manager's RecordTitleAttribute, or by their key.
func (t *TableSource) HasMany(name string, related *TableSource, foreignKey string, titleColumn ...string) *TableSource {
	relation := Relation{Kind: RelationHasMany, Name: name, Related: related, ForeignKey: foreignKey}
	if len(titleColumn) > 0 {
		relation.TitleColumn = titleColumn[0]
	}
	t.relations = append(t.relations, relation)
	return t
}

// BelongsToMany declares a belongs-to-many relationship: `tags` → the `tags` table through
// `post_tag` (`post_id`, `tag_id`), named by titleColumn, with the pivot columns to read and
// write.
func (t *TableSource) BelongsToMany(name string, related *TableSource, pivotTable, foreignPivotKey, relatedPivotKey, titleColumn string, pivotColumns ...string) *TableSource {
	t.relations = append(t.relations, Relation{
		Kind: RelationBelongsToMany, Name: name, Related: related, PivotTable: pivotTable,
		ForeignPivotKey: foreignPivotKey, RelatedPivotKey: relatedPivotKey, TitleColumn: titleColumn,
		PivotColumns: pivotColumns,
	})
	return t
}

// Related is the source of a parent record's related records, or nil when the relationship
// is not declared.
func (t *TableSource) Related(relation string, parent any) DataSource {
	for _, candidate := range t.relations {
		if candidate.Name == relation {
			return &RelatedSource{relation: candidate, parent: parent}
		}
	}
	return nil
}

var _ RelationshipSource = (*TableSource)(nil)

// related is a declared relationship's records of a parent, or a 400 for an undeclared one.
func (t *TableSource) related(relation string, parent any) (*RelatedSource, error) {
	related, ok := t.Related(relation, parent).(*RelatedSource)
	if !ok {
		return nil, badRequest()
	}
	return related, nil
}

// Associate links existing records to the parent through a has-many relationship (their
// foreign key set). The prebuilt Associate and Create actions call it.
func (t *TableSource) Associate(ctx context.Context, relation string, parent any, related []any) error {
	source, err := t.related(relation, parent)
	if err != nil {
		return err
	}
	if source.relation.Kind != RelationHasMany {
		return ErrNotSupported
	}
	for _, key := range related {
		if err := source.relation.Related.Update(ctx, key, map[string]any{source.relation.ForeignKey: parent}); err != nil {
			return err
		}
	}
	return nil
}

// Dissociate unlinks the parent's records of a has-many relationship (their foreign key
// cleared); another parent's records are not found.
func (t *TableSource) Dissociate(ctx context.Context, relation string, parent any, related []any) error {
	source, err := t.related(relation, parent)
	if err != nil {
		return err
	}
	if source.relation.Kind != RelationHasMany {
		return ErrNotSupported
	}
	for _, key := range related {
		if err := source.mustOwn(ctx, key); err != nil {
			return err
		}
		if err := source.relation.Related.Update(ctx, key, map[string]any{source.relation.ForeignKey: nil}); err != nil {
			return err
		}
	}
	return nil
}

// Attach links existing records to the parent through a belongs-to-many relationship, with
// pivot values (linking twice keeps one link).
func (t *TableSource) Attach(ctx context.Context, relation string, parent any, related []any, pivot map[string]any) error {
	source, err := t.related(relation, parent)
	if err != nil {
		return err
	}
	for _, key := range related {
		if err := source.Attach(ctx, key, pivot); err != nil {
			return err
		}
	}
	return nil
}

// Detach unlinks records from the parent (the records stay).
func (t *TableSource) Detach(ctx context.Context, relation string, parent any, related []any) error {
	source, err := t.related(relation, parent)
	if err != nil {
		return err
	}
	for _, key := range related {
		if err := source.Detach(ctx, key); err != nil {
			return err
		}
	}
	return nil
}

// RelatingSource is a data source with has-many or belongs-to-many relationships: their
// records under one parent, for relation managers and nested resources.
type RelatingSource interface {
	// Related is the parent's related records as a source scoped to the parent, or nil
	// when the relationship is not declared.
	Related(relation string, parent any) DataSource
}

// AttachingSource is a source of belongs-to-many records: existing records can be linked to
// and unlinked from the parent.
type AttachingSource interface {
	// Attach links an existing record to the parent, with pivot values. Linking twice
	// keeps one link.
	Attach(ctx context.Context, key any, pivot map[string]any) error
	// Detach unlinks a record from the parent (the record stays).
	Detach(ctx context.Context, key any) error
	// Attachable are the records that may be attached (not attached yet), by title.
	Attachable(ctx context.Context, search string, limit int) ([]Option, error)
}

// RelatedSource is the related records of one parent record. Every read and write is scoped
// to the parent: a key of another parent's record is not found.
type RelatedSource struct {
	relation Relation
	parent   any
}

var (
	_ DataSource      = (*RelatedSource)(nil)
	_ AttachingSource = (*RelatedSource)(nil)
	_ OptionsSource   = (*RelatedSource)(nil)
)

// scope is the condition that keeps a list to the parent's records.
func (s *RelatedSource) scope() Constraint {
	rel := s.relation
	if rel.Kind == RelationHasMany {
		return Equals(rel.ForeignKey, s.parent)
	}
	return CustomConstraint(func(q *db.Query) *db.Query {
		linked := db.Table(rel.PivotTable).Select(rel.RelatedPivotKey).WhereEq(rel.ForeignPivotKey, s.parent)
		return q.WhereIn(rel.Related.column(rel.Related.key), linked)
	})
}

func (s *RelatedSource) scoped(query ListQuery) ListQuery {
	query.Constraints = append(append([]Constraint{}, query.Constraints...), s.scope())
	return query
}

// List is a page of the parent's records (with a belongs-to-many's pivot columns).
func (s *RelatedSource) List(ctx context.Context, query ListQuery) ([]*Record, error) {
	records, err := s.relation.Related.List(ctx, s.scoped(query))
	if err != nil {
		return nil, err
	}
	return records, s.loadPivot(ctx, records)
}

// Count is how many of the parent's records match.
func (s *RelatedSource) Count(ctx context.Context, query ListQuery) (int, error) {
	return s.relation.Related.Count(ctx, s.scoped(query))
}

// Find is one of the parent's records by key, or nil (also for another parent's record).
func (s *RelatedSource) Find(ctx context.Context, key any, with []string) (*Record, error) {
	record, err := s.relation.Related.Find(ctx, key, with)
	if err != nil || record == nil {
		return nil, err
	}
	owned, err := s.owns(ctx, record)
	if err != nil || !owned {
		return nil, err
	}
	return record, s.loadPivot(ctx, []*Record{record})
}

// owns reports whether a related record belongs to the parent.
func (s *RelatedSource) owns(ctx context.Context, record *Record) (bool, error) {
	rel := s.relation
	if rel.Kind == RelationHasMany {
		return keyString(record.Attributes[rel.ForeignKey]) == keyString(s.parent), nil
	}
	return db.Table(rel.PivotTable).WhereEq(rel.ForeignPivotKey, s.parent).WhereEq(rel.RelatedPivotKey, record.Key).Exists(ctx)
}

// loadPivot merges a belongs-to-many's pivot columns into the records' attributes (and
// `pivot`).
func (s *RelatedSource) loadPivot(ctx context.Context, records []*Record) error {
	rel := s.relation
	if rel.Kind != RelationBelongsToMany || len(rel.PivotColumns) == 0 || len(records) == 0 {
		return nil
	}
	keys := make([]any, 0, len(records))
	for _, record := range records {
		keys = append(keys, record.Key)
	}
	rows, err := rowsOf(ctx, db.Table(rel.PivotTable).WhereEq(rel.ForeignPivotKey, s.parent).WhereIn(rel.RelatedPivotKey, keys))
	if err != nil {
		return err
	}
	byKey := map[string]map[string]any{}
	for _, row := range rows {
		byKey[keyString(row[rel.RelatedPivotKey])] = row
	}
	for _, record := range records {
		row, ok := byKey[record.KeyString()]
		if !ok {
			continue
		}
		pivot := map[string]any{}
		for _, column := range rel.PivotColumns {
			pivot[column] = row[column]
			if _, taken := record.Attributes[column]; !taken {
				record.Attributes[column] = row[column]
			}
		}
		record.Attributes["pivot"] = pivot
	}
	return nil
}

// split separates the related table's attributes from pivot values; a has-many's foreign
// key is dropped (the parent sets it).
func (s *RelatedSource) split(attributes map[string]any) (own, pivot map[string]any) {
	own, pivot = map[string]any{}, map[string]any{}
	for column, value := range attributes {
		switch {
		case s.relation.Kind == RelationHasMany && column == s.relation.ForeignKey:
		case s.relation.Kind == RelationBelongsToMany && slices.Contains(s.relation.PivotColumns, column):
			pivot[column] = value
		default:
			own[column] = value
		}
	}
	return own, pivot
}

// Create saves a record under the parent (a has-many's foreign key set, a belongs-to-many's
// link made) and returns its key.
func (s *RelatedSource) Create(ctx context.Context, attributes map[string]any) (any, error) {
	own, pivot := s.split(attributes)
	if s.relation.Kind == RelationHasMany {
		own[s.relation.ForeignKey] = s.parent
		return s.relation.Related.Create(ctx, own)
	}
	key, err := s.relation.Related.Create(ctx, own)
	if err != nil {
		return nil, err
	}
	return key, s.Attach(ctx, key, pivot)
}

// Update saves one of the parent's records (404 for another parent's).
func (s *RelatedSource) Update(ctx context.Context, key any, attributes map[string]any) error {
	if err := s.mustOwn(ctx, key); err != nil {
		return err
	}
	own, pivot := s.split(attributes)
	if len(own) > 0 {
		if err := s.relation.Related.Update(ctx, key, own); err != nil {
			return err
		}
	}
	if s.relation.Kind == RelationBelongsToMany && len(pivot) > 0 {
		values := db.Values{}
		for column, value := range pivot {
			values[column] = value
		}
		rel := s.relation
		_, err := db.Table(rel.PivotTable).WhereEq(rel.ForeignPivotKey, s.parent).WhereEq(rel.RelatedPivotKey, key).Update(ctx, values)
		return err
	}
	return nil
}

// Delete deletes one of the parent's records (a belongs-to-many's link first).
func (s *RelatedSource) Delete(ctx context.Context, key any) error {
	if err := s.mustOwn(ctx, key); err != nil {
		return err
	}
	if s.relation.Kind == RelationBelongsToMany {
		if err := s.Detach(ctx, key); err != nil {
			return err
		}
	}
	return s.relation.Related.Delete(ctx, key)
}

func (s *RelatedSource) mustOwn(ctx context.Context, key any) error {
	record, err := s.Find(ctx, key, nil)
	if err != nil {
		return err
	}
	if record == nil {
		return notFound()
	}
	return nil
}

// Attach links an existing record that is not attached yet to the parent.
func (s *RelatedSource) Attach(ctx context.Context, key any, pivot map[string]any) error {
	rel := s.relation
	if rel.Kind != RelationBelongsToMany {
		return ErrNotSupported
	}
	record, err := rel.Related.Find(ctx, key, nil)
	if err != nil {
		return err
	}
	if record == nil {
		return notFound()
	}
	owned, err := s.owns(ctx, record)
	if err != nil || owned {
		return err
	}
	values := db.Values{rel.ForeignPivotKey: s.parent, rel.RelatedPivotKey: record.Key}
	for _, column := range rel.PivotColumns {
		if value, ok := pivot[column]; ok {
			values[column] = value
		}
	}
	return db.Table(rel.PivotTable).Insert(ctx, values)
}

// Detach unlinks a record from the parent.
func (s *RelatedSource) Detach(ctx context.Context, key any) error {
	rel := s.relation
	if rel.Kind != RelationBelongsToMany {
		return ErrNotSupported
	}
	_, err := db.Table(rel.PivotTable).WhereEq(rel.ForeignPivotKey, s.parent).WhereEq(rel.RelatedPivotKey, key).Delete(ctx)
	return err
}

// Attachable are the records not linked to the parent yet, by title (at most limit; 0 for
// all): a belongs-to-many's unattached records, a has-many's records of no or another parent.
// They are named by the relationship's title column, or by their key when it has none.
func (s *RelatedSource) Attachable(ctx context.Context, search string, limit int) ([]Option, error) {
	return s.attachable(ctx, s.relation.TitleColumn, search, limit)
}

// attachableTitled are the attachable records named by the relationship's title column, or
// else by the relation manager's record title attribute (PHP's AssociateAction and
// AttachAction name records by it), or else by their key.
func (s *RelatedSource) attachableTitled(ctx context.Context, titleAttribute string, search string, limit int) ([]Option, error) {
	title := s.relation.TitleColumn
	if title == "" && !strings.Contains(titleAttribute, ".") {
		title = titleAttribute
	}
	return s.attachable(ctx, title, search, limit)
}

func (s *RelatedSource) attachable(ctx context.Context, titleColumn, search string, limit int) ([]Option, error) {
	rel := s.relation
	related := rel.Related
	if titleColumn == "" {
		titleColumn = related.key
	}
	columns := []string{related.column(related.key)}
	if titleColumn != related.key {
		columns = append(columns, related.column(titleColumn))
	}
	var q *db.Query
	if rel.Kind == RelationBelongsToMany {
		linked := db.Table(rel.PivotTable).Select(rel.RelatedPivotKey).WhereEq(rel.ForeignPivotKey, s.parent)
		q = related.base(WithoutTrashed).Select(columns...).WhereNotIn(related.column(related.key), linked)
	} else {
		// A has-many's records of no parent, or of another one (Associate moves them).
		fk := related.column(rel.ForeignKey)
		q = related.base(WithoutTrashed).Select(columns...).
			WhereGroup(func(group *db.Query) *db.Query { return group.WhereNull(fk).OrWhere(fk, "!=", s.parent) })
	}
	q = q.OrderBy(related.column(titleColumn))
	if search = strings.TrimSpace(search); search != "" {
		title := related.column(titleColumn)
		q = q.WhereGroupOn(func(conn *db.DB, group *db.Query) *db.Query {
			return group.WhereRaw(likeSQL(conn.Dialect(), title), "%"+escapeLike(search)+"%")
		})
	}
	if limit > 0 {
		q = q.Limit(limit)
	}
	rows, err := rowsOf(ctx, q)
	if err != nil {
		return nil, err
	}
	options := make([]Option, 0, len(rows))
	for _, row := range rows {
		label, _ := textOf(row[titleColumn])
		if label == "" {
			label, _ = textOf(row[related.key])
		}
		options = append(options, Option{Value: row[related.key], Label: label})
	}
	return options, nil
}

// Options are the related table's belongs-to options (its own relationships' selects).
func (s *RelatedSource) Options(ctx context.Context, query OptionsQuery) ([]Option, error) {
	return s.relation.Related.Options(ctx, query)
}

// IsSoftDeleting reports whether deletes move the related records to the trash.
func (s *RelatedSource) IsSoftDeleting() bool { return s.relation.Related.softDeletes }
