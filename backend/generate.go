// Package main is the Donna API server.
package main

//go:generate go tool oapi-codegen -config server.cfg.yaml openapi.yaml
//go:generate go tool oapi-codegen -config robot.cfg.yaml openapi-robot.yaml
//go:generate go tool mockery
