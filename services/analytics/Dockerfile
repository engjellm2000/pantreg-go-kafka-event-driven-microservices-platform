FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY contracts ./contracts
COPY platform ./platform
COPY services/analytics ./services/analytics
RUN go build -o /analytics ./services/analytics/cmd/analytics
FROM alpine:3.23
COPY --from=build /analytics /analytics
USER 65532:65532
EXPOSE 8087
ENTRYPOINT ["/analytics"]
