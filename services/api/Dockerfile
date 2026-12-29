# The newest Go release (Go 1.22 no longer receives security fixes). Pin a specific version here if you want reproducible builds.
FROM golang:1-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN go mod tidy && CGO_ENABLED=0 go build -o /out/api ./cmd/api
# An empty directory the non-root user can write to, for the local file storage backend (mount a volume over it).
RUN mkdir -p /out/uploads

FROM gcr.io/distroless/static-debian12
COPY --from=build /out/api /api
COPY --from=build --chown=nonroot:nonroot /out/uploads /data/uploads
USER nonroot
EXPOSE 8080
ENTRYPOINT ["/api"]
