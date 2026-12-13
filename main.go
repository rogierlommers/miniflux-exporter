package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	humanize "github.com/dustin/go-humanize"
	"github.com/gorilla/feeds"
	"miniflux.app/v2/client"
)

// AppVersion is overridden at build time with -ldflags "-X main.AppVersion=...".
var AppVersion = "dev"

const (
	ExportTypeStarred = "starred-articles"
	ExportTypeUnread  = "unread-articles"

	// pageSize is the number of entries fetched per API request.
	pageSize = 100
)

var (
	targetOPMLFile    string
	targetStarredFile string
	targetUnreadsFile string
	username          string
	password          string
	apiKey            string
	hostname          string
	silent            bool
	verbose           bool
)

// minifluxAPI is the subset of the Miniflux client used by the exporter.
type minifluxAPI interface {
	Export() ([]byte, error)
	Entries(filter *client.Filter) (*client.EntryResultSet, error)
}

func main() {
	// output files
	flag.StringVar(&targetOPMLFile, "output-opml", "", "output filename, f.e. /tmp/opml.xml")
	flag.StringVar(&targetStarredFile, "output-stars", "", "output filename, f.e. /tmp/starred-articles.xml")
	flag.StringVar(&targetUnreadsFile, "output-unread", "", "output filename, f.e. /tmp/unread-articles.xml")

	// credentials and host
	flag.StringVar(&apiKey, "api-key", os.Getenv("MINIFLUX_API_KEY"), "miniflux API key (or env MINIFLUX_API_KEY); preferred over username/password")
	flag.StringVar(&username, "user", os.Getenv("MINIFLUX_USERNAME"), "miniflux username (or env MINIFLUX_USERNAME)")
	flag.StringVar(&password, "pass", os.Getenv("MINIFLUX_PASSWORD"), "miniflux password (or env MINIFLUX_PASSWORD)")
	flag.StringVar(&hostname, "host", envOr("MINIFLUX_HOST", "http://localhost:8080"), "miniflux hostname, f.e. http://localhost:8080 (or env MINIFLUX_HOST)")

	// options
	flag.BoolVar(&silent, "s", false, "if flag -s is provided, the happy-flow won't display any output")
	flag.BoolVar(&verbose, "v", false, "if flag -v is provided, debugging info is printed")
	version := flag.Bool("version", false, "prints current version")

	flag.Parse()

	if *version {
		fmt.Println("miniflux-exporter, version " + AppVersion + ".")
		os.Exit(0)
	}

	if targetOPMLFile == "" && targetStarredFile == "" && targetUnreadsFile == "" {
		errorMessage("nothing to export: provide at least one of -output-opml, -output-stars or -output-unread (see -help)")
		os.Exit(2)
	}

	verboseMessage("running in verbose mode")

	var c *client.Client
	switch {
	case apiKey != "":
		c = client.NewClientWithOptions(hostname, client.WithAPIKey(apiKey))
	case username != "" || password != "":
		c = client.NewClientWithOptions(hostname, client.WithCredentials(username, password))
	default:
		errorMessage("no credentials: provide -api-key (or MINIFLUX_API_KEY), or -user and -pass")
		os.Exit(2)
	}

	failed := false

	if targetOPMLFile != "" {
		if err := exportOPML(c, targetOPMLFile); err != nil {
			errorMessage("opml export failed: " + err.Error())
			failed = true
		}
	} else {
		message("skipping opml export (see -help for more info)")
	}

	if targetStarredFile != "" {
		if err := exportEntries(c, ExportTypeStarred, targetStarredFile); err != nil {
			errorMessage("export of starred entries failed: " + err.Error())
			failed = true
		}
	} else {
		message("skipping export of bookmarks/starred entries (see -help for more info)")
	}

	if targetUnreadsFile != "" {
		if err := exportEntries(c, ExportTypeUnread, targetUnreadsFile); err != nil {
			errorMessage("export of unread entries failed: " + err.Error())
			failed = true
		}
	} else {
		message("skipping export of unread entries (see -help for more info)")
	}

	if failed {
		os.Exit(1)
	}
}

