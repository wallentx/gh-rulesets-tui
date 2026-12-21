package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

const organizationsQuery = `query($slug: String!, $endCursor: String) {
  enterprise(slug: $slug) {
    organizations(first: 100, after: $endCursor) {
      nodes { id: databaseId login }
      pageInfo { hasNextPage endCursor }
    }
  }
}`

// Organizations lists the enterprise's visible organizations. The custom
// properties endpoint includes the organization ID and login, so a property
// filter only needs one paginated query.
func (Client) Organizations(ctx context.Context, enterprise string, needCustom bool) ([]rules.Organization, error) {
	s, err := rules.ParseScope("enterprise:" + enterprise)
	if err != nil || s.Name != enterprise {
		return nil, fmt.Errorf("invalid enterprise slug %q", enterprise)
	}

	var orgs []rules.Organization
	if needCustom {
		orgs, err = organizationsWithProperties(ctx, enterprise)
	} else {
		orgs, err = enterpriseOrganizations(ctx, enterprise)
	}
	if err != nil {
		return nil, err
	}
	for _, org := range orgs {
		scope, err := rules.ParseScope("org:" + org.Login)
		if err != nil || scope.Name != org.Login || org.ID <= 0 {
			return nil, errors.New("enterprise returned an invalid organization login or ID")
		}
	}
	return orgs, nil
}

func enterpriseOrganizations(ctx context.Context, enterprise string) ([]rules.Organization, error) {
	data, err := run(ctx, nil, "api", "graphql", "--hostname", host(),
		"--paginate", "--slurp", "-f", "query="+organizationsQuery, "-f", "slug="+enterprise)
	if err != nil {
		return nil, fmt.Errorf("list enterprise organizations: %w", err)
	}
	var pages []struct {
		Data struct {
			Enterprise struct {
				Organizations struct{ Nodes []rules.Organization }
			}
		}
		Errors []struct{ Message string }
	}
	if err := json.Unmarshal(data, &pages); err != nil {
		return nil, fmt.Errorf("decode enterprise organizations: %w", err)
	}
	var orgs []rules.Organization
	for _, page := range pages {
		if len(page.Errors) != 0 {
			return nil, fmt.Errorf("enterprise organizations: %s", page.Errors[0].Message)
		}
		nodes := page.Data.Enterprise.Organizations.Nodes
		if nodes == nil {
			return nil, fmt.Errorf("cannot read organizations for %s, check enterprise access", enterprise)
		}
		orgs = append(orgs, nodes...)
	}
	return orgs, nil
}

func organizationsWithProperties(ctx context.Context, enterprise string) ([]rules.Organization, error) {
	path := "enterprises/" + enterprise + "/org-properties/values?per_page=100"
	data, err := rest(ctx, "GET", path, nil, "--paginate", "--slurp")
	if err != nil {
		return nil, fmt.Errorf("read organization properties for %s: %w", enterprise, err)
	}
	var pages [][]struct {
		ID         int64          `json:"organization_id"`
		Login      string         `json:"organization_login"`
		Properties propertyValues `json:"properties"`
	}
	if err := json.Unmarshal(data, &pages); err != nil {
		return nil, fmt.Errorf("decode enterprise organization properties: %w", err)
	}
	var orgs []rules.Organization
	for _, page := range pages {
		for _, item := range page {
			if item.Properties == nil {
				return nil, fmt.Errorf("missing custom property data for organization %q", item.Login)
			}
			orgs = append(orgs, rules.Organization{ID: item.ID, Login: item.Login, Custom: item.Properties})
		}
	}
	return orgs, nil
}
