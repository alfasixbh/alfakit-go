package alfakit

import (
	"crypto/sha1"
	"encoding/hex"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/web"
)

// Recent records (PHP: CommandPalette\RecentRecords): the records a user opened last on
// view and edit pages, per user and panel, kept in the application's cache. Only
// references are stored (resource slug, key, page); every read finds the record again and
// checks the user may still open it, so records they can no longer see never show up.

// recentSpare is how many entries are kept beyond the panel's limit, so records filtered
// out on read can be replaced.
const recentSpare = 5

// recentTTL is how long the list is kept after the last visit.
const recentTTL = 30 * 24 * time.Hour

type recentEntry struct {
	Resource string `json:"resource"`
	Key      string `json:"key"`
	Page     string `json:"page"`
}

func (p *Panel) recentKey(user PanelUser) string {
	sum := sha1.Sum([]byte(p.id + "|" + user.KeyString()))
	return "alfakit:recent-records:" + hex.EncodeToString(sum[:])
}

// rememberRecent puts a record the user opened (page `view` or `edit`) first in their
// recent records. A cache error is reported, never shown: the page itself works.
func (p *Panel) rememberRecent(r *web.Request, user PanelUser, resource Resource, record *Record, page string) {
	if p.recentRecords <= 0 || isNested(resource) || record == nil || record.KeyString() == "" {
		return
	}
	entry := recentEntry{Resource: resource.Slug(), Key: record.KeyString(), Page: page}
	stored, _, err := cache.Get[[]recentEntry](r, p.recentKey(user))
	if err != nil {
		r.Report(err)
		return
	}
	entries := []recentEntry{entry}
	for _, item := range stored {
		if item.Resource != entry.Resource || item.Key != entry.Key {
			entries = append(entries, item)
		}
	}
	entries = entries[:min(len(entries), p.recentRecords+recentSpare)]
	if err := cache.Put(r, p.recentKey(user), entries, recentTTL); err != nil {
		r.Report(err)
	}
}

// recentFor are the recent records the user may still open, newest first: `{title, url,
// group, icon}`, on the record's edit page when it was opened there and may be edited, else
// its view page.
func (p *Panel) recentFor(r *web.Request, s *Scope, user PanelUser) []Map {
	recent := []Map{}
	if p.recentRecords <= 0 {
		return recent
	}
	stored, _, err := cache.Get[[]recentEntry](r, p.recentKey(user))
	if err != nil {
		r.Report(err)
		return recent
	}
	for _, entry := range stored {
		if len(recent) >= p.recentRecords {
			break
		}
		// Resources removed from the panel since the visit are skipped.
		resource := p.FindResource(entry.Resource)
		if resource == nil || isNested(resource) || !Can(resource, AbilityViewAny, s) {
			continue
		}
		record, err := resource.Source().Find(r, entry.Key, nil)
		if err != nil || record == nil {
			continue
		}
		scope := s.WithSource(resource.Source()).WithRecord(record)
		canEdit := Can(resource, AbilityUpdate, scope.WithOperation(OperationEdit))
		var url string
		switch {
		case entry.Page == "edit" && canEdit:
			url = p.editURL(resource, record)
		case canView(resource, scope):
			url = p.viewURL(resource, record)
		case canEdit:
			url = p.editURL(resource, record)
		default:
			continue
		}
		recent = append(recent, Map{
			"title": RecordTitle(resource, record),
			"url":   url,
			"group": titleCaseWords(resource.ModelLabel()),
			"icon":  navigationIcon(resource),
		})
	}
	return recent
}

// titleCaseWords upper-cases each word's first letter (PHP's getTitleCaseModelLabel:
// "showcase item" is "Showcase Item").
func titleCaseWords(text string) string {
	words := strings.Split(text, " ")
	for i, word := range words {
		words[i] = upperFirst(word)
	}
	return strings.Join(words, " ")
}
