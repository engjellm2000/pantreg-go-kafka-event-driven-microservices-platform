FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /invoicing ./services/invoicing/cmd/invoicing

FROM alpine:3.22
RUN adduser -D -H -u 10001 app
USER app
COPY --from=build /invoicing /invoicing
EXPOSE 8092
ENTRYPOINT ["/invoicing"]
