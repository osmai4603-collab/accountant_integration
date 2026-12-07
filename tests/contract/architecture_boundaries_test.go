package contract

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

const integrationModule = "github.com/osmai4603-collab/accountant_integration"
const engineModule = "github.com/osmai4603-collab/accountant_engine"

type architectureViolation struct {
	file       string
	importPath string
	rule       string
}

func (v architectureViolation) String() string {
	return fmt.Sprintf("%s: %s (forbidden import %q)", v.file, v.rule, v.importPath)
}

func TestArchitectureImportBoundaries(t *testing.T) {
	_, testFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("determine architecture test location")
	}
	repositoryRoot := filepath.Clean(filepath.Join(filepath.Dir(testFile), "..", ".."))

	violations, err := findArchitectureViolations(repositoryRoot)
	if err != nil {
		t.Fatalf("scan architecture boundaries: %v", err)
	}
	if len(violations) > 0 {
		lines := make([]string, 0, len(violations))
		for _, violation := range violations {
			lines = append(lines, violation.String())
		}
		t.Fatalf("architecture boundary violations:\n%s", strings.Join(lines, "\n"))
	}
}

func TestArchitectureImportBoundariesRejectsForbiddenFixture(t *testing.T) {
	root := t.TempDir()
	fixtureDir := filepath.Join(root, "cmd", "api")
	if err := os.MkdirAll(fixtureDir, 0o755); err != nil {
		t.Fatalf("create fixture directory: %v", err)
	}
	fixtureFile := filepath.Join(fixtureDir, "main.go")
	fixture := `package api

import "github.com/osmai4603-collab/accountant_integration/internal/orchestration"

var _ = orchestration.Prepare
`
	if err := os.WriteFile(fixtureFile, []byte(fixture), 0o644); err != nil {
		t.Fatalf("write forbidden fixture: %v", err)
	}

	violations, err := findArchitectureViolations(root)
	if err != nil {
		t.Fatalf("scan forbidden fixture: %v", err)
	}
	if len(violations) == 0 {
		t.Fatal("forbidden cmd/api -> internal/orchestration import was not detected")
	}

	found := false
	for _, violation := range violations {
		if strings.Contains(violation.rule, "cmd/api") &&
			violation.importPath == integrationModule+"/internal/orchestration" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("fixture violations did not include cmd/api orchestration rule: %v", violations)
	}
}

func TestArchitectureImportBoundariesRejectsControlPlaneCouplingFixture(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		filepath.Join("cmd", "admin", "main.go"): `package admin

import "github.com/osmai4603-collab/accountant_integration/internal/engine/gateway"

var _ = gateway.NewSDKGateway
`,
		filepath.Join("internal", "engine", "gateway", "runtime.go"): `package gateway

import "github.com/osmai4603-collab/accountant_engine/storage/postgres"

var _ = postgres.New
`,
	}
	for relativePath, contents := range files {
		fullPath := filepath.Join(root, relativePath)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			t.Fatalf("create fixture directory: %v", err)
		}
		if err := os.WriteFile(fullPath, []byte(contents), 0o644); err != nil {
			t.Fatalf("write fixture %s: %v", relativePath, err)
		}
	}

	violations, err := findArchitectureViolations(root)
	if err != nil {
		t.Fatalf("scan control-plane coupling fixture: %v", err)
	}
	wantRules := []string{
		"cmd/admin must not import internal/engine/gateway",
		"accountant_engine storage adapters must not be imported by production code",
	}
	for _, want := range wantRules {
		found := false
		for _, violation := range violations {
			if violation.rule == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("fixture violations did not include rule %q: %v", want, violations)
		}
	}
}

