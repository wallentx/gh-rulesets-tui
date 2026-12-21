package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

// Execute the test binary as gh, so subprocess tests run offline on every OS.
func TestMain(m *testing.M) {
	path := os.Getenv("RULESETS_TEST_CALL")
	if path == "" {
		os.Exit(m.Run())
	}
	body, _ := io.ReadAll(os.Stdin)
	call, _ := json.Marshal(invocation{Args: os.Args[1:], Body: string(body)})
	if err := os.WriteFile(path, call, 0600); err != nil {
		panic(err)
	}
	fmt.Print(os.Getenv("RULESETS_TEST_OUTPUT"))
	if failure := os.Getenv("RULESETS_TEST_ERROR"); failure != "" {
		fmt.Fprintln(os.Stderr, failure)
		os.Exit(1)
	}
	os.Exit(0)
}

type invocation struct {
	Args []string
	Body string
}

func fakeGH(t *testing.T, output string) func() invocation {
	t.Helper()
	dir := t.TempDir()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := "gh"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.Link(binary, filepath.Join(dir, name)); err != nil {
		// Android may not support hard links, or the binary can live on another volume.
		data, err := os.ReadFile(binary)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0700); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, "call.json")
	t.Setenv("PATH", dir)
	t.Setenv("GH_HOST", "git.example.org")
	t.Setenv("RULESETS_TEST_CALL", path)
	t.Setenv("RULESETS_TEST_OUTPUT", output)
	t.Setenv("RULESETS_TEST_ERROR", "")
	return func() invocation {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var got invocation
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
}

func TestList(t *testing.T) {
	for _, tc := range []struct {
		scope rules.Scope
		path  string
	}{
		{rules.Scope{Kind: "repo", Name: "octo/app"}, "repos/octo/app/rulesets?per_page=100&includes_parents=true"},
		{rules.Scope{Kind: "org", Name: "octo"}, "orgs/octo/rulesets?per_page=100"},
	} {
		t.Run(tc.scope.Kind, func(t *testing.T) {
			call := fakeGH(t, `[[{"id":2,"source_type":"Organization","source":"octo"}],[{"id":3}]]`)
			rows, err := (Client{}).List(t.Context(), tc.scope)
			if err != nil || len(rows) != 2 || rows[0].ID != 2 || rows[1].ID != 3 || rows[0].Payload != nil {
				t.Fatalf("got %+v, %v", rows, err)
			}
			if rows[0].Inherited(tc.scope) != (tc.scope.Kind == "repo") {
				t.Fatalf("wrong inheritance for %+v", rows[0])
			}
			args := call().Args
			for _, arg := range []string{"api", tc.path, "--hostname", "git.example.org", "GET", "--paginate", "--slurp"} {
				if !slices.Contains(args, arg) {
					t.Fatalf("missing %s in %v", arg, args)
				}
			}
		})
	}
}

func TestEnterpriseList(t *testing.T) {
	scope := rules.Scope{Kind: "enterprise", Name: "octo"}
	call := fakeGH(t, `[
	  {"data":{"enterprise":{"rulesets":{"nodes":[{"id":12,"name":"Build","target":"PUSH","enforcement":"EVALUATE"}]}}}},
	  {"data":{"enterprise":{"rulesets":{"nodes":[{"id":14,"name":"Admin","target":"REPOSITORY","enforcement":"ACTIVE"}]}}}}
	]`)
	rows, err := (Client{}).List(t.Context(), scope)
	if err != nil || len(rows) != 2 || rows[0].ID != 12 || rows[0].Target != "push" ||
		rows[0].Enforcement != "evaluate" || rows[1].Target != "repository" ||
		rows[1].Source != "octo" || rows[1].SourceType != "Enterprise" {
		t.Fatalf("got %+v, %v", rows, err)
	}
	args := strings.Join(call().Args, " ")
	for _, needle := range []string{"api graphql", "slug=octo", "--paginate", "id: databaseId", "pageInfo { hasNextPage endCursor }"} {
		if !strings.Contains(args, needle) {
			t.Fatalf("missing %q in %s", needle, args)
		}
	}
	t.Setenv("RULESETS_TEST_OUTPUT", `[{"data":{"enterprise":null}}]`)
	if _, err := (Client{}).List(t.Context(), scope); err == nil {
		t.Fatal("missing enterprise should report an access error")
	}
}

