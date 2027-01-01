FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY libs ./libs
COPY cmd/windgate-sync ./cmd/windgate-sync
COPY internal/core/signin ./internal/core/signin
COPY internal/syncserver ./internal/syncserver
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/windgate-sync ./cmd/windgate-sync && mkdir /out/data

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/windgate-sync /windgate-sync
COPY --from=build --chown=nonroot:nonroot /out/data /data
ENV WINDGATE_SYNC_DATA=/data
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s CMD ["/windgate-sync", "health"]
ENTRYPOINT ["/windgate-sync"]
