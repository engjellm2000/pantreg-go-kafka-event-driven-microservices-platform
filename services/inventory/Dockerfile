FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY contracts ./contracts
COPY platform ./platform
COPY services/inventory ./services/inventory
RUN go build -o /inventory ./services/inventory/cmd/inventory
FROM alpine:3.23
COPY --from=build /inventory /inventory
USER 65532:65532
EXPOSE 8082
ENTRYPOINT ["/inventory"]
