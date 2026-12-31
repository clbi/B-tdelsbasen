package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrTooMany protects the staff from a flood of inquiries, whoever sends them.
var ErrTooMany = errors.New("too many inquiries right now")

const maxInquiriesPerHour = 30

// NamePlaceholder stands for the customer's name in a suggested answer, since
// the assistant that writes it is not told the name.
const NamePlaceholder = "{namn}"

type InquiryInput struct {
	Name    string `json:"name"`
	Contact string `json:"contact"` // phone number or email address
	Message string `json:"message"`
}

type Inquiry struct {
	ID int64 `json:"id"`
	InquiryInput
	ArticleNumber string    `json:"article_number"`
	ArticleName   string    `json:"article_name"`
	ArticleID     *int64    `json:"article_id"` // nil if the article number is gone
	Status        string    `json:"status"`     // new, answered or closed
	CreatedAt     time.Time `json:"created_at"`
	ReplyDraft    string    `json:"reply_draft"` // suggested by an AI assistant, or empty; may contain NamePlaceholder
}

const selectInquiry = `
	select i.id, i.name, i.contact, i.message, i.article_number, i.article_name, a.id, i.status, i.created_at, i.reply_draft
	from inquiries i left join articles a on a.article_number = i.article_number and a.deleted_at is null `

func scanInquiry(row pgx.CollectableRow) (Inquiry, error) {
	var i Inquiry
	err := row.Scan(&i.ID, &i.Name, &i.Contact, &i.Message, &i.ArticleNumber, &i.ArticleName, &i.ArticleID, &i.Status, &i.CreatedAt, &i.ReplyDraft)
	return i, err
}

// CreateInquiry does not find an article that is hidden or deleted.
func (s *Store) CreateInquiry(ctx context.Context, articleID int64, in InquiryInput) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		// One at a time, so that the count holds.
		if _, err := tx.Exec(ctx, `lock table inquiries in share row exclusive mode`); err != nil {
			return err
		}
		var recent int
		if err := tx.QueryRow(ctx, `select count(*) from inquiries where created_at > now() - interval '1 hour'`).Scan(&recent); err != nil {
			return err
		}
		if recent >= maxInquiriesPerHour {
			return ErrTooMany
		}
		tag, err := tx.Exec(ctx, `
			insert into inquiries (article_number, article_name, name, contact, message)
			select article_number, name, $2, $3, $4 from articles where id = $1 and visible_on_web and deleted_at is null`,
			articleID, strings.TrimSpace(in.Name), strings.TrimSpace(in.Contact), strings.TrimSpace(in.Message))
		if err != nil {
			return translate(err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// Inquiries returns those that need an answer first, and then the latest first.
func (s *Store) Inquiries(ctx context.Context, limit, offset int) ([]Inquiry, error) {
	rows, err := s.pool.Query(ctx, selectInquiry+`
		order by array_position(array['new', 'answered', 'closed'], i.status), i.created_at desc, i.id desc limit $1 offset $2`, limit, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanInquiry)
}

// NewInquiries returns those that need an answer, the one that has waited longest first.
func (s *Store) NewInquiries(ctx context.Context, limit int) ([]Inquiry, error) {
	rows, err := s.pool.Query(ctx, selectInquiry+`where i.status = 'new' order by i.id limit $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanInquiry)
}

// SaveReplyDraft replaces the suggested answer to a new inquiry.
func (s *Store) SaveReplyDraft(ctx context.Context, id int64, text string) error {
	tag, err := s.pool.Exec(ctx, `update inquiries set reply_draft = $2 where id = $1 and status = 'new'`, id, strings.TrimSpace(text))
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return translate(err)
}

func (s *Store) CountNewInquiries(ctx context.Context) (n int, err error) {
	err = s.pool.QueryRow(ctx, `select count(*) from inquiries where status = 'new'`).Scan(&n)
	return n, err
}

func (s *Store) SetInquiryStatus(ctx context.Context, id int64, status string) error {
	tag, err := s.pool.Exec(ctx, `
		update inquiries set status = $2, closed_at = case when $2 = 'closed' then coalesce(closed_at, now()) end
		where id = $1`, id, status)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return translate(err)
}

func (s *Store) DeleteInquiry(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `delete from inquiries where id = $1`, id)
	return err
}

// DeleteOldInquiries removes customers' personal data 90 days after their inquiry
// was closed. The catalogue promises this to customers. Backups keep them longer.
func (s *Store) DeleteOldInquiries(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `delete from inquiries where closed_at < now() - interval '90 days'`)
	return err
}

// UnmailedInquiries returns new inquiries that the firm has not been mailed
// about. Older ones are left out, so that they don't all arrive on the day that
// mail is set up.
func (s *Store) UnmailedInquiries(ctx context.Context) ([]Inquiry, error) {
	rows, err := s.pool.Query(ctx, selectInquiry+`
		where i.mailed_at is null and i.status = 'new' and i.created_at > now() - interval '3 days' order by i.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanInquiry)
}

func (s *Store) InquiryMailed(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `update inquiries set mailed_at = now() where id = $1`, id)
	return err
}
