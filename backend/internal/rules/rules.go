// Package rules applies the owner's merchant rules ("transactions from this
// merchant go in this category").
//
// Each transaction carries a match key derived from its merchant. A rule
// matches every transaction with the same key, past and future. The effective
// category is the manual one if set, else the rule's, else the bank's.
package rules

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"personalfinance/backend/internal/db"
)

// Key prefixes keep a merchant name and a description that happen to read the
// same from matching each other.
const (
	merchantPrefix    = "m:"
	descriptionPrefix = "d:"
)

// referenceTokens are labelled reference values in bank descriptions that
// differ on every transaction (e.g. Bank of America's "ID:XXXXX",
// "CONF# XXXXX"). The label is kept; the value is dropped.
var referenceTokens = regexp.MustCompile(`(?i)\b(id|conf|ref|trace)\s*[:#]\s*\S+`)

// MatchKey returns the key a rule uses to recognize "the same merchant".
//
// With a merchant name from the bank (usually present for card purchases) the
// key is that name, lowercased with punctuation and spacing normalized. Without
// one, the key is the bank description with per-transaction noise removed:
// reference values, and any word containing a digit (store numbers, dates,
// card digits, amounts). It returns "" when nothing usable is left; such
// transactions cannot have rules.
func MatchKey(merchantName *string, description string) string {
	if merchantName != nil {
		if k := normalize(*merchantName, false); k != "" {
			return merchantPrefix + k
		}
	}
	if k := normalize(referenceTokens.ReplaceAllString(description, "$1"), true); k != "" {
		return descriptionPrefix + k
	}
	return ""
}

// Label is the human-readable merchant shown for a rule.
func Label(merchantName *string, description string) string {
	if merchantName != nil && strings.TrimSpace(*merchantName) != "" {
		return strings.TrimSpace(*merchantName)
	}
	return strings.Join(strings.Fields(description), " ")
}

// normalize lowercases s and splits it into words on anything that is not a
// letter or digit. With dropDigitWords, words containing a digit are removed.
func normalize(s string, dropDigitWords bool) string {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	out := words[:0]
	for _, w := range words {
		if dropDigitWords && strings.IndexFunc(w, unicode.IsDigit) >= 0 {
			continue
		}
		out = append(out, w)
	}
	return strings.Join(out, " ")
}

// Apply brings every transaction's rule category up to date: it computes
// missing match keys, then sets rule_category_id from the matching rule (or
// clears it). q must be bound to the caller's database transaction. Callers
// run transfers.Reconcile afterwards, since a rule can move a transaction into
// or out of a transfer category.
func Apply(ctx context.Context, q *db.Queries, now string) error {
	missing, err := q.ListTransactionsMissingMatchKey(ctx)
	if err != nil {
		return fmt.Errorf("rules: list transactions without match key: %w", err)
	}
	for _, t := range missing {
		var merchant *string
		if t.MerchantName.Valid {
			merchant = &t.MerchantName.String
		}
		key := MatchKey(merchant, t.Description)
		if err := q.SetTransactionMatchKey(ctx, db.SetTransactionMatchKeyParams{
			MatchKey: sql.NullString{String: key, Valid: true},
			ID:       t.ID,
		}); err != nil {
			return fmt.Errorf("rules: set match key: %w", err)
		}
	}
	if _, err := q.ApplyRules(ctx, now); err != nil {
		return fmt.Errorf("rules: apply: %w", err)
	}
	return nil
}