func TestSingleRuleset(t *testing.T) {
	const result = `{"id":42,"name":"main","rules":[{"type":"future_rule"}]}`
	const body = `{"name":"main","conditions":{"ref_name":{"include":["{repo}"]}}}`
	call := fakeGH(t, result)
	client := Client{}
	for _, tc := range []struct {
		scope rules.Scope
		path  string
	}{
		{rules.Scope{Kind: "repo", Name: "octo/app"}, "repos/octo/app/rulesets"},
		{rules.Scope{Kind: "org", Name: "octo"}, "orgs/octo/rulesets"},
		{rules.Scope{Kind: "enterprise", Name: "octo"}, "enterprises/octo/rulesets"},
	} {
		for _, method := range []string{"GET", "POST", "PUT"} {
			t.Run(tc.scope.Kind+"/"+method, func(t *testing.T) {
				var r rules.Ruleset
				var err error
				path := tc.path
				switch method {
				case "GET":
					path += "/42"
					if tc.scope.Kind == "repo" {
						path += "?includes_parents=true"
					}
					r, err = client.Get(t.Context(), tc.scope, 42)
				case "POST":
					r, err = client.Save(t.Context(), tc.scope, 0, json.RawMessage(body))
				case "PUT":
					path += "/42"
					r, err = client.Save(t.Context(), tc.scope, 42, json.RawMessage(body))
				}
				if err != nil || r.Name != "main" || string(r.Payload) != result {
					t.Fatalf("got %+v, %v", r, err)
				}
				got := call()
				if got.Args[1] != path || !slices.Contains(got.Args, method) {
					t.Fatalf("unexpected invocation %+v", got)
				}
				if method != "GET" && (got.Body != body || !slices.Contains(got.Args, "--input") || slices.Contains(got.Args, body)) {
					t.Fatalf("expected JSON on stdin, got %+v", got)
				}
			})
		}
	}
}

func TestErrors(t *testing.T) {
	fakeGH(t, `{"errors":[{"message":"invalid ref_name"},"name required"]}`)
	s := rules.Scope{Kind: "org", Name: "octo"}
	c := Client{}
	t.Setenv("RULESETS_TEST_ERROR", "gh: invalid ruleset (HTTP 422)")
	_, err := c.Save(t.Context(), s, 1, json.RawMessage(`{}`))
	if err == nil || !strings.Contains(err.Error(), "invalid ref_name") ||
		!strings.Contains(err.Error(), "name required") || !strings.Contains(err.Error(), "422") {
		t.Fatalf("expected validation details, got %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.Get(ctx, s, 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	t.Setenv("RULESETS_TEST_ERROR", "")
	t.Setenv("RULESETS_TEST_OUTPUT", `{"id":2}`)
	if _, err := c.Get(t.Context(), s, 1); err == nil {
		t.Fatal("expected mismatched ID error")
	}
	if _, err := c.Save(t.Context(), rules.Scope{Kind: "org", Name: "../octo"}, 2, json.RawMessage(`{}`)); err == nil {
		t.Fatal("accepted invalid scope")
	}
}

func TestCurrentRepo(t *testing.T) {
	fakeGH(t, `{"nameWithOwner":"octo/app","url":"https://git.example.org/octo/app"}`)
	if repo, err := CurrentRepo(t.Context()); err != nil || repo != "octo/app" {
		t.Fatalf("got %q, %v", repo, err)
	}
	t.Setenv("GH_HOST", "")
	if _, err := CurrentRepo(t.Context()); err == nil || !strings.Contains(err.Error(), "GH_HOST=git.example.org") {
		t.Fatalf("expected host mismatch, got %v", err)
	}
}
