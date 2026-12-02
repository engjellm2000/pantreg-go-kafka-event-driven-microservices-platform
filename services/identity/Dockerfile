FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY contracts ./contracts
COPY platform ./platform
COPY services/identity ./services/identity
RUN go build -o /identity ./services/identity/cmd/identity
FROM alpine:3.23
COPY --from=build /identity /identity
USER 65532:65532
EXPOSE 8090
ENTRYPOINT ["/identity"]
