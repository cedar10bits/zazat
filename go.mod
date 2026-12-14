module github.com/cedar10bits/zazat

go 1.27

require (
	github.com/microsoft/TypeScript/tsc/shim v0.0.0
	github.com/spf13/pflag v1.1.0
	github.com/yuin/goldmark v1.8.7
)

require (
	github.com/klauspost/compress v1.20.5 // indirect
	github.com/klauspost/cpuid/v2 v2.2.10 // indirect
	github.com/microsoft/TypeScript/tsc v0.0.0-20261208005134-37bcb0e907ba // indirect
	github.com/zeebo/xxh3 v1.1.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace github.com/microsoft/TypeScript/tsc/shim => ./tscshim
