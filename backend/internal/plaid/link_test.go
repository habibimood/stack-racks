package plaid_test

import (
	"context"
	"testing"

	"personalfinance/backend/internal/plaid"
	"personalfinance/backend/internal/plaid/plaidtest"
)

func TestLinkTokenCreateCustomization(t *testing.T) {
	for _, name := range []string{"", "template_abc"} {
		fake, client := plaidtest.New(t, "production")
		client.SetLinkCustomization(name)
		if _, err := client.LinkTokenCreate(context.Background(), plaid.LinkTokenRequest{DaysRequested: 730}); err != nil {
			t.Fatal(err)
		}
		fake.Mu.Lock()
		got, ok := fake.Bodies["/link/token/create"]["link_customization_name"]
		fake.Mu.Unlock()
		switch {
		case name == "" && ok:
			t.Errorf("sent link_customization_name %v without one configured", got)
		case name != "" && got != name:
			t.Errorf("link_customization_name = %v, want %q", got, name)
		}
	}
}
