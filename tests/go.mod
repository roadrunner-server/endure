module github.com/roadrunner-server/endure/v2/tests

go 1.27.0

toolchain go1.27.5

replace github.com/roadrunner-server/endure/v2 => ../

require (
	github.com/roadrunner-server/endure/v2 v2.7.2
	github.com/roadrunner-server/errors v1.6.0
	github.com/stretchr/testify v1.12.1
)

require go.yaml.in/yaml/v3 v3.0.6 // indirect
