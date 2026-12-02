FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY contracts ./contracts
COPY platform ./platform
COPY services/orders ./services/orders
RUN go build -o /orders ./services/orders/cmd/orders
FROM alpine:3.23
COPY --from=build /orders /orders
USER 65532:65532
EXPOSE 8083
ENTRYPOINT ["/orders"]
