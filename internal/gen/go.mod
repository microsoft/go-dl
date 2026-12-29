module github.com/microsoft/go-dl/internal/gen

go 1.27

require (
	github.com/google/go-github/v92 v92.0.0
	github.com/microsoft/go-infra v0.0.22
	github.com/microsoft/go-infra/assets v0.0.1
	golang.org/x/mod v0.43.0
	golang.org/x/sync v0.25.0
)

require (
	github.com/golang-jwt/jwt/v5 v5.3.1 // indirect
	github.com/google/go-querystring v1.2.0 // indirect
	golang.org/x/oauth2 v0.38.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace github.com/microsoft/go-dl => ../..
