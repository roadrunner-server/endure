module samples

go 1.27.0

toolchain go1.27.5

require (
	github.com/NYTimes/gziphandler v1.1.1
	github.com/gorilla/mux v1.8.1
	github.com/roadrunner-server/endure/v2 v2.7.2
	github.com/rs/cors v1.11.1
	go.etcd.io/bbolt v1.5.1
)

replace github.com/roadrunner-server/endure/v2 => ../../

require (
	github.com/roadrunner-server/errors v1.6.0 // indirect
	github.com/stretchr/testify v1.12.1 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/sys v0.51.0 // indirect
)