func exportOPML(c minifluxAPI, target string) error {
	opmlFile, err := c.Export()
	if err != nil {
		return fmt.Errorf("fetching opml: %w", err)
	}
	if len(opmlFile) == 0 {
		return fmt.Errorf("miniflux returned an empty opml document")
	}
	verboseMessage("opml fetched from miniflux")

	if err := writeFileAtomic(target, opmlFile); err != nil {
		return err
	}
	message(fmt.Sprintf("export OPML done, %s written to file %s", humanize.Bytes(uint64(len(opmlFile))), target))
	return nil
}

func exportEntries(c minifluxAPI, exportType, target string) error {
	var (
		feedTitle       string
		feedDescription string
		filter          client.Filter
	)

	switch exportType {
	case ExportTypeStarred:
		feedTitle = "Miniflux starred entries"
		feedDescription = "RSS feed from all starred entries in Miniflux"
		filter.Starred = client.FilterOnlyStarred
	case ExportTypeUnread:
		feedTitle = "Miniflux unread entries"
		feedDescription = "RSS feed from all unread entries in Miniflux"
		filter.Status = client.EntryStatusUnread
	default:
		return fmt.Errorf("unknown export type %q", exportType)
	}
	verboseMessage("applying settings for " + exportType)

	entries, err := fetchAllEntries(c, filter)
	if err != nil {
		return fmt.Errorf("fetching entries: %w", err)
	}
	verboseMessage(fmt.Sprintf("%d entries fetched", len(entries)))

	feed := &feeds.Feed{
		Title:       feedTitle,
		Description: feedDescription,
		Link:        &feeds.Link{Href: hostname},
		Created:     time.Now(),
	}

	for _, entry := range entries {
		item := &feeds.Item{
			Title:       entry.Title,
			Link:        &feeds.Link{Href: entry.URL},
			Author:      &feeds.Author{Name: entry.Author},
			Description: entry.Content,
			Id:          strconv.FormatInt(entry.ID, 10),
			Created:     entry.Date,
		}
		if entry.Feed != nil && entry.Feed.SiteURL != "" {
			item.Source = &feeds.Link{Href: entry.Feed.SiteURL}
		}
		feed.Items = append(feed.Items, item)
		verboseMessage(fmt.Sprintf("entry with ID '%s' added", item.Id))
	}

	rss, err := feed.ToRss()
	if err != nil {
		return fmt.Errorf("converting items to RSS: %w", err)
	}
	verboseMessage(fmt.Sprintf("rss file created in-memory, size: %d bytes", len(rss)))

	if err := writeFileAtomic(target, []byte(rss)); err != nil {
		return err
	}

	message(fmt.Sprintf("exported %d articles, %s written to file %s", len(feed.Items), humanize.Bytes(uint64(len(rss))), target))
	return nil
}

// fetchAllEntries pages through the entries API until all entries matching
// filter have been retrieved.
func fetchAllEntries(c minifluxAPI, filter client.Filter) (client.Entries, error) {
	var all client.Entries
	filter.Limit = pageSize
	for {
		filter.Offset = len(all)
		page, err := c.Entries(&filter)
		if err != nil {
			return nil, err
		}
		all = append(all, page.Entries...)
		verboseMessage(fmt.Sprintf("fetched %d of %d entries", len(all), page.Total))
		if len(page.Entries) == 0 || len(all) >= page.Total {
			return all, nil
		}
	}
}

// writeFileAtomic writes data to a temporary file next to target and renames
// it into place, so an existing backup is never left truncated or partial.
func writeFileAtomic(target string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".tmp-*")
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after a successful rename

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("writing %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("syncing %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing %s: %w", tmpName, err)
	}
	if err := os.Chmod(tmpName, 0644); err != nil {
		return fmt.Errorf("chmod %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return fmt.Errorf("renaming %s to %s: %w", tmpName, target, err)
	}
	verboseMessage("written to disk: " + target)
	return nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func message(m string) {
	if !silent {
		fmt.Println(m)
	}
}

func verboseMessage(m string) {
	if verbose {
		fmt.Println(m)
	}
}

func errorMessage(m string) {
	fmt.Fprintln(os.Stderr, "error: "+m)
}
