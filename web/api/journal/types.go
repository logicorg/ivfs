package journal

import (
	"fmt"
	"time"

	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/web/api/gateway"
)

// Posting is one line of a journal entry: an amount debited or credited to a
// ledger account.
type Posting struct {
	LineNumber        int    `json:"lineNumber"`
	LedgerAccountID   int64  `json:"ledgerAccountId"`
	LedgerAccountName string `json:"ledgerAccountName"`
	Kind              string `json:"kind" enum:"asset,liability,equity,income,expense"`
	// CurrencyID is the ledger account's currency, which the amount is in.
	CurrencyID int64          `json:"currencyId"`
	Amount     gateway.Amount `json:"amount"`
	Side       string         `json:"side" enum:"debit,credit"`
	// CategoryID and CategoryName are absent on a posting without a category:
	// one to an account that is neither income nor expense, or an
	// uncategorized one.
	CategoryID   *int64 `json:"categoryId,omitempty"`
	CategoryName string `json:"categoryName,omitempty"`
	// CoOwnerID tells a share balance of a joint account from the account's
	// own balances, so the person's part of an entry can be told from the
	// whole.
	CoOwnerID *int64 `json:"coOwnerId,omitempty" doc:"the co-owner whose share balance the ledger account is; absent on every other ledger account"`
}

// EntryTag is a tag of a journal entry.
type EntryTag struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Entry is a journal entry with its postings, in line order, and its tags, by
// name.
type Entry struct {
	ID          int64     `json:"id"`
	OccurredAt  time.Time `json:"occurredAt"`
	Description string    `json:"description,omitempty"`
	ExternalID  string    `json:"externalId,omitempty"`
	Status      string    `json:"status" enum:"draft,posted"`
	// CounterpartyID is absent on an entry without a counterparty.
	CounterpartyID *int64 `json:"counterpartyId,omitempty"`
	// CounterpartyName is the name of the counterparty, absent with its id.
	CounterpartyName string `json:"counterpartyName,omitempty"`
	// Flow is what the entry does with money, and is absent on one that is
	// neither an expense, an income, nor a transfer, such as a trade.
	Flow     string     `json:"flow,omitempty" enum:"expense,income,transfer"`
	Postings []Posting  `json:"postings"`
	Tags     []EntryTag `json:"tags"`
}

// EntryPage is one page of journal entries.
type EntryPage struct {
	Entries []Entry `json:"entries"`
	// Next is the after of the next page, and is absent on the last one.
	Next string `json:"next,omitempty"`
}

