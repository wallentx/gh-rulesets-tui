package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

// propertyValues decodes both organization and repository custom properties.
// An explicit null is an unset value, distinct from an inaccessible collection.
type propertyValues map[string][]string

func (v *propertyValues) UnmarshalJSON(data []byte) error {
	var entries []struct {
		Name  string          `json:"property_name"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(data, &entries); err != nil {
		return err
	}
	if entries == nil {
		*v = nil
		return nil
	}
	props := make(propertyValues, len(entries))
	for _, entry := range entries {
		if entry.Name == "" {
			return fmt.Errorf("custom property is missing its name")
		}
		values, err := propertyStrings(entry.Value)
		if err != nil {
			return fmt.Errorf("property %q: %w", entry.Name, err)
		}
		props[entry.Name] = values
	}
	*v = props
	return nil
}

func propertyStrings(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("missing value")
	}
	switch raw[0] {
	case '[', 'n':
		var values []string
		err := json.Unmarshal(raw, &values)
		return values, err
	case '"':
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, err
		}
		return []string{value}, nil
	case '{':
		return nil, fmt.Errorf("unsupported object value")
	default:
		// Preserve the exact JSON representation of booleans and numbers.
		return []string{string(raw)}, nil
	}
}

// Repositories requests only the inventories needed by the filter. GitHub
// returns the repository identity alongside each set of custom properties.
func (Client) Repositories(ctx context.Context, org string, needCustom, needSystem bool) ([]rules.Repository, error) {
	s, err := rules.ParseScope("org:" + org)
	if err != nil || s.Name != org {
		return nil, fmt.Errorf("invalid organization name %q", org)
	}
	if !needCustom {
		return repositoryMetadata(ctx, org, needSystem)
	}
	repos, err := repositoryProperties(ctx, org)
	if err != nil || !needSystem {
		return repos, err
	}
	metadata, err := repositoryMetadata(ctx, org, true)
	if err != nil {
		return nil, err
	}
	return mergeRepositoryData(org, repos, metadata)
}

// A repository rename or different permission levels can produce inconsistent
// inventories. Never let missing data satisfy an exclusion.
func mergeRepositoryData(org string, repos, metadata []rules.Repository) ([]rules.Repository, error) {
	mismatch := fmt.Errorf("repository and property lists differ for %s, check repository access and refresh", org)
	if len(repos) != len(metadata) {
		return nil, mismatch
	}
	byID := make(map[int64]rules.Repository, len(metadata))
	for _, r := range metadata {
		byID[r.ID] = r
	}
	for i, r := range repos {
		info, ok := byID[r.ID]
		if !ok || !strings.EqualFold(info.FullName, r.FullName) {
			return nil, mismatch
		}
		repos[i].System = info.System
		delete(byID, r.ID)
	}
	return repos, nil
}

func repositoryProperties(ctx context.Context, org string) ([]rules.Repository, error) {
	path := "orgs/" + org + "/properties/values?per_page=100"
	data, err := rest(ctx, "GET", path, nil, "--paginate", "--slurp")
	if err != nil {
		return nil, fmt.Errorf("read repository properties for %s: %w", org, err)
	}
	var pages [][]struct {
		ID         int64          `json:"repository_id"`
		FullName   string         `json:"repository_full_name"`
		Properties propertyValues `json:"properties"`
	}
	if err := json.Unmarshal(data, &pages); err != nil {
		return nil, fmt.Errorf("decode repository properties for %s: %w", org, err)
	}
	if len(pages) == 0 {
		return nil, fmt.Errorf("missing repository properties response for %s", org)
	}
	var repos []rules.Repository
	for _, page := range pages {
		if page == nil {
			return nil, fmt.Errorf("missing repository properties page for %s", org)
		}
		for _, row := range page {
			if row.ID <= 0 || row.FullName == "" || row.Properties == nil {
				return nil, fmt.Errorf("incomplete repository properties for %s, check custom property access", org)
			}
			repos = append(repos, rules.Repository{ID: row.ID, FullName: row.FullName, Custom: row.Properties})
		}
	}
	return repos, nil
}

// Project the small set of system fields before buffering gh output. The full
// repository response also includes links, permissions, owners and licenses.
const repositoryProjection = `map({id,full_name,system:(
	{name,visibility,archived,fork,private,disabled,is_template,default_branch,topics}
	+ (if has("language") then {language} else {} end)
)})`

func repositoryMetadata(ctx context.Context, org string, needSystem bool) ([]rules.Repository, error) {
	path := "orgs/" + org + "/repos?type=all&per_page=100"
	projection := "map({id,full_name})"
	if needSystem {
		projection = repositoryProjection
	}
	data, err := rest(ctx, "GET", path, nil, "--paginate", "--jq", projection)
	if err != nil {
		return nil, fmt.Errorf("list repositories for %s: %w", org, err)
	}

	// gh --jq emits one array per page and cannot be used with --slurp.
	dec := json.NewDecoder(bytes.NewReader(data))
	var repos []rules.Repository
	for {
		var page []struct {
			ID       int64                      `json:"id"`
			FullName string                     `json:"full_name"`
			System   map[string]json.RawMessage `json:"system"`
		}
		if err := dec.Decode(&page); err == io.EOF && dec.InputOffset() > 0 {
			break
		} else if err != nil {
			return nil, fmt.Errorf("decode repository metadata for %s: %w", org, err)
		}
		if page == nil {
			return nil, fmt.Errorf("missing repository metadata page for %s", org)
		}
		for _, row := range page {
			if row.ID <= 0 || row.FullName == "" || (needSystem && row.System == nil) {
				return nil, fmt.Errorf("incomplete repository metadata for %s, check repository access", org)
			}
			if !needSystem {
				repos = append(repos, rules.Repository{ID: row.ID, FullName: row.FullName})
				continue
			}
			system := make(map[string][]string, len(row.System)+1)
			for key, raw := range row.System {
				if key != "language" && string(raw) == "null" {
					continue
				}
				values, err := propertyStrings(raw)
				if err != nil {
					return nil, fmt.Errorf("decode %s for %s: %w", key, row.FullName, err)
				}
				system[key] = values
			}
			if topics, ok := system["topics"]; ok {
				system["topic"] = topics
			}
			repos = append(repos, rules.Repository{ID: row.ID, FullName: row.FullName, System: system})
		}
	}
	return repos, nil
}
