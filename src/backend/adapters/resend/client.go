package resend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/notificaciones"
)

const defaultEndpoint = "https://api.resend.com/emails"

type Client struct {
	apiKey   string
	from     string
	replyTo  string
	endpoint string
	http     *http.Client
}

func NewClient(apiKey, from, replyTo string) *Client {
	return NewClientWithEndpoint(apiKey, from, replyTo, defaultEndpoint)
}

func NewClientWithEndpoint(apiKey, from, replyTo, endpoint string) *Client {
	if endpoint == "" {
		endpoint = defaultEndpoint
	}
	return &Client{
		apiKey: apiKey, from: from, replyTo: replyTo, endpoint: endpoint,
		http: &http.Client{Timeout: 10 * time.Second},
	}
}

type envioRequest struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	HTML    string   `json:"html,omitempty"`
	Text    string   `json:"text,omitempty"`
	ReplyTo string   `json:"reply_to,omitempty"`
}

type envioResponse struct {
	ID    string `json:"id"`
	Error string `json:"message"`
}

func (c *Client) Enviar(ctx context.Context, msg notificaciones.Mensaje) error {
	if strings.TrimSpace(c.apiKey) == "" {
		return fmt.Errorf("resend: RESEND_API_KEY vacia")
	}
	if strings.TrimSpace(c.from) == "" {
		return fmt.Errorf("resend: EMAIL_FROM vacio")
	}
	if strings.TrimSpace(msg.To) == "" {
		return fmt.Errorf("resend: destinatario vacio")
	}

	payload, err := json.Marshal(envioRequest{
		From: c.from, To: []string{msg.To}, Subject: msg.Subject,
		HTML: msg.HTML, Text: msg.Text, ReplyTo: c.replyTo,
	})
	if err != nil {
		return fmt.Errorf("resend: codificar request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("resend: crear request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	if msg.IdempotencyKey != "" {
		req.Header.Set("Idempotency-Key", msg.IdempotencyKey)
	}

	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("resend: enviar: %w", err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var parsed envioResponse
		_ = json.Unmarshal(body, &parsed)
		motivo := strings.TrimSpace(parsed.Error)
		if motivo == "" {
			motivo = strings.TrimSpace(string(body))
		}
		return fmt.Errorf("resend: status %d: %s", res.StatusCode, motivo)
	}
	return nil
}

var _ notificaciones.Sender = (*Client)(nil)
