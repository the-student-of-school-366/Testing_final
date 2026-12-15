FROM golang:1.27

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .

# Браузерные сценарии запускает cmd/runchecks в CI, где ставится Chromium.
# Этот образ проверяет логику, HTTP и реальный SQL без UI.
CMD ["go", "test", "-count=1", "-run", "^(TestUT|TestAPI|TestDB|TestExtra|TestEnv_http|TestEnv_pipeline)", "./internal/...", "./tests/api", "./tests/db", "./tests/env"]
