package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/packages"
)

// openAPITypeInfo holds enum information needed for OpenAPI schema generation.
type openAPITypeInfo struct {
	typeName string
	values   []string // transformed enum value names
}

// generateOpenAPIYAML produces OpenAPI YAML schema content for the given enum type.
// If codegen is true, oapi-codegen extensions (x-go-type, x-go-type-import) are included.
// This is a pure function with no side effects on Generator state.
func (g *Generator) generateOpenAPIYAML(
	runs [][]Value,
	typeName string,
	outPath string,
	codegen bool,
) {
	var b strings.Builder

	b.WriteString("type: string\n")
	// Write enum field (available values) as JSON representaion
	strRepr := []string{}
	// 중복 상수는 runs에서만 제거되어 있으므로 원본 values 대신 runs를 쓴다.
	for _, run := range runs {
		for _, v := range run {
			strRepr = append(strRepr, v.name)
		}
	}
	jsonRepr, err := json.Marshal(strRepr)
	if err != nil {
		log.Fatalf("Failed to encoding enum values: %s", err)
	}
	b.WriteString(fmt.Sprintf("enum: %s\n", jsonRepr))

	// Write x-go-type extension
	if codegen {
		b.WriteString(fmt.Sprintf("x-go-type: %s.%s\n", g.pkg.name, typeName))
		b.WriteString("x-go-type-import:\n")
		b.WriteString(fmt.Sprintf("  path: %s\n", g.pkg.importPath()))
		b.WriteString(fmt.Sprintf("  name: %s\n", g.pkg.name))
	}

	writeOpenAPIFile(outPath, []byte(b.String()))
}

// importPath는 패키지의 실제 import 경로를 반환한다.
func (pkg *Package) importPath() string {
	// go list는 파일을 인자로 받으면 실제 경로 대신 이 이름을 쓴다.
	const fileArgsPath = "command-line-arguments"

	if path := pkg.typesPkg.Path(); path != fileArgsPath {
		return path
	}

	// 파일이 속한 디렉터리를 다시 조회해 실제 경로를 구한다.
	cfg := &packages.Config{Mode: packages.NeedName, Dir: pkg.dir}
	pkgs, err := packages.Load(cfg, ".")
	if err != nil {
		log.Fatalf("resolving import path of %s: %s", pkg.dir, err)
	}
	if len(pkgs) != 1 || len(pkgs[0].Errors) > 0 || pkgs[0].PkgPath == fileArgsPath {
		log.Fatalf("cannot resolve import path of %s; pass the package directory instead of files", pkg.dir)
	}

	return pkgs[0].PkgPath
}

// writeOpenAPIFile writes the given content to the specified path atomically.
func writeOpenAPIFile(path string, content []byte) {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			log.Fatalf("creating directory for OpenAPI output: %s", err)
		}
	}

	tmpFile, err := os.CreateTemp(dir, "openapi_")
	if err != nil {
		log.Fatalf("creating temporary file for OpenAPI output: %s", err)
	}
	_, err = tmpFile.Write(content)
	if err != nil {
		tmpFile.Close()
		os.Remove(tmpFile.Name())
		log.Fatalf("writing OpenAPI output: %s", err)
	}
	if err := tmpFile.Close(); err != nil {
		os.Remove(tmpFile.Name())
		log.Fatalf("closing OpenAPI output: %s", err)
	}

	// CreateTemp는 0600으로 만들므로 일반 파일 권한으로 바꾼다.
	if err := os.Chmod(tmpFile.Name(), 0644); err != nil {
		os.Remove(tmpFile.Name())
		log.Fatalf("setting permissions of OpenAPI output: %s", err)
	}

	err = os.Rename(tmpFile.Name(), path)
	if err != nil {
		log.Fatalf("moving tempfile to OpenAPI output file: %s", err)
	}
}
