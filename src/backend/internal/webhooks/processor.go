package webhooks

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

type Processor struct {
	Repo        Repository
	HTTP        *http.Client
	BatchSize   int
	MaxIntentos int
	BackoffBase time.Duration
	Now         func() time.Time
}

func (p *Processor) RunOnce(ctx context.Context) error {
	if p.Repo == nil {
		return nil
	}
	batch := p.BatchSize
	if batch <= 0 {
		batch = 10
	}
	entregas, err := p.Repo.Claim(ctx, batch)
	if err != nil {
		return fmt.Errorf("claim webhooks: %w", err)
	}
	for _, entrega := range entregas {
		status, err := p.enviar(ctx, entrega)
		if err == nil {
			_ = p.Repo.MarkDone(ctx, entrega.ID, status)
			continue
		}
		if entrega.Intentos >= p.maxIntentos() {
			_ = p.Repo.MarkFailed(ctx, entrega.ID, status, err.Error())
			continue
		}
		_ = p.Repo.MarkRetry(ctx, entrega.ID, status, err.Error(), p.nextAttempt(entrega.Intentos))
	}
	return nil
}

func (p *Processor) enviar(ctx context.Context, entrega Entrega) (int, error) {
	ts := strconv.FormatInt(p.now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(entrega.Secret))
	_, _ = mac.Write([]byte(ts + "." + string(entrega.Payload)))
	firma := hex.EncodeToString(mac.Sum(nil))

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, entrega.URL, bytes.NewReader(entrega.Payload))
	if err != nil {
		return 0, fmt.Errorf("crear request webhook: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "FlowFacture-Webhooks/1.0")
	req.Header.Set("X-FlowFacture-Event", entrega.Evento)
	req.Header.Set("X-FlowFacture-Delivery", entrega.ID)
	req.Header.Set("X-FlowFacture-Signature", fmt.Sprintf("t=%s,v1=%s", ts, firma))

	client := p.HTTP
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("enviar webhook: %w", err)
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return res.StatusCode, fmt.Errorf("webhook status %d", res.StatusCode)
	}
	return res.StatusCode, nil
}

func (p *Processor) maxIntentos() int {
	if p.MaxIntentos > 0 {
		return p.MaxIntentos
	}
	return 5
}

func (p *Processor) nextAttempt(intentos int) time.Time {
	if intentos < 1 {
		intentos = 1
	}
	base := p.BackoffBase
	if base <= 0 {
		base = 30 * time.Second
	}
	if intentos > 6 {
		intentos = 6
	}
	delay := base * time.Duration(1<<uint(intentos-1))
	if delay > time.Hour {
		delay = time.Hour
	}
	return p.now().Add(delay)
}

func (p *Processor) now() time.Time {
	if p.Now != nil {
		return p.Now().UTC()
	}
	return time.Now().UTC()
}
