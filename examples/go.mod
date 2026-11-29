module github.com/nguyenvanduocit/go-xstate/examples

go 1.27

require (
	github.com/corentings/chess/v2 v2.6.0
	github.com/nguyenvanduocit/go-xstate v0.0.0
	github.com/nguyenvanduocit/go-xstate/v6 v6.0.0-beta.1
	github.com/stretchr/testify v1.12.1
	go.mongodb.org/mongo-driver/v2 v2.9.1
)

require (
	github.com/klauspost/compress v1.19.2 // indirect
	github.com/xdg-go/pbkdf2 v1.0.0 // indirect
	github.com/xdg-go/scram v1.2.0 // indirect
	github.com/xdg-go/stringprep v1.0.4 // indirect
	github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/crypto v0.53.0 // indirect
	golang.org/x/sync v0.21.0 // indirect
	golang.org/x/text v0.39.0 // indirect
)

replace github.com/nguyenvanduocit/go-xstate => ../

replace github.com/nguyenvanduocit/go-xstate/v6 => ../v6
