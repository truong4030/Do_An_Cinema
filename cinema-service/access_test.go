package main

import (
	"net/http/httptest"
	"testing"
)

func TestPolicyDeniesInvalidEdits(t *testing.T) {
	rules := []capability{
		{Code: "permission_manage", Locked: true, Eligible: []string{"admin"}},
		{Code: "ticket_view", Eligible: operators},
		{Code: "ticket_issue", Eligible: operators, Requires: []string{"ticket_view"}},
	}
	blank := func() map[string][]string {
		return map[string][]string{"admin": {"permission_manage"}, "manager_staff": {}, "ticket_staff": {}}
	}
	check := func(grants map[string][]string, ok bool) {
		t.Helper()
		if err := validateGrants(rules, grants); (err == nil) != ok {
			t.Fatalf("grants %v, got %v", grants, err)
		}
	}
	check(blank(), true)
	for _, tc := range []struct {
		role string
		new  []string
	}{
		{"customer", []string{}}, {"ticket_staff", []string{"permission_manage"}},
		{"manager_staff", []string{"ticket_issue"}}, {"admin", []string{}},
		{"admin", []string{"permission_manage", "ticket_issue"}},
		{"ticket_staff", []string{"ticket_view", "ticket_view"}},
		{"manager_staff", []string{"unknown"}}, {"admin", nil},
	} {
		grants := blank()
		grants[tc.role] = tc.new
		check(grants, false)
	}
	grants := blank()
	grants["ticket_staff"] = []string{"ticket_view", "ticket_issue"}
	check(grants, true)
}

func TestAccessRoutesRequireAuthentication(t *testing.T) {
	mux := (&server{secret: []byte("test")}).routes()
	for _, tc := range [][2]string{{"GET", "me"}, {"GET", "history"}, {"GET", "policy"}, {"PUT", "policy"}, {"GET", "assignments"}, {"PUT", "assignments/" + legacyID}} {
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, httptest.NewRequest(tc[0], "/api/v1/admin/cinemas/access/"+tc[1], nil))
		if res.Code != 401 {
			t.Fatalf("%v got %d", tc, res.Code)
		}
	}
}
