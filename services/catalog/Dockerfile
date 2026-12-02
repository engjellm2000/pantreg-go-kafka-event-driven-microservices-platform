FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY contracts ./contracts
COPY platform ./platform
COPY services/catalog ./services/catalog
RUN go build -o /catalog ./services/catalog/cmd/catalog
FROM alpine:3.23
COPY --from=build /catalog /catalog
USER 65532:65532
EXPOSE 8081
ENTRYPOINT ["/catalog"]
