// Package demo provides an isolated, in-memory ruleset workshop.
package demo

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"sync"

	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

var (
	Repository   = rules.Scope{Kind: "repo", Name: "orbit/atlas"}
	Organization = rules.Scope{Kind: "org", Name: "orbit"}
	Enterprise   = rules.Scope{Kind: "enterprise", Name: "northstar"}
)

type Client struct {
	mu     sync.Mutex
	nextID int64
	data   map[rules.Scope]map[int64]rules.Ruleset
}

func New() *Client {
	c := &Client{nextID: 100, data: make(map[rules.Scope]map[int64]rules.Ruleset)}
	for _, sample := range samples {
		if _, err := c.Save(context.Background(), sample.scope, 0, json.RawMessage(sample.payload)); err != nil {
			panic(err)
		}
	}
	return c
}

// The three example scopes share one hierarchy. Additional scopes start empty.
func parents(s rules.Scope) []rules.Scope {
	switch s {
	case Repository:
		return []rules.Scope{s, Organization, Enterprise}
	case Organization:
		return []rules.Scope{s, Enterprise}
	default:
		return []rules.Scope{s}
	}
}

func (c *Client) List(_ context.Context, s rules.Scope) ([]rules.Ruleset, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []rules.Ruleset
	for _, source := range parents(s) {
		for _, r := range c.data[source] {
			r.Payload = nil
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (c *Client) Get(_ context.Context, s rules.Scope, id int64) (rules.Ruleset, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, source := range parents(s) {
		if r, ok := c.data[source][id]; ok {
			return r, nil
		}
	}
	return rules.Ruleset{}, errors.New("unknown demo policy")
}

func (c *Client) Save(_ context.Context, s rules.Scope, id int64, payload json.RawMessage) (rules.Ruleset, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var r rules.Ruleset
	if err := json.Unmarshal(payload, &r); err != nil {
		return r, err
	}
	if id == 0 {
		c.nextID++
		id = c.nextID
	} else if _, ok := c.data[s][id]; !ok {
		return r, errors.New("edit this policy at its source")
	}
	if c.data[s] == nil {
		c.data[s] = make(map[int64]rules.Ruleset)
	}
	r.ID, r.Source, r.Payload = id, s.Name, payload
	r.SourceType = map[string]string{"repo": "Repository", "org": "Organization", "enterprise": "Enterprise"}[s.Kind]
	c.data[s][id] = r
	return r, nil
}
