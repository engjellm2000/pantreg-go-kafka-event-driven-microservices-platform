FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY contracts ./contracts
COPY platform ./platform
COPY services/payments ./services/payments
RUN go build -o /payments ./services/payments/cmd/payments
FROM alpine:3.23
COPY --from=build /payments /payments
USER 65532:65532
EXPOSE 8084
ENTRYPOINT ["/payments"]
