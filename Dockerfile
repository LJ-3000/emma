FROM golang:1.25 AS build
WORKDIR /src
COPY certs/*.crt /usr/local/share/ca-certificates/
RUN update-ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /emma ./cmd/emma

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /emma /emma
ENTRYPOINT ["/emma"]
