FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/tidalwave ./cmd/tidalwave

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/tidalwave /tidalwave
USER nonroot:nonroot
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
    CMD ["/tidalwave", "healthcheck"]
ENTRYPOINT ["/tidalwave"]
CMD ["serve"]
