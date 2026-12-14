# Backend Go + alat migrasi (goose) + seed data dummy (hanya untuk tempat coba). Konteks build: akar repo.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ .
RUN CGO_ENABLED=0 go build -trimpath -o /out/server ./cmd/server \
 && CGO_ENABLED=0 go build -trimpath -o /out/seed ./cmd/seed \
 && CGO_ENABLED=0 go build -trimpath -o /out/superdev ./cmd/superdev \
 && CGO_ENABLED=0 GOBIN=/out go install github.com/pressly/goose/v3/cmd/goose@v3.28.0

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 app
COPY --from=build /out/server /out/seed /out/superdev /out/goose /usr/local/bin/
COPY backend/migrations /app/migrations
USER app
EXPOSE 8080
CMD ["server"]
