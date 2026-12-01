FROM golang:1.27.4-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY . .
RUN CGO_ENABLED=1 go build -trimpath -buildvcs=false -o /out/costwise .

FROM debian:bookworm-slim
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/costwise /usr/local/bin/costwise
RUN install -d -o 10001 -g 10001 /data && touch /data/.initialized && chown 10001:10001 /data/.initialized
USER 10001:10001
ENV COSTWISE_ADDR=:8080 COSTWISE_DB=/data/costwise.db
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/costwise"]
