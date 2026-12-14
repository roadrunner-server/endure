module github.com/roadrunner-server/endure/v2/tests

go 1.27.0

toolchain go1.27.5

replace github.com/roadrunner-server/endure/v2 => ../

require (
	github.com/roadrunner-server/endure/v2 v2.7.2
	github.com/roadrunner-server/errors v1.6.0
	github.com/stretchr/testify v1.12.1
)

require (
	github.com/fatih/color v1.19.0 // indirect
	github.com/mattn/go-colorable v0.1.16 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	go.uber.org/multierr v1.11.0 // indirect
	go.uber.org/zap v1.28.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/sys v0.51.0 // indirect
)
