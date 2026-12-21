package models

import "go.laravel.com/mail"

func (u User) MailAddress() mail.Address {
	return mail.Address{Name: u.Name, Email: u.Email}
}

func (u User) HasVerifiedEmail() bool       { return u.EmailVerifiedAt != nil }
func (u User) EmailForVerification() string { return u.Email }
