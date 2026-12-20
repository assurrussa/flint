package oidc

import (
	"encoding/json"
	"net/http"
	"time"

	"go.laravel.com/crypt"
)

type loginAttempt struct {
	State, Verifier, Nonce, Target string
}

type envelope struct {
	Name    string          `json:"name"`
	Expires time.Time       `json:"expires"`
	Data    json.RawMessage `json:"data"`
}

func readCookie(r *http.Request, name string) string {
	cookies := r.CookiesNamed(name)
	if len(cookies) != 1 {
		return ""
	}
	return cookies[0].Value
}

func setCookie(w http.ResponseWriter, name, value string) {
	age := int(lifetime.Seconds())
	if value == "" {
		age = -1
	}
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Secure: true, HttpOnly: true, Path: "/", MaxAge: age, SameSite: http.SameSiteLaxMode,
	})
}

func writePrivate(w http.ResponseWriter, r *http.Request, name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(envelope{Name: name, Expires: time.Now().Add(lifetime), Data: data})
	if err != nil {
		return err
	}
	encoded, err := crypt.EncryptString(r.Context(), string(raw))
	if err != nil {
		return err
	}
	if len(encoded) > 3800 {
		return errDenied
	}
	setCookie(w, name, encoded)
	return nil
}

func readPrivate(r *http.Request, name string, out any) error {
	cookie := readCookie(r, name)
	if cookie == "" || len(cookie) > 3800 {
		return errDenied
	}
	raw, err := crypt.DecryptString(r.Context(), cookie)
	if err != nil {
		return errDenied
	}
	var item envelope
	if json.Unmarshal([]byte(raw), &item) != nil || item.Name != name || !time.Now().Before(item.Expires) {
		return errDenied
	}
	return json.Unmarshal(item.Data, out)
}
