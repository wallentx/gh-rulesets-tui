// Package github manages rulesets through the user's authenticated GitHub CLI.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

// Client runs gh directly. Its zero value uses the gh executable on PATH.
type Client struct{}

func host() string {
	if h := os.Getenv("GH_HOST"); h != "" {
		return h
	}
	return "github.com"
}

// CurrentRepo resolves gh's selected repository, including GH_REPO. A checkout
// may use a different host than a standalone gh api request would use.
func CurrentRepo(ctx context.Context) (string, error) {
	data, err := run(ctx, nil, "repo", "view", "--json", "nameWithOwner,url")
	if err != nil {
		return "", err
	}
	var repo struct {
		NameWithOwner string
		URL           string
	}
	if err := json.Unmarshal(data, &repo); err != nil {
		return "", fmt.Errorf("decode gh repo view: %w", err)
	}
	u, err := url.Parse(repo.URL)
	if err != nil || u.Host == "" || repo.NameWithOwner == "" {
		return "", errors.New("gh repo view returned an incomplete repository")
	}
	if !strings.EqualFold(u.Host, host()) {
		return "", fmt.Errorf("repository is on %s, set GH_HOST=%s to use it", u.Host, u.Host)
	}
	return repo.NameWithOwner, nil
}

func endpoint(s rules.Scope) (string, error) {
	scope, err := rules.ParseScope(s.String())
	if err != nil || s != scope {
		return "", fmt.Errorf("invalid ruleset scope %q", s)
	}
	switch s.Kind {
	case "repo":
		return "repos/" + s.Name + "/rulesets", nil
	case "org":
		return "orgs/" + s.Name + "/rulesets", nil
	case "enterprise":
		return "enterprises/" + s.Name + "/rulesets", nil
	default:
		return "", fmt.Errorf("unknown scope kind %q", s.Kind)
	}
}

// List returns summaries only. Repository results include inherited rulesets.
func (Client) List(ctx context.Context, s rules.Scope) ([]rules.Ruleset, error) {
	path, err := endpoint(s)
	if err != nil {
		return nil, err
	}
	if s.Kind == "enterprise" {
		return listEnterprise(ctx, s.Name)
	}
	path += "?per_page=100"
	if s.Kind == "repo" {
		path += "&includes_parents=true"
	}
	data, err := rest(ctx, "GET", path, nil, "--paginate", "--slurp")
	if err != nil {
		return nil, err
	}
	var pages [][]rules.Ruleset
	if err := json.Unmarshal(data, &pages); err != nil {
		return nil, fmt.Errorf("decode ruleset list: %w", err)
	}
	var all []rules.Ruleset
	for _, page := range pages {
		all = append(all, page...)
	}
	return all, nil
}

// REST only exposes individual enterprise rulesets for reading. Use the
// Enterprise.rulesets connection and alias fields to their REST equivalents.
const enterpriseQuery = `query($slug: String!, $endCursor: String) {
  enterprise(slug: $slug) {
    rulesets(first: 100, after: $endCursor) {
      nodes { id: databaseId name target enforcement updated_at: updatedAt }
      pageInfo { hasNextPage endCursor }
    }
  }
}`

func listEnterprise(ctx context.Context, slug string) ([]rules.Ruleset, error) {
	data, err := run(ctx, nil, "api", "graphql", "--hostname", host(),
		"--paginate", "--slurp", "-f", "query="+enterpriseQuery, "-f", "slug="+slug)
	if err != nil {
		return nil, err
	}
	var pages []struct {
		Data struct {
			Enterprise struct {
				Rulesets *struct{ Nodes []rules.Ruleset }
			}
		}
		Errors []struct{ Message string }
	}
	if err := json.Unmarshal(data, &pages); err != nil {
		return nil, fmt.Errorf("decode enterprise ruleset list: %w", err)
	}
	var all []rules.Ruleset
	for _, page := range pages {
		if len(page.Errors) != 0 {
			return nil, fmt.Errorf("enterprise rulesets: %s", page.Errors[0].Message)
		}
		connection := page.Data.Enterprise.Rulesets
		if connection == nil {
			return nil, fmt.Errorf("cannot read %s rulesets, check enterprise access", slug)
		}
		for _, r := range connection.Nodes {
			if r.ID <= 0 {
				return nil, errors.New("enterprise ruleset missing its database ID")
			}
			r.Source, r.SourceType = slug, "Enterprise"
			r.Target = strings.ToLower(r.Target)
			r.Enforcement = strings.ToLower(r.Enforcement)
			all = append(all, r)
		}
	}
	return all, nil
}

