package notificaciones

import (
	"context"
	"fmt"
	"time"
)

type Processor struct {
	Outbox      Outbox
	Sender      Sender
	BatchSize   int
	MaxIntentos int
	BackoffBase time.Duration
	Now         func() time.Time
}

func (p *Processor) RunOnce(ctx context.Context) error {
	if p.Outbox == nil || p.Sender == nil {
		return nil
	}
	batch := p.BatchSize
	if batch <= 0 {
		batch = 10
	}
	msgs, err := p.Outbox.Claim(ctx, batch)
	if err != nil {
		return fmt.Errorf("claim emails: %w", err)
	}
	for _, msg := range msgs {
		if err := p.Sender.Enviar(ctx, msg); err != nil {
			if msg.Intentos >= p.maxIntentos() {
				_ = p.Outbox.MarkFailed(ctx, msg.ID, err.Error())
				continue
			}
			_ = p.Outbox.MarkRetry(ctx, msg.ID, err.Error(), p.nextAttempt(msg.Intentos))
			continue
		}
		_ = p.Outbox.MarkDone(ctx, msg.ID)
	}
	return nil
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
		base = time.Minute
	}
	if intentos > 6 {
		intentos = 6
	}
	delay := base * time.Duration(1<<uint(intentos-1))
	if delay > time.Hour {
		delay = time.Hour
	}
	now := time.Now().UTC()
	if p.Now != nil {
		now = p.Now().UTC()
	}
	return now.Add(delay)
}