func TestArchitectureImportBoundariesRejectsInwardDependencyFixture(t *testing.T) {
	root := t.TempDir()
	fixtureFile := filepath.Join(root, "internal", "rules", "validate.go")
	if err := os.MkdirAll(filepath.Dir(fixtureFile), 0o755); err != nil {
		t.Fatalf("create fixture directory: %v", err)
	}
	fixture := `package rules

import "github.com/osmai4603-collab/accountant_integration/internal/admin"

var _ = admin.ValidateUFISDefinition
`
	if err := os.WriteFile(fixtureFile, []byte(fixture), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	violations, err := findArchitectureViolations(root)
	if err != nil {
		t.Fatalf("scan inward dependency fixture: %v", err)
	}
	want := "internal/rules and internal/mapping must not import internal/admin"
	for _, violation := range violations {
		if violation.rule == want {
			return
		}
	}
	t.Fatalf("fixture violations did not include rule %q: %v", want, violations)
}

func TestArchitectureImportBoundariesRejectsReliabilityTransportFixture(t *testing.T) {
	root := t.TempDir()
	fixtureFile := filepath.Join(root, "internal", "reliability", "transport.go")
	if err := os.MkdirAll(filepath.Dir(fixtureFile), 0o755); err != nil {
		t.Fatalf("create fixture directory: %v", err)
	}
	fixture := `package reliability

import (
	"net/http"

	"github.com/osmai4603-collab/accountant_integration/internal/netguard"
)

var _ = http.DefaultClient
var _ = netguard.NewPublicHTTPClient
`
	if err := os.WriteFile(fixtureFile, []byte(fixture), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	violations, err := findArchitectureViolations(root)
	if err != nil {
		t.Fatalf("scan reliability transport fixture: %v", err)
	}
	want := "internal/reliability must not implement HTTP transport (use internal/outboxhttp)"
	for _, violation := range violations {
		if violation.rule == want {
			return
		}
	}
	t.Fatalf("fixture violations did not include rule %q: %v", want, violations)
}

func TestArchitectureImportBoundariesRejectsPostgresAdminImportFixture(t *testing.T) {
	root := t.TempDir()
	fixtureFile := filepath.Join(root, "internal", "persistence", "postgres", "admin", "store.go")
	if err := os.MkdirAll(filepath.Dir(fixtureFile), 0o755); err != nil {
		t.Fatalf("create fixture directory: %v", err)
	}
	fixture := `package admin

import "github.com/osmai4603-collab/accountant_integration/internal/admin"

var _ = admin.EventStore(nil)
`
	if err := os.WriteFile(fixtureFile, []byte(fixture), 0o644); err != nil {
		t.Fatalf("write forbidden fixture: %v", err)
	}

	violations, err := findArchitectureViolations(root)
	if err != nil {
		t.Fatalf("scan forbidden fixture: %v", err)
	}
	want := "persistence/postgres adapters must import internal/admin/port, not internal/admin"
	for _, violation := range violations {
		if violation.rule == want && violation.importPath == integrationModule+"/internal/admin" {
			return
		}
	}
	t.Fatalf("fixture violations did not include postgres -> admin boundary rule: %v", violations)
}

func TestArchitectureImportBoundariesRejectsAPIAdminPostgresFixture(t *testing.T) {
	root := t.TempDir()
	fixtureFile := filepath.Join(root, "cmd", "api", "main.go")
	if err := os.MkdirAll(filepath.Dir(fixtureFile), 0o755); err != nil {
		t.Fatalf("create fixture directory: %v", err)
	}
	fixture := `package api

import "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/admin"

var _ = admin.AdminStore{}
`
	if err := os.WriteFile(fixtureFile, []byte(fixture), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	violations, err := findArchitectureViolations(root)
	if err != nil {
		t.Fatalf("scan cmd/api fixture: %v", err)
	}
	want := "cmd/api must not import internal/orchestration, internal/engine/gateway, or internal/persistence/postgres/admin"
	for _, violation := range violations {
		if violation.rule == want && violation.importPath == integrationModule+"/internal/persistence/postgres/admin" {
			return
		}
	}
	t.Fatalf("fixture violations did not include rule %q: %v", want, violations)
}

func TestArchitectureImportBoundariesRejectsAdminOrchestrationPostgresFixture(t *testing.T) {
	root := t.TempDir()
	fixtureFile := filepath.Join(root, "cmd", "admin", "main.go")
	if err := os.MkdirAll(filepath.Dir(fixtureFile), 0o755); err != nil {
		t.Fatalf("create fixture directory: %v", err)
	}
	fixture := `package admin

import "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/orchestration"

var _ = orchestration.DerivationStore{}
`
	if err := os.WriteFile(fixtureFile, []byte(fixture), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	violations, err := findArchitectureViolations(root)
	if err != nil {
		t.Fatalf("scan cmd/admin fixture: %v", err)
	}
	want := "cmd/admin must not import internal/persistence/postgres/orchestration"
	for _, violation := range violations {
		if violation.rule == want && violation.importPath == integrationModule+"/internal/persistence/postgres/orchestration" {
			return
		}
	}
	t.Fatalf("fixture violations did not include rule %q: %v", want, violations)
}

func TestArchitectureImportBoundariesRejectsPostgresSiblingFixture(t *testing.T) {
	root := t.TempDir()
	fixtureFile := filepath.Join(root, "internal", "persistence", "postgres", "admin", "main.go")
	if err := os.MkdirAll(filepath.Dir(fixtureFile), 0o755); err != nil {
		t.Fatalf("create fixture directory: %v", err)
	}
	fixture := `package admin

import "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/orchestration"

var _ = orchestration.DerivationStore{}
`
	if err := os.WriteFile(fixtureFile, []byte(fixture), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	violations, err := findArchitectureViolations(root)
	if err != nil {
		t.Fatalf("scan postgres sibling fixture: %v", err)
	}
	want := "persistence/postgres packages must not import sibling persistence/postgres packages (except testutil)"
	for _, violation := range violations {
		if violation.rule == want && violation.importPath == integrationModule+"/internal/persistence/postgres/orchestration" {
			return
		}
	}
	t.Fatalf("fixture violations did not include rule %q: %v", want, violations)
}

func TestArchitectureImportBoundariesAllowsPostgresTestutilSibling(t *testing.T) {
	root := t.TempDir()
	fixtureFile := filepath.Join(root, "internal", "persistence", "postgres", "admin", "main.go")
	if err := os.MkdirAll(filepath.Dir(fixtureFile), 0o755); err != nil {
		t.Fatalf("create fixture directory: %v", err)
	}
	fixture := `package admin

import "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/testutil"

var _ = testutil.NewIsolatedIntegrationDB
`
	if err := os.WriteFile(fixtureFile, []byte(fixture), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	violations, err := findArchitectureViolations(root)
	if err != nil {
		t.Fatalf("scan postgres testutil fixture: %v", err)
	}
	for _, violation := range violations {
		if strings.Contains(violation.rule, "sibling persistence/postgres") {
			t.Fatalf("testutil exception was rejected: %v", violations)
		}
	}
}

func TestProductionCmdMustNotReadEnvironmentDirectly(t *testing.T) {
	root := t.TempDir()
	fixtureFile := filepath.Join(root, "cmd", "api", "main.go")
	if err := os.MkdirAll(filepath.Dir(fixtureFile), 0o755); err != nil {
		t.Fatalf("create env fixture directory: %v", err)
	}
	fixture := `package api

import "os"

var value = os.Getenv("DATABASE_URL")
var _, exists = os.LookupEnv("DATABASE_URL")
`
	if err := os.WriteFile(fixtureFile, []byte(fixture), 0o644); err != nil {
		t.Fatalf("write env fixture: %v", err)
	}

	violations, err := findArchitectureViolations(root)
	if err != nil {
		t.Fatalf("scan cmd env fixture: %v", err)
	}
	found := false
	for _, violation := range violations {
		if violation.rule == "production code under cmd/* must use internal/config instead of os.Getenv/os.LookupEnv" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("fixture did not detect direct environment access: %v", violations)
	}
}

func findArchitectureViolations(root string) ([]architectureViolation, error) {
	var violations []architectureViolation

	for _, topLevelDir := range []string{"cmd", "internal"} {
		rootDir := filepath.Join(root, topLevelDir)
		err := filepath.WalkDir(rootDir, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
				return nil
			}

			fileSet := token.NewFileSet()
			syntax, err := parser.ParseFile(fileSet, path, nil, 0)
			if err != nil {
				return fmt.Errorf("parse %s: %w", path, err)
			}

			relativePath, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			relativeDir := filepath.ToSlash(filepath.Dir(relativePath))
			packagePath := integrationModule
			if relativeDir != "." {
				packagePath += "/" + relativeDir
			}
			if strings.HasPrefix(relativeDir, "cmd/") {
				ast.Inspect(syntax, func(node ast.Node) bool {
					call, ok := node.(*ast.CallExpr)
					if !ok {
						return true
					}
					selector, ok := call.Fun.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					pkg, ok := selector.X.(*ast.Ident)
					if !ok || pkg.Name != "os" {
						return true
					}
					if selector.Sel.Name == "Getenv" || selector.Sel.Name == "LookupEnv" {
						violations = append(violations, architectureViolation{
							file:       filepath.ToSlash(relativePath),
							importPath: "os." + selector.Sel.Name,
							rule:       "production code under cmd/* must use internal/config instead of os.Getenv/os.LookupEnv",
						})
					}
					return true
				})
			}

			for _, spec := range syntax.Imports {
				importPath, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return fmt.Errorf("parse import in %s: %w", path, err)
				}

				relativeFile := filepath.ToSlash(relativePath)
				if importPath == engineModule || strings.HasPrefix(importPath, engineModule+"/") {
					if importPath == engineModule || !strings.HasPrefix(importPath, engineModule+"/pkg/") {
						violations = append(violations, architectureViolation{
							file: relativeFile, importPath: importPath,
							rule: "accountant_engine imports must use its public pkg/* surface",
						})
					}
					if strings.HasPrefix(importPath, engineModule+"/storage/") {
						violations = append(violations, architectureViolation{
							file: relativeFile, importPath: importPath,
							rule: "accountant_engine storage adapters must not be imported by production code",
						})
					}
					if packagePath != integrationModule+"/internal/engine/gateway" {
						violations = append(violations, architectureViolation{
							file: relativeFile, importPath: importPath,
							rule: "accountant_engine imports are restricted to internal/engine/gateway",
						})
					}
				}

				if packagePath == integrationModule+"/cmd/admin" &&
					importPath == integrationModule+"/internal/engine/gateway" {
					violations = append(violations, architectureViolation{
						file: relativeFile, importPath: importPath,
						rule: "cmd/admin must not import internal/engine/gateway",
					})
				}

				if (packagePath == integrationModule+"/internal/rules" ||
					packagePath == integrationModule+"/internal/mapping") &&
					importPath == integrationModule+"/internal/admin" {
					violations = append(violations, architectureViolation{
						file: relativeFile, importPath: importPath,
						rule: "internal/rules and internal/mapping must not import internal/admin",
					})
				}

				if packagePath == integrationModule+"/internal/contracts" ||
					packagePath == integrationModule+"/internal/engine/port" {
					if strings.HasPrefix(importPath, integrationModule+"/internal/") {
						violations = append(violations, architectureViolation{
							file: relativeFile, importPath: importPath,
							rule: "contracts and engine/port must not import internal packages",
						})
					}
				}

				if packagePath == integrationModule+"/internal/ingestion" &&
					importPath == integrationModule+"/internal/connectors" {
					violations = append(violations, architectureViolation{
						file: relativeFile, importPath: importPath,
						rule: "internal/ingestion must not import internal/connectors",
					})
				}

				if packagePath == integrationModule+"/internal/reliability" &&
					(importPath == "net/http" || importPath == integrationModule+"/internal/netguard") {
					violations = append(violations, architectureViolation{
						file: relativeFile, importPath: importPath,
						rule: "internal/reliability must not implement HTTP transport (use internal/outboxhttp)",
					})
				}

				if strings.HasPrefix(packagePath, integrationModule+"/internal/persistence/postgres/") &&
					importPath == integrationModule+"/internal/admin" {
					violations = append(violations, architectureViolation{
						file: relativeFile, importPath: importPath,
						rule: "persistence/postgres adapters must import internal/admin/port, not internal/admin",
					})
				}

				if packagePath == integrationModule+"/cmd/api" &&
					(importPath == integrationModule+"/internal/orchestration" ||
						importPath == integrationModule+"/internal/engine/gateway" ||
						importPath == integrationModule+"/internal/persistence/postgres/admin") {
					violations = append(violations, architectureViolation{
						file: relativeFile, importPath: importPath,
						rule: "cmd/api must not import internal/orchestration, internal/engine/gateway, or internal/persistence/postgres/admin",
					})
				}

				if packagePath == integrationModule+"/cmd/api" &&
					(importPath == "crypto/hmac" || importPath == "crypto/subtle") {
					violations = append(violations, architectureViolation{
						file: relativeFile, importPath: importPath,
						rule: "cmd/api must not implement request-signing crypto directly (use internal/connectors verifiers)",
					})
				}

				if packagePath == integrationModule+"/internal/admin" &&
					strings.HasPrefix(filepath.Base(relativeFile), "service") &&
					importPath == "net/http" {
					violations = append(violations, architectureViolation{
						file: relativeFile, importPath: importPath,
						rule: "internal/admin service layer must not import net/http",
					})
				}

				if packagePath == integrationModule+"/cmd/admin" &&
					importPath == integrationModule+"/internal/persistence/postgres/orchestration" {
					violations = append(violations, architectureViolation{
						file: relativeFile, importPath: importPath,
						rule: "cmd/admin must not import internal/persistence/postgres/orchestration",
					})
				}

				if strings.HasPrefix(packagePath, integrationModule+"/internal/persistence/postgres/") {
					if strings.HasPrefix(importPath, integrationModule+"/internal/persistence/postgres/") {
						importedDir := strings.TrimPrefix(importPath, integrationModule+"/internal/persistence/postgres/")
						if idx := strings.Index(importedDir, "/"); idx >= 0 {
							importedDir = importedDir[:idx]
						}
						currentDir := strings.TrimPrefix(packagePath, integrationModule+"/internal/persistence/postgres/")
						if idx := strings.Index(currentDir, "/"); idx >= 0 {
							currentDir = currentDir[:idx]
						}
						if importedDir != "" && currentDir != "" && importedDir != currentDir && importedDir != "testutil" {
							violations = append(violations, architectureViolation{
								file: relativeFile, importPath: importPath,
								rule: "persistence/postgres packages must not import sibling persistence/postgres packages (except testutil)",
							})
						}
					}
					if importPath == integrationModule+"/internal/admin" &&
						packagePath != integrationModule+"/internal/persistence/postgres/admin" &&
						packagePath != integrationModule+"/internal/persistence/postgres/ufis" {
						violations = append(violations, architectureViolation{
							file: relativeFile, importPath: importPath,
							rule: "persistence/postgres adapters must not import internal/admin except postgres/admin and postgres/ufis",
						})
					}
				}
			}
			return nil
		})
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
	}

	return violations, nil
}
