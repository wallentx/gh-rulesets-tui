package demo

import "github.com/wallentx/gh-rulesets-tui/internal/rules"

var samples = []struct {
	scope   rules.Scope
	payload string
}{
	{Repository, `{
        "name":"Protect main", "target":"branch", "enforcement":"active",
        "conditions":{"ref_name":{"include":["~DEFAULT_BRANCH"],"exclude":[]}},
        "rules":[
            {"type":"deletion"},{"type":"non_fast_forward"},
            {"type":"pull_request","parameters":{"required_approving_review_count":2,"dismiss_stale_reviews_on_push":true,"require_code_owner_review":true,"require_last_push_approval":false,"required_review_thread_resolution":true}},
            {"type":"required_status_checks","parameters":{"strict_required_status_checks_policy":true,"required_status_checks":[{"context":"build"},{"context":"unit-tests"}]}}
        ], "bypass_actors":[{"actor_type":"Team","actor_id":42,"bypass_mode":"pull_request"}]
    }`},
	{Repository, `{
        "name":"Release branches", "target":"branch", "enforcement":"evaluate",
        "conditions":{"ref_name":{"include":["refs/heads/release/**"],"exclude":[]}},
        "rules":[
            {"type":"deletion"},{"type":"non_fast_forward"},{"type":"required_signatures"},
            {"type":"pull_request","parameters":{"required_approving_review_count":1,"dismiss_stale_reviews_on_push":true,"require_code_owner_review":false,"require_last_push_approval":false,"required_review_thread_resolution":true}}
        ], "bypass_actors":[]
    }`},
	{Repository, `{
        "name":"Immutable versions", "target":"tag", "enforcement":"active",
        "conditions":{"ref_name":{"include":["refs/tags/v*"],"exclude":["refs/tags/v*-rc*"]}},
        "rules":[{"type":"deletion"},{"type":"update"}], "bypass_actors":[]
    }`},
	{Repository, `{
        "name":"Linear history", "target":"branch", "enforcement":"disabled",
        "conditions":{"ref_name":{"include":["refs/heads/feature/**"],"exclude":[]}},
        "rules":[{"type":"required_linear_history"}], "bypass_actors":[]
    }`},
	{Organization, `{
        "name":"Signed commits", "target":"branch", "enforcement":"active",
        "conditions":{
            "repository_property":{
                "include":[
                    {"name":"tier","property_values":["critical","high"]},
                    {"name":"visibility","source":"system","property_values":["private"]}
                ],
                "exclude":[{"name":"lifecycle","source":"custom","property_values":["retired"]}]
            },
            "ref_name":{"include":["~DEFAULT_BRANCH"],"exclude":[]}
        },
        "rules":[{"type":"required_signatures"}], "bypass_actors":[]
    }`},
	{Enterprise, `{
        "name":"Block large files", "target":"push", "enforcement":"active",
        "conditions":{"organization_name":{"include":["~ALL"],"exclude":[]},"repository_name":{"include":["~ALL"],"exclude":[]}},
        "rules":[{"type":"max_file_size","parameters":{"max_file_size":50}}], "bypass_actors":[]
    }`},
}
