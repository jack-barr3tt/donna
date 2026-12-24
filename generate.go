package main

//go:generate go tool oapi-codegen -config shared/apitypes/cfg.yaml api/openapi.yaml
//go:generate go tool oapi-codegen -config api/server.cfg.yaml api/openapi.yaml
//go:generate go tool oapi-codegen -config api/robot.cfg.yaml api/openapi-robot.yaml
//go:generate go tool mockery
