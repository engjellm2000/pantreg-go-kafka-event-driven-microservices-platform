FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY contracts ./contracts
COPY platform ./platform
COPY services/search ./services/search
RUN go build -o /search ./services/search/cmd/search
FROM alpine:3.23
COPY --from=build /search /search
USER 65532:65532
EXPOSE 8095
ENTRYPOINT ["/search"]
