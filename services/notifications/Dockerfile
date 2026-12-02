FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY contracts ./contracts
COPY platform ./platform
COPY services/notifications ./services/notifications
RUN go build -o /notifications ./services/notifications/cmd/notifications
FROM alpine:3.23
RUN apk add --no-cache ca-certificates
COPY --from=build /notifications /notifications
USER 65532:65532
EXPOSE 8091
ENTRYPOINT ["/notifications"]
