package auth

import (
	"encoding/json"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

var hashCache = map[string]string{}

func testHash(t *testing.T, password string) string {
	t.Helper()
	if hash, ok := hashCache[password]; ok {
		return hash
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), MinBcryptCost)
	if err != nil {
		t.Fatal(err)
	}
	hashCache[password] = string(hash)
	return string(hash)
}

// accountsJSON builds a config from username, role pairs; each password is
// "<username>-password".
func accountsJSON(t *testing.T, pairs ...string) string {
	t.Helper()
	type entry struct {
		Username string `json:"username"`
		Role     string `json:"role"`
		Hash     string `json:"hash"`
	}
	var list []entry
	for i := 0; i < len(pairs); i += 2 {
		list = append(list, entry{pairs[i], pairs[i+1], testHash(t, pairs[i]+"-password")})
	}
	out, err := json.Marshal(map[string]any{"accounts": list})
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestParseAccounts(t *testing.T) {
	good := accountsJSON(t, "ayu", "editor", "bima", "viewer")
	accounts, err := ParseAccounts(good)
	if err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	if user, ok := accounts.Lookup("BIMA"); !ok || user != bima {
		t.Errorf("Lookup(BIMA) = %v %v", user, ok)
	}

	lowCost, _ := bcrypt.GenerateFromPassword([]byte("x"), 4)
	tests := map[string]struct {
		config string
		want   string
	}{
		"missing":        {"", "PORTAL_ACCOUNTS is required"},
		"not json":       {"{accounts", "not valid JSON"},
		"unknown field":  {`{"accounts":[],"extra":1}`, "not valid JSON"},
		"empty":          {`{"accounts":[]}`, "lists no accounts"},
		"no editor":      {accountsJSON(t, "bima", "viewer"), "lists no editor"},
		"duplicate":      {accountsJSON(t, "ayu", "editor", "AYU", "viewer"), "ayu is listed twice"},
		"bad role":       {accountsJSON(t, "ayu", "editor", "eve", "admin"), `eve: role must be "editor" or "viewer"`},
		"plain password": {`{"accounts":[{"username":"ayu","role":"editor","hash":"hunter2"}]}`, "ayu: hash must be bcrypt"},
		"low cost":       {`{"accounts":[{"username":"ayu","role":"editor","hash":"` + string(lowCost) + `"}]}`, "ayu: hash must be bcrypt with cost 10"},
		"no username":    {`{"accounts":[{"username":"","role":"editor","hash":"` + testHash(t, "x") + `"}]}`, "account 1 has no username"},
	}
	for name, test := range tests {
		_, err := ParseAccounts(test.config)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: error %v, want it to contain %q", name, err, test.want)
		}
	}

	// Every problem is reported at once.
	_, err = ParseAccounts(`{"accounts":[{"username":"eve","role":"admin","hash":"x"}]}`)
	if err == nil || !strings.Contains(err.Error(), "role must be") || !strings.Contains(err.Error(), "hash must be") || !strings.Contains(err.Error(), "no editor") {
		t.Errorf("problems not all reported: %v", err)
	}
}

func TestAuthenticate(t *testing.T) {
	accounts, err := ParseAccounts(accountsJSON(t, "ayu", "editor", "bima", "viewer"))
	if err != nil {
		t.Fatal(err)
	}
	comparisons := 0
	compare := accounts.compare
	accounts.compare = func(hash, password []byte) error {
		comparisons++
		return compare(hash, password)
	}

	tests := []struct {
		name, username, password string
		want                     User
		ok                       bool
	}{
		{"right", "ayu", "ayu-password", ayu, true},
		{"case and spaces", "  Ayu ", "ayu-password", ayu, true},
		{"wrong password", "ayu", "nope", User{}, false},
		{"unknown user", "mallory", "ayu-password", User{}, false},
		{"password too long", "ayu", strings.Repeat("a", 73), User{}, false},
		{"username too long", strings.Repeat("a", 65), "x", User{}, false},
		{"empty", "", "", User{}, false},
	}
	for _, test := range tests {
		before := comparisons
		got, ok := accounts.Authenticate(test.username, test.password)
		if ok != test.ok || got != test.want {
			t.Errorf("%s: (%v, %v), want (%v, %v)", test.name, got, ok, test.want, test.ok)
		}
		if comparisons-before != 1 {
			t.Errorf("%s: %d hash comparisons, want exactly 1", test.name, comparisons-before)
		}
	}
}

func TestDevAccounts(t *testing.T) {
	accounts := DevAccounts()
	for _, credential := range DevCredentials {
		user, ok := accounts.Authenticate(credential.Username, credential.Password)
		if !ok || user.Role != credential.Role {
			t.Errorf("dev account %s: (%v, %v)", credential.Username, user, ok)
		}
	}
	if len(DevCredentials) != 2 || DevCredentials[0].Role != Editor || DevCredentials[1].Role != Viewer {
		t.Errorf("dev credentials = %+v, want ayu editor and bima viewer", DevCredentials)
	}
}
