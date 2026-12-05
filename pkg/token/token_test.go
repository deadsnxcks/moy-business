package token

import "testing"

func TestGenerate(t *testing.T) {
	raw, hash, err := Generate()
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	if raw == "" || hash == "" {
		t.Fatal("token or hash is empty")
	}

	if raw == hash {
		t.Fatal("hash must differ from the raw token")
	}

	if Hash(raw) != hash {
		t.Fatal("hash does not match the raw token")
	}
}

func TestGenerateUnique(t *testing.T) {
	first, _, err := Generate()
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	second, _, err := Generate()
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	if first == second {
		t.Fatal("tokens must be unique")
	}
}
