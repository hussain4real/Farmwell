FROM node:22-bookworm-slim AS frontend
WORKDIR /app
COPY package*.json ./
RUN npm ci
COPY resources ./resources
COPY public ./public
COPY vite.config.ts tsconfig.json components.json ./
RUN npm run build

FROM golang:1.27-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY third_party ./third_party
RUN go mod download
COPY . .
COPY --from=frontend /app/public/build ./public/build
RUN CGO_ENABLED=0 go build -o /farmwell .

FROM debian:bookworm-slim AS app
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates tzdata \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /var/www/html
COPY --from=build /farmwell /var/www/html/farmwell
RUN ln -sf /var/www/html/farmwell /usr/local/bin/farmwell
COPY --from=frontend /app/public ./public
RUN mkdir -p \
    storage/app/private/farmwell \
    storage/app/backups \
    storage/app/backup-temp \
    storage/framework/cache \
    storage/framework/sessions \
    storage/framework/views \
    storage/logs
COPY --chmod=644 certs/supabase-ca.crt /etc/ssl/certs/farmwell-supabase.crt
EXPOSE 80
CMD ["/var/www/html/farmwell", "serve", "--host", "0.0.0.0", "--port", "80"]
