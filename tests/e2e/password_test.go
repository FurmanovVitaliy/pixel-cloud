package e2e

import "testing"

func TestLoginValueIsThePages(t *testing.T) {
	t.Parallel()

	// Computed by the page's own code (WebCrypto, frontend/src/entities/keys/lib/password.ts — loginValue).
	const want = "c22996a62c310ede877295e631b5ae87cfdb3908f45b69fdc0186aef0999ce00"

	got, err := loginValue(" Player@Example.com ", "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}

	if got != want {
		t.Fatalf("loginValue = %s, want %s", got, want)
	}
}
