package clients

import "testing"

func TestVerifiedPrimaryEmail(t *testing.T) {
	mk := func(id, addr, status string) ClerkEmailAddress {
		e := ClerkEmailAddress{ID: id, EmailAddress: addr}
		e.Verification.Status = status
		return e
	}
	cases := []struct {
		name string
		u    ClerkUser
		want string
		ok   bool
	}{
		{"unverified only", ClerkUser{EmailAddresses: []ClerkEmailAddress{mk("a", "x@corp.com", "unverified")}}, "", false},
		{"no addresses", ClerkUser{}, "", false},
		{"primary unverified", ClerkUser{PrimaryEmailAddressID: "a", EmailAddresses: []ClerkEmailAddress{mk("a", "x@corp.com", "unverified"), mk("b", "me@gmail.com", "verified")}}, "", false},
		{"primary verified", ClerkUser{PrimaryEmailAddressID: "b", EmailAddresses: []ClerkEmailAddress{mk("a", "x@corp.com", "verified"), mk("b", "me@gmail.com", "verified")}}, "me@gmail.com", true},
		{"no primary id, first verified", ClerkUser{EmailAddresses: []ClerkEmailAddress{mk("a", "x@corp.com", "unverified"), mk("b", "me@gmail.com", "verified")}}, "me@gmail.com", true},
	}
	for _, c := range cases {
		got, ok := c.u.VerifiedPrimaryEmail()
		if got != c.want || ok != c.ok {
			t.Errorf("%s: got %q,%v", c.name, got, ok)
		}
	}
}
