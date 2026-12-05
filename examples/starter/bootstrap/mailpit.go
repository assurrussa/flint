package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"time"

	"github.com/assurrussa/flint"
)

var (
	errMailpitAddress  = errors.New("FLINT_AUTH_MAILPIT_ADDR must be a numeric loopback address with a port")
	errMailpitRejected = errors.New("flint: Mailpit rejected preview mail")
)

type mailpitSender struct {
	address netip.AddrPort
	client  *http.Client
}

func newMailpitSender(address string) (flint.AuthMailSender, error) {
	parsedAddress, err := netip.ParseAddrPort(address)
	if err != nil {
		return nil, errMailpitAddress
	}
	sender := &mailpitSender{
		address: parsedAddress,
		client: &http.Client{
			Transport: &http.Transport{}, // Do not use HTTP_PROXY for preview mail.
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
			Timeout: 3 * time.Second,
		},
	}
	if err := sender.Validate(); err != nil {
		return nil, err
	}
	return sender, nil
}

func (*mailpitSender) LocalPreviewOnly() {}

func (s *mailpitSender) Validate() error {
	ip := s.address.Addr()
	if !ip.IsLoopback() || ip.Zone() != "" || s.address.Port() == 0 || s.client == nil {
		return errMailpitAddress
	}
	return nil
}

func (s *mailpitSender) Send(ctx context.Context, delivery flint.AuthMailDelivery) error {
	if err := s.Validate(); err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{
		"From":    map[string]string{"Email": "flint@example.test"},
		"To":      []map[string]string{{"Email": delivery.To}},
		"Subject": delivery.Subject,
		"Text":    delivery.Text,
		"HTML":    delivery.HTML,
	})
	if err != nil {
		return errMailpitRejected
	}
	ctx, cancel := context.WithDeadline(ctx, delivery.ExpiresAt)
	defer cancel()
	endpoint := "http://" + s.address.String() + "/api/v1/send"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return errMailpitRejected
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := s.client.Do(request)
	if err != nil {
		return flint.ErrAuthMailUnknown
	}
	defer func() { _ = response.Body.Close() }()

	switch status := response.StatusCode; {
	case status == http.StatusOK:
		var receipt struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(io.LimitReader(response.Body, 1024)).Decode(&receipt); err == nil && receipt.ID != "" {
			return nil
		}
		return flint.ErrAuthMailUnknown
	case status == http.StatusTooManyRequests:
		return flint.ErrAuthMailRetry
	case status >= http.StatusMultipleChoices && status < http.StatusInternalServerError:
		return errMailpitRejected
	default:
		return flint.ErrAuthMailUnknown
	}
}
