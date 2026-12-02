FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY platform ./platform
COPY services/gateway ./services/gateway
RUN go build -o /gateway ./services/gateway/cmd/gateway
FROM alpine:3.23
COPY --from=build /gateway /gateway
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/gateway"]