func (Client) Get(ctx context.Context, s rules.Scope, id int64) (rules.Ruleset, error) {
	path, err := endpoint(s)
	if err != nil {
		return rules.Ruleset{}, err
	}
	if id <= 0 {
		return rules.Ruleset{}, errors.New("expected a positive ruleset ID")
	}
	path += "/" + strconv.FormatInt(id, 10)
	if s.Kind == "repo" {
		path += "?includes_parents=true"
	}
	return request(ctx, "GET", path, id, nil)
}

// Save creates a ruleset for ID zero and updates an existing ruleset otherwise.
func (Client) Save(ctx context.Context, s rules.Scope, id int64, payload json.RawMessage) (rules.Ruleset, error) {
	path, err := endpoint(s)
	if err != nil {
		return rules.Ruleset{}, err
	}
	if id < 0 || !json.Valid(payload) || bytes.TrimSpace(payload)[0] != '{' {
		return rules.Ruleset{}, errors.New("expected a nonnegative ruleset ID and JSON object")
	}
	if id == 0 {
		return request(ctx, "POST", path, id, payload)
	}
	return request(ctx, "PUT", path+"/"+strconv.FormatInt(id, 10), id, payload)
}

func request(ctx context.Context, method, path string, id int64, body []byte) (rules.Ruleset, error) {
	data, err := rest(ctx, method, path, body)
	if err != nil {
		return rules.Ruleset{}, err
	}
	var result rules.Ruleset
	if err := json.Unmarshal(data, &result); err != nil {
		return rules.Ruleset{}, fmt.Errorf("decode ruleset: %w", err)
	}
	if result.ID <= 0 || (id != 0 && result.ID != id) {
		return rules.Ruleset{}, errors.New("GitHub returned an unexpected ruleset ID")
	}
	result.Payload = data
	return result, nil
}

func rest(ctx context.Context, method, path string, body []byte, flags ...string) ([]byte, error) {
	args := []string{"api", path, "--hostname", host(), "--method", method,
		"-H", "Accept: application/vnd.github+json", "-H", "X-GitHub-Api-Version: 2022-11-28"}
	if body != nil {
		args = append(args, "--input", "-")
	}
	return run(ctx, body, append(args, flags...)...)
}

func run(ctx context.Context, body []byte, args ...string) ([]byte, error) {
	// #nosec G204 -- Fixed executable, validated scope segments, and no shell. JSON goes via stdin.
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_FORCE_TTY=", "GH_DEBUG=", "NO_COLOR=1")
	cmd.Stdin = bytes.NewReader(body)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	data, err := cmd.Output()
	if err == nil {
		return data, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if errors.Is(err, exec.ErrNotFound) {
		return nil, errors.New("install GitHub CLI (gh) and run gh auth login")
	}
	message := strings.TrimSpace(stderr.String())
	if message == "" {
		return nil, fmt.Errorf("gh %s: %w", args[0], err)
	}

	// gh sends a status summary to stderr and REST validation details to stdout.
	var failure struct{ Errors []json.RawMessage }
	if json.Unmarshal(data, &failure) == nil {
		for _, item := range failure.Errors {
			var detail struct{ Message string }
			if json.Unmarshal(item, &detail) != nil {
				// REST may return a plain string instead of a validation object.
				_ = json.Unmarshal(item, &detail.Message)
			}
			if detail.Message != "" && !strings.Contains(message, detail.Message) {
				message += " · " + detail.Message
			}
		}
	}
	return nil, errors.New(message)
}
