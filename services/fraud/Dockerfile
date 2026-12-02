FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY contracts ./contracts
COPY platform ./platform
COPY services/fraud ./services/fraud
RUN go build -o /fraud ./services/fraud/cmd/fraud
FROM alpine:3.23
COPY --from=build /fraud /fraud
USER 65532:65532
EXPOSE 8099
ENTRYPOINT ["/fraud"]
