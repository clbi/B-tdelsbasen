package store

import (
	"testing"
)

func TestInquiriesAreMailedOnceAndDeletedWhenOld(t *testing.T) {
	ctx := t.Context()
	s := filled(t)
	s.mustExec(t, `insert into inquiries (article_number, article_name, name, contact, message, status, created_at, closed_at) values
		('IMP-501', 'Impeller', 'ny', '070', '', 'new', now(), null),
		('GONE', 'Borta', 'gammal', '070', '', 'new', now() - interval '1 year', null),
		('IMP-501', 'Impeller', 'nyss avslutad', '070', '', 'closed', now() - interval '1 year', now() - interval '89 days'),
		('IMP-501', 'Impeller', 'avslutad', '070', '', 'closed', now() - interval '1 year', now() - interval '91 days')`)

	unmailed, err := s.UnmailedInquiries(ctx)
	if err != nil || len(unmailed) != 1 || unmailed[0].Name != "ny" {
		t.Fatalf("got %+v, %v", unmailed, err)
	}
	if err := s.InquiryMailed(ctx, unmailed[0].ID); err != nil {
		t.Fatal(err)
	}
	if again, err := s.UnmailedInquiries(ctx); err != nil || len(again) != 0 {
		t.Fatalf("got %+v, %v", again, err)
	}

	if err := s.DeleteOldInquiries(ctx); err != nil {
		t.Fatal(err)
	}
	// A restored backup leaves inquiries as they are.
	if err := s.Replace(ctx, backup(t, s)); err != nil {
		t.Fatal(err)
	}
	left, err := s.Inquiries(ctx, 10, 0)
	if err != nil || len(left) != 3 || left[0].Name != "ny" || left[1].Name != "gammal" || left[1].ArticleID != nil || left[2].Name != "nyss avslutad" {
		t.Fatalf("got %+v, %v", left, err)
	}
}
