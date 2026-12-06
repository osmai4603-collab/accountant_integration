package orchestration

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/mapping"
	"github.com/shopspring/decimal"
)

type FXRateStore struct{ pool *pgxpool.Pool }

func NewFXRateStore(pool *pgxpool.Pool) (*FXRateStore, error) {
	if pool == nil {
		return nil, errors.New("postgres fx rate: pool is required")
	}
	return &FXRateStore{pool: pool}, nil
}

func (s *FXRateStore) ResolveFXRate(ctx context.Context, fromCurrency, toCurrency string, effectiveAt time.Time, source string) (mapping.ExchangeRateQuote, error) {
	if s == nil || s.pool == nil {
		return mapping.ExchangeRateQuote{}, errors.New("postgres fx rate: store is not configured")
	}
	fromCurrency = strings.ToUpper(strings.TrimSpace(fromCurrency))
	toCurrency = strings.ToUpper(strings.TrimSpace(toCurrency))
	source = strings.TrimSpace(source)
	if effectiveAt.IsZero() {
		return mapping.ExchangeRateQuote{}, fmt.Errorf("%w: effective_at is required", mapping.ErrInvalidExchangeRate)
	}

	var row mapping.ExchangeRateQuote
	var rate decimal.Decimal
	var quotedAt time.Time
	resolvedSource := source
	query := `SELECT rate, source, quoted_at FROM fx_rates
		WHERE from_currency=$1 AND to_currency=$2 AND effective_at <= $3`
	args := []any{fromCurrency, toCurrency, effectiveAt}
	if source != "" {
		query += ` AND source=$4`
		args = append(args, source)
	}
	query += ` ORDER BY effective_at DESC, quoted_at DESC LIMIT 1`
	err := s.pool.QueryRow(ctx, query, args...).Scan(&rate, &resolvedSource, &quotedAt)
	if err != nil {
		return mapping.ExchangeRateQuote{}, fmt.Errorf("%w: no stored rate for %s/%s at %s", mapping.ErrInvalidExchangeRate, fromCurrency, toCurrency, effectiveAt.Format(time.RFC3339))
	}
	row = mapping.ExchangeRateQuote{Rate: rate, Source: resolvedSource, QuotedAt: quotedAt}
	if row.Rate.IsZero() || row.Rate.IsNegative() {
		return mapping.ExchangeRateQuote{}, fmt.Errorf("%w: stored rate must be positive", mapping.ErrInvalidExchangeRate)
	}
	return row, nil
}
