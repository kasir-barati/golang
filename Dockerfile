FROM golang:1.26.10-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /server /server
# The image has no shell or tools. Kubernetes runs this before stopping a pod.
COPY --from=busybox:1.37-musl /bin/busybox /bin/sleep
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/server"]
