package postgres

import "testing"

func TestDatabaseURLWithCredentials(t *testing.T) {
	got, err := databaseURLWithCredentials("postgres://db:5432/emma?sslmode=disable", "emma", "secret")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := "postgres://emma:secret@db:5432/emma?sslmode=disable"
	if got != want {
		t.Fatalf("databaseURLWithCredentials() = %q, want %q", got, want)
	}
}

func TestDatabaseURLWithCredentialsEscapesCredentials(t *testing.T) {
	got, err := databaseURLWithCredentials("postgres://db:5432/emma?sslmode=disable", "em/ma", "sec@ret")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := "postgres://em%2Fma:sec%40ret@db:5432/emma?sslmode=disable"
	if got != want {
		t.Fatalf("databaseURLWithCredentials() = %q, want %q", got, want)
	}
}

func TestDatabaseURLWithCredentialsKeepsExistingURL(t *testing.T) {
	input := "postgres://db:5432/emma?sslmode=disable"
	got, err := databaseURLWithCredentials(input, "", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got != input {
		t.Fatalf("databaseURLWithCredentials() = %q, want %q", got, input)
	}
}
