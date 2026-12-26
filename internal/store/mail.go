package store

import "context"

// MailSettings are entered in the register. APIKey is secret: it must not be
// logged, sent to a client or put in a backup.
type MailSettings struct {
	APIKey string
	From   string
	To     string
}

// MailSettings returns ErrNotFound if nothing is saved.
func (s *Store) MailSettings(ctx context.Context) (MailSettings, error) {
	var m MailSettings
	err := s.pool.QueryRow(ctx, `select api_key, sender, recipient from mail_settings`).Scan(&m.APIKey, &m.From, &m.To)
	return m, translate(err)
}

func (s *Store) SaveMailSettings(ctx context.Context, m MailSettings) error {
	_, err := s.pool.Exec(ctx, `
		insert into mail_settings (api_key, sender, recipient) values ($1, $2, $3)
		on conflict (only_one) do update set api_key = excluded.api_key, sender = excluded.sender, recipient = excluded.recipient`,
		m.APIKey, m.From, m.To)
	return err
}
