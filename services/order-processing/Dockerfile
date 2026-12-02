FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY contracts ./contracts
COPY platform ./platform
COPY services/order-processing ./services/order-processing
RUN go build -o /order-processing ./services/order-processing/cmd/order-processing
FROM alpine:3.23
COPY --from=build /order-processing /order-processing
USER 65532:65532
EXPOSE 8086
ENTRYPOINT ["/order-processing"]
