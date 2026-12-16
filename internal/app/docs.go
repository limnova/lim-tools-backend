package app

import (
	"bytes"
	_ "embed"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/goccy/go-yaml"
)

//go:embed openapi.yaml
var openAPI []byte

//go:embed swagger.html
var swaggerUI []byte

func registerDocs(router *gin.Engine) {
	read := []string{http.MethodGet, http.MethodHead}
	serve := func(path, contentType string, data []byte) {
		router.Match(read, path, func(c *gin.Context) {
			c.Data(http.StatusOK, contentType, data)
		})
	}
	serve("/docs", "text/html; charset=utf-8", swaggerUI)
	// Both published versions use the common subset of OpenAPI 3.0 and 3.1.
	legacy := bytes.Replace(openAPI, []byte("openapi: 3.1.0"), []byte("openapi: 3.0.3"), 1)
	for path, spec := range map[string][]byte{"/openapi": openAPI, "/openapi-3.0": legacy} {
		data, err := yaml.YAMLToJSON(spec)
		if err != nil {
			panic("invalid embedded OpenAPI specification: " + err.Error())
		}
		serve(path+".yaml", "application/openapi+yaml", spec)
		serve(path+".json", "application/openapi+json", data)
	}
}
