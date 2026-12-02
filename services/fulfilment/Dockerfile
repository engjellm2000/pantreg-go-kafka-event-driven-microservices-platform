FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY contracts ./contracts
COPY platform ./platform
COPY services/fulfilment ./services/fulfilment
RUN go build -o /fulfilment ./services/fulfilment/cmd/fulfilment

FROM alpine:3.23
COPY --from=build /fulfilment /fulfilment
USER 65532:65532
EXPOSE 8094
ENTRYPOINT ["/fulfilment"]
