package domain

import (
	"testing"
	"time"
)

func TestRoleRankOrdering(t *testing.T) {
	if !(RoleOwner.Rank() > RoleAdmin.Rank() && RoleAdmin.Rank() > RoleMember.Rank()) {
		t.Fatal("expected owner > admin > member")
	}
	if Role("bogus").Rank() != 0 {
		t.Error("unknown role should rank 0")
	}
}

func TestRoleAtLeast(t *testing.T) {
	cases := []struct {
		have, min Role
		want      bool
	}{
		{RoleOwner, RoleAdmin, true},
		{RoleAdmin, RoleAdmin, true},
		{RoleMember, RoleAdmin, false},
		{RoleAdmin, RoleOwner, false},
		{RoleMember, RoleMember, true},
	}
	for _, c := range cases {
		if got := c.have.AtLeast(c.min); got != c.want {
			t.Errorf("%s.AtLeast(%s) = %v, want %v", c.have, c.min, got, c.want)
		}
	}
}

func TestEndpointKeyActive(t *testing.T) {
	if !(EndpointKey{}).Active() {
		t.Error("a key with no RevokedAt should be active")
	}
	now := time.Now()
	if (EndpointKey{RevokedAt: &now}).Active() {
		t.Error("a revoked key should not be active")
	}
}
