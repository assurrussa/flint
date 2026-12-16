package staffprofiles

import (
	"regexp"
	"strings"
)

var (
	fieldKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	targetIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
)

// reservedCredentialFields blocks identity, authentication, MFA, session, and RBAC fields
// both when configuring the module and when handling HTTP mutations.
var reservedCredentialFields = map[string]bool{
	"id":                    true,
	"user_id":               true,
	"admin_id":              true,
	"account_id":            true,
	"staff_id":              true,
	"principal":             true,
	"namespace":             true,
	"subject":               true,
	"email":                 true,
	"password":              true,
	"password_hash":         true,
	"password_confirmation": true,
	"mfa":                   true,
	"mfa_secret":            true,
	"totp":                  true,
	"totp_secret":           true,
	"recovery_code":         true,
	"recovery_codes":        true,
	"role":                  true,
	"roles":                 true,
	"owner":                 true,
	"is_owner":              true,
	"permission":            true,
	"permissions":           true,
	"security_version":      true,
	"session":               true,
	"sessions":              true,
	"token":                 true,
	"tokens":                true,
	"sso":                   true,
	"sso_subject":           true,
	"api_key":               true,
	"secret":                true,
}

var reservedCredentialPrefixes = []string{
	"password_",
	"mfa_",
	"totp_",
	"recovery_",
	"sso_",
	"token_",
	"secret_",
	"permission_",
	"role_",
}

// IsReservedField reports whether key belongs to the hard credential/access denylist.
func IsReservedField(key string) bool {
	norm := strings.ToLower(strings.TrimSpace(key))
	if norm == "" {
		return true
	}
	if reservedCredentialFields[norm] {
		return true
	}
	for _, prefix := range reservedCredentialPrefixes {
		if strings.HasPrefix(norm, prefix) {
			return true
		}
	}
	return false
}

func validFieldKey(key string) bool {
	return fieldKeyPattern.MatchString(key)
}

func validTargetID(id string) bool {
	return targetIDPattern.MatchString(id)
}
