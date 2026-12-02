FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY contracts ./contracts
COPY platform ./platform
COPY services/checkout ./services/checkout
RUN go build -o /checkout ./services/checkout/cmd/checkout
FROM alpine:3.23
COPY --from=build /checkout /checkout
USER 65532:65532
EXPOSE 8085
ENTRYPOINT ["/checkout"]
