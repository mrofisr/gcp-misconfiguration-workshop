package auth

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// MinBcryptCost is the lowest bcrypt cost the portal accepts in its account
// configuration. Terraform's bcrypt() uses 10 by default.
const MinBcryptCost = 10

const (
	maxUsernameBytes = 64
	// bcrypt only reads the first 72 bytes; longer passwords are refused
	// rather than silently truncated.
	maxPasswordBytes = 72
)

// Account is one configured sign-in identity.
type Account struct {
	Username string
	Role     Role
	hash     []byte
}

// Accounts is the fixed set of identities that may sign in.
type Accounts struct {
	byName map[string]Account
	// dummy is compared against when the username is unknown, so unknown and
	// known usernames cost the same time.
	dummy   []byte
	compare func(hash, password []byte) error
}

type accountsFile struct {
	Accounts []struct {
		Username string `json:"username"`
		Role     string `json:"role"`
		Hash     string `json:"hash"`
	} `json:"accounts"`
}

// ParseAccounts reads the PORTAL_ACCOUNTS JSON:
//
//	{"accounts":[{"username":"ayu","role":"editor","hash":"$2a$10$..."}]}
//
// It reports every problem at once and names the account each one is about.
func ParseAccounts(text string) (*Accounts, error) {
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("PORTAL_ACCOUNTS is required outside development")
	}
	var file accountsFile
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return nil, errors.New("PORTAL_ACCOUNTS is not valid JSON")
	}

	var problems []string
	var list []Account
	seen := map[string]bool{}
	hasEditor := false
	for i, entry := range file.Accounts {
		name := normalizeUsername(entry.Username)
		label := name
		if name == "" {
			label = fmt.Sprintf("account %d", i+1)
			problems = append(problems, label+" has no username")
		} else if len(name) > maxUsernameBytes {
			problems = append(problems, fmt.Sprintf("%s: username is longer than %d bytes", label, maxUsernameBytes))
		}
		if name != "" && seen[name] {
			problems = append(problems, label+" is listed twice")
		}
		seen[name] = true

		role := Role(entry.Role)
		if role != Editor && role != Viewer {
			problems = append(problems, fmt.Sprintf("%s: role must be %q or %q", label, Editor, Viewer))
		}
		if role == Editor {
			hasEditor = true
		}
		if cost, err := bcrypt.Cost([]byte(entry.Hash)); err != nil || cost < MinBcryptCost {
			problems = append(problems, fmt.Sprintf("%s: hash must be bcrypt with cost %d or more", label, MinBcryptCost))
		}
		list = append(list, Account{Username: name, Role: role, hash: []byte(entry.Hash)})
	}
	switch {
	case len(file.Accounts) == 0:
		problems = append(problems, "lists no accounts")
	case !hasEditor:
		problems = append(problems, "lists no editor")
	}
	if len(problems) > 0 {
		return nil, errors.New("PORTAL_ACCOUNTS: " + strings.Join(problems, "; "))
	}
	return newAccounts(list), nil
}

func newAccounts(list []Account) *Accounts {
	secret := make([]byte, 24)
	_, _ = rand.Read(secret)
	dummy, err := bcrypt.GenerateFromPassword(secret, MinBcryptCost)
	if err != nil {
		panic("auth: cannot create the dummy hash: " + err.Error())
	}
	accounts := &Accounts{
		byName:  make(map[string]Account, len(list)),
		dummy:   dummy,
		compare: bcrypt.CompareHashAndPassword,
	}
	for _, account := range list {
		accounts.byName[account.Username] = account
	}
	return accounts
}

// DevCredential is one local-development sign-in, shown on the dev sign-in
// page only.
type DevCredential struct {
	Username string
	Password string
	Role     Role
}

// DevCredentials are public on purpose: they work only when the portal runs
// in development mode with no PORTAL_ACCOUNTS.
var DevCredentials = []DevCredential{
	{Username: "ayu", Password: "ayu-local-dev", Role: Editor},
	{Username: "bima", Password: "bima-local-dev", Role: Viewer},
}

// DevAccounts hashes DevCredentials at startup.
func DevAccounts() *Accounts {
	list := make([]Account, 0, len(DevCredentials))
	for _, credential := range DevCredentials {
		hash, err := bcrypt.GenerateFromPassword([]byte(credential.Password), MinBcryptCost)
		if err != nil {
			panic("auth: cannot hash a dev password: " + err.Error())
		}
		list = append(list, Account{Username: credential.Username, Role: credential.Role, hash: hash})
	}
	return newAccounts(list)
}

// Authenticate checks a username and password. It always runs exactly one
// bcrypt comparison, against a dummy hash for unknown usernames, so a
// response never reveals whether the username exists.
func (a *Accounts) Authenticate(username, password string) (User, bool) {
	name := normalizeUsername(username)
	account, known := a.byName[name]
	hash := a.dummy
	if known {
		hash = account.hash
	}
	inBounds := len(name) <= maxUsernameBytes && len(password) <= maxPasswordBytes
	candidate := password
	if !inBounds {
		candidate = ""
	}
	err := a.compare(hash, []byte(candidate))
	if !known || !inBounds || err != nil {
		return User{}, false
	}
	return User{Name: account.Username, Role: account.Role}, true
}

// Lookup returns the configured account with that username.
func (a *Accounts) Lookup(username string) (User, bool) {
	account, ok := a.byName[normalizeUsername(username)]
	if !ok {
		return User{}, false
	}
	return User{Name: account.Username, Role: account.Role}, true
}

func normalizeUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}
