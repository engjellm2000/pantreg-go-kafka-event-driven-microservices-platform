FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY contracts ./contracts
COPY platform ./platform
COPY services/pricing ./services/pricing
RUN go build -o /pricing ./services/pricing/cmd/pricing
FROM alpine:3.23
COPY --from=build /pricing /pricing
USER 65532:65532
EXPOSE 8089
ENTRYPOINT ["/pricing"]