// EntryDetail is a journal entry with what only its detail shows.
type EntryDetail struct {
	Entry
	PostedAt  *time.Time `json:"postedAt,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
	// Transaction is the entry as the endpoints that correct an entry take it,
	// and is absent on one no transaction posts, such as a trade.
	Transaction *EntryTransaction `json:"transaction,omitempty"`
}

// ListJournalEntriesInput is the request of GET /api/journal-entries.
type ListJournalEntriesInput struct {
	LedgerAccountID int64     `query:"ledgerAccountId" minimum:"1" doc:"only entries with a posting on this ledger account"`
	CategoryIDs     []int64   `query:"categoryId,explode" doc:"only entries with a posting in any of these categories or in one under them"`
	CounterpartyID  int64     `query:"counterpartyId" minimum:"1" doc:"only entries with this counterparty"`
	Query           string    `query:"q" doc:"only entries whose description or counterparty's name contains this text, ignoring case"`
	TagIDs          []int64   `query:"tagId,explode" doc:"only entries with any of these tags"`
	Flow            string    `query:"flow" enum:"expense,income,transfer" doc:"only entries with this flow"`
	Statuses        []string  `query:"status,explode" enum:"draft,posted" doc:"only entries in any of these states; every state if omitted"`
	From            time.Time `query:"from" doc:"only entries that occurred at or after this instant"`
	To              time.Time `query:"to" doc:"only entries that occurred before this instant"`
	Descending      bool      `query:"descending" doc:"newest first"`
	Limit           int       `query:"limit" minimum:"1" maximum:"500" doc:"the size of the page; 100 if omitted"`
	After           string    `query:"after" doc:"the next of the previous page; the first page if omitted"`
}

// ListJournalEntriesOutput is the response of GET /api/journal-entries.
type ListJournalEntriesOutput struct {
	Body EntryPage
}

// RetrieveJournalEntryInput is the request of GET /api/journal-entries/{id}.
type RetrieveJournalEntryInput struct {
	ID int64 `path:"id" minimum:"1"`
}

// RetrieveJournalEntryOutput is the response of GET
// /api/journal-entries/{id}.
type RetrieveJournalEntryOutput struct {
	Body EntryDetail
}

// DeleteJournalEntryInput is the request of DELETE /api/journal-entries/{id}.
type DeleteJournalEntryInput struct {
	ID int64 `path:"id" minimum:"1"`
}

// DeleteJournalEntryOutput is the response of DELETE
// /api/journal-entries/{id}.
type DeleteJournalEntryOutput struct {
	Body gateway.Deletion
}

// newEntry is entry as the API returns it. Every workflow that
// returns entries loads each posting's ledger account and the counterparty, so
// one missing is a bug.
func newEntry(entry *model.JournalEntry) (Entry, error) {
	out := Entry{
		ID: entry.ID, OccurredAt: entry.OccurredAt, Status: string(entry.Status), CounterpartyID: entry.CounterpartyID,
		Postings: make([]Posting, 0, len(entry.Postings)), Tags: make([]EntryTag, 0, len(entry.Tags)),
	}
	if entry.CounterpartyID != nil {
		if entry.Counterparty == nil {
			return Entry{}, fmt.Errorf("journal entry %d has no counterparty loaded", entry.ID)
		}
		out.CounterpartyName = entry.Counterparty.Name
	}
	for _, tag := range entry.Tags {
		out.Tags = append(out.Tags, EntryTag{ID: tag.ID, Name: tag.Name})
	}
	if entry.Description != nil {
		out.Description = *entry.Description
	}
	if entry.ExternalID != nil {
		out.ExternalID = *entry.ExternalID
	}
	for _, posting := range entry.Postings {
		if posting.LedgerAccount == nil {
			return Entry{}, fmt.Errorf("posting %d of journal entry %d has no ledger account loaded", posting.ID, entry.ID)
		}
		line := Posting{
			LineNumber: posting.LineNumber, LedgerAccountID: posting.LedgerAccountID,
			LedgerAccountName: posting.LedgerAccount.Name, Kind: string(posting.LedgerAccount.Kind),
			CurrencyID: posting.LedgerAccount.CurrencyID, Amount: gateway.NewAmount(posting.Amount), Side: string(posting.Side),
			CoOwnerID: posting.LedgerAccount.CounterpartyID,
		}
		if posting.CategoryID != nil {
			if posting.Category == nil {
				return Entry{}, fmt.Errorf("posting %d of journal entry %d has no category loaded", posting.ID, entry.ID)
			}
			line.CategoryID, line.CategoryName = posting.CategoryID, posting.Category.Name
		}
		out.Postings = append(out.Postings, line)
	}
	out.Flow = string(entry.Flow())
	return out, nil
}

// EntryTagsForm is the whole set of tags an entry is to have.
type EntryTagsForm struct {
	TagIDs []int64 `json:"tagIds" doc:"the tags of the entry, replacing those it has; a repeated id counts once, and none clears them"`
}

// EntryTagIDs is the set of tags an entry has after a change.
type EntryTagIDs struct {
	TagIDs []int64 `json:"tagIds" doc:"the tags of the entry, each once, in ascending order"`
}

// SetJournalEntryTagsInput is the request of PUT
// /api/journal-entries/{id}/tags.
type SetJournalEntryTagsInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body EntryTagsForm
}

// SetJournalEntryTagsOutput is the response of PUT
// /api/journal-entries/{id}/tags.
type SetJournalEntryTagsOutput struct {
	Body EntryTagIDs
}
