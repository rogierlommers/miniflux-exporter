FROM golang:1.27-alpine AS build
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.AppVersion=${VERSION}" -o /out/miniflux-exporter .

# distroless/static ships CA certificates and tzdata, and runs as uid 65532
FROM gcr.io/distroless/static:nonroot
LABEL description="Miniflux exporter"
LABEL maintainer="Rogier Lommers <rogier@lommers.org>"
COPY --from=build /out/miniflux-exporter /app/miniflux-exporter
USER nonroot:nonroot
ENTRYPOINT ["/app/miniflux-exporter"]
