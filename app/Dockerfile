# Build on the builder's own CPU and cross-compile for the target, so builds on
# arm64 laptops and on Cloud Build (amd64) are equally fast.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS=linux
ARG TARGETARCH=amd64
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/portal ./cmd/portal

# Runtime image: only the binary. Templates, CSS, and htmx are embedded in it,
# and there is no credential file: the portal signs in with Cloud Run's
# runtime identity.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/portal /portal
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/portal"]
