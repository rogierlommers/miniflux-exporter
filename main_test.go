package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"miniflux.app/v2/client"
)

type fakeAPI struct {
	opml      []byte
	opmlErr   error
	entries   client.Entries
	entryErr  error
	callCount int
}

func (f *fakeAPI) Export() ([]byte, error) { return f.opml, f.opmlErr }

func (f *fakeAPI) Entries(filter *client.Filter) (*client.EntryResultSet, error) {
	f.callCount++
	if f.entryErr != nil {
		return nil, f.entryErr
	}
	end := filter.Offset + filter.Limit
	if end > len(f.entries) {
		end = len(f.entries)
	}
	var page client.Entries
	if filter.Offset < len(f.entries) {
		page = f.entries[filter.Offset:end]
	}
	return &client.EntryResultSet{Total: len(f.entries), Entries: page}, nil
}

func init() { silent = true }

func TestExportOPMLErrorKeepsExistingBackup(t *testing.T) {
	target := filepath.Join(t.TempDir(), "opml.xml")
	if err := os.WriteFile(target, []byte("previous backup"), 0644); err != nil {
		t.Fatal(err)
	}

	err := exportOPML(&fakeAPI{opmlErr: errors.New("connection refused")}, target)
	if err == nil {
		t.Fatal("expected an error")
	}

	got, _ := os.ReadFile(target)
	if string(got) != "previous backup" {
		t.Fatalf("existing backup was modified: %q", got)
	}
}

func TestExportOPMLEmptyResponseIsAnError(t *testing.T) {
	target := filepath.Join(t.TempDir(), "opml.xml")
	if err := exportOPML(&fakeAPI{}, target); err == nil {
		t.Fatal("expected an error for an empty document")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("target should not exist, stat err = %v", err)
	}
}

func TestExportOPMLWritesFile(t *testing.T) {
	target := filepath.Join(t.TempDir(), "opml.xml")
	if err := exportOPML(&fakeAPI{opml: []byte("<opml/>")}, target); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(target)
	if string(got) != "<opml/>" {
		t.Fatalf("got %q", got)
	}
	leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(target), ".*tmp-*"))
	if len(leftovers) != 0 {
		t.Fatalf("temp files left behind: %v", leftovers)
	}
}

func TestFetchAllEntriesPaginates(t *testing.T) {
	api := &fakeAPI{}
	for i := 0; i < 2*pageSize+5; i++ {
		api.entries = append(api.entries, &client.Entry{ID: int64(i)})
	}

	got, err := fetchAllEntries(api, client.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(api.entries) {
		t.Fatalf("got %d entries, want %d", len(got), len(api.entries))
	}
	if api.callCount != 3 {
		t.Fatalf("got %d API calls, want 3", api.callCount)
	}
}

func TestExportEntriesUnreadFeed(t *testing.T) {
	target := filepath.Join(t.TempDir(), "unread.xml")
	api := &fakeAPI{entries: client.Entries{{
		ID:    42,
		Title: "Hello",
		URL:   "https://example.com/hello",
		Date:  time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC),
		Feed:  &client.Feed{SiteURL: "https://example.com"},
	}}}

	if err := exportEntries(api, ExportTypeUnread, target); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(target)
	rss := string(b)

	for _, want := range []string{
		"Miniflux unread entries",
		"<guid>42</guid>",
		"<pubDate>Thu, 02 Jan 2025 03:04:05 +0000</pubDate>",
		"<source>https://example.com</source>",
	} {
		if !strings.Contains(rss, want) {
			t.Errorf("rss missing %q:\n%s", want, rss)
		}
	}
	if strings.Contains(rss, "starred") {
		t.Errorf("unread feed mentions starred:\n%s", rss)
	}
	if strings.Contains(rss, "<author>") {
		t.Errorf("empty author should be omitted:\n%s", rss)
	}
}

func TestExportEntriesErrorKeepsExistingBackup(t *testing.T) {
	target := filepath.Join(t.TempDir(), "stars.xml")
	if err := os.WriteFile(target, []byte("previous backup"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := exportEntries(&fakeAPI{entryErr: errors.New("boom")}, ExportTypeStarred, target); err == nil {
		t.Fatal("expected an error")
	}
	got, _ := os.ReadFile(target)
	if string(got) != "previous backup" {
		t.Fatalf("existing backup was modified: %q", got)
	}
}
