FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY contracts ./contracts
COPY platform ./platform
COPY services/commissions ./services/commissions
RUN go build -o /commissions ./services/commissions/cmd/commissions
FROM alpine:3.23
COPY --from=build /commissions /commissions
USER 65532:65532
EXPOSE 8097
ENTRYPOINT ["/commissions"]
