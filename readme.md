## miniflux-exporter

Exports your [Miniflux](https://miniflux.app) feeds (OPML), starred entries and unread entries (RSS) to files, f.e. for backups.

### authentication

Use a Miniflux API key (Settings → API Keys) where possible. Credentials can be given as flags or as environment variables; environment variables keep them out of `ps`, shell history and your crontab.

| flag       | environment variable |
|------------|----------------------|
| `-api-key` | `MINIFLUX_API_KEY`   |
| `-user`    | `MINIFLUX_USERNAME`  |
| `-pass`    | `MINIFLUX_PASSWORD`  |
| `-host`    | `MINIFLUX_HOST`      |

If an API key is set it is used; otherwise username and password are used.

### running in a docker container

```
docker run --rm \
--user $(id -u):$(id -g) \
-v /local-output-dir:/output \
-e MINIFLUX_HOST=https://yourminiflux.instance.com \
-e MINIFLUX_API_KEY=YOUR-API-KEY \
rogierlommers/miniflux-exporter \
-output-stars /output/export-stars.xml \
-output-opml /output/opml.xml \
-output-unread /output/export-unread.xml
```

Images are tagged `latest` and with the git commit SHA they were built from.

### usage
```
  -api-key string
    	miniflux API key (or env MINIFLUX_API_KEY); preferred over username/password
  -host string
    	miniflux hostname, f.e. http://localhost:8080 (or env MINIFLUX_HOST) (default "http://localhost:8080")
  -output-opml string
    	output filename, f.e. /tmp/opml.xml
  -output-stars string
    	output filename, f.e. /tmp/starred-articles.xml
  -output-unread string
    	output filename, f.e. /tmp/unread-articles.xml
  -pass string
    	miniflux password (or env MINIFLUX_PASSWORD)
  -s	if flag -s is provided, the happy-flow won't display any output
  -user string
    	miniflux username (or env MINIFLUX_USERNAME)
  -v	if flag -v is provided, debugging info is printed
  -version
    	prints current version
```

All `-output-*` flags are optional, but at least one is required. So if you only want to export the starred articles, only provide `-output-stars`.

Files are written atomically: if an export fails, the previous file is left untouched. Errors are printed to stderr and the exit code is non-zero (1 when an export failed, 2 for invalid usage).

### in your crontab
Put miniflux-exporter in your crontab to frequently make a backup of all your feeds, f.e.:

```
MINIFLUX_API_KEY=YOUR-API-KEY
@weekly        /usr/bin/miniflux-exporter -s -host http://miniflux-server -output-opml "/my-backups/feeds-opml.xml" -output-stars "/my-backups/miniflux-starred-articles.xml" -output-unread "/my-backups/miniflux-unread-articles.xml"
```

This will backup once a week the starred items, the unread items and exports all feeds to an OPML file and will only display error messages.

## If you have a working go environment

```
go test ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "-X main.AppVersion=$(git rev-parse --short HEAD)" -o miniflux-exporter-linux64 .
```
