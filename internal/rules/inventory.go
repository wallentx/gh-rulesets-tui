package rules

// Repository holds the property values visible to the authenticated account.
// Keep custom and built-in fields separate even when their names coincide.
type Repository struct {
	ID             int64
	FullName       string
	Custom, System map[string][]string
}

type Organization struct {
	ID     int64
	Login  string
	Custom map[string][]string
}

type PropertyFilter struct {
	Name   string   `json:"name"`
	Source string   `json:"source"`
	Values []string `json:"property_values"`
}

type PropertyFilters struct {
	Include []PropertyFilter `json:"include"`
	Exclude []PropertyFilter `json:"exclude"`
}

// Evidence records actual values that satisfied an inclusion or avoided an exclusion.
type Evidence struct {
	Name, Source string
	Values       []string
	Exclusion    bool
}
