# Build stage: the full Go toolchain, discarded after the build.
FROM golang:1.26-alpine AS build
WORKDIR /src

# Copied first so this layer is cached until go.mod changes.
COPY go.mod ./
RUN go mod download

COPY . .
# CGO off gives a static binary that needs no C library at run time.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /server ./cmd/server

# Run stage: just the binary on a minimal image, as a non-root user.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /server /server
ENV PORT=8080
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/server"]
