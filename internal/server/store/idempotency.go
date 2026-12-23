package store

import "context"

// SavedResponse is the first answer to a request with an Idempotency-Key. Status 0 means that it is still running.
type SavedResponse struct {
	RequestHash []byte
	Status      int
	Headers     map[string]string
	Body        []byte
}

// BeginKey reserves a key. first is false when it is taken; then the saved answer is returned.
func (t *Tx) BeginKey(ctx context.Context, key string, requestHash []byte) (saved SavedResponse, first bool, err error) {
	// a request that has not ended after five minutes was cut off by a crash
	if err := t.exec(ctx, `delete from idempotency_keys where account_id = $1 and key = $2
		and (created_at < now() - interval '24 hours' or (status = 0 and created_at < now() - interval '5 minutes'))`, t.actor.account, key); err != nil {
		return saved, false, err
	}
	tag, err := t.tx.Exec(ctx, `insert into idempotency_keys (account_id, key, request_hash) values ($1, $2, $3) on conflict do nothing`,
		t.actor.account, key, requestHash)
	if err != nil || tag.RowsAffected() == 1 {
		return saved, err == nil, err
	}
	saved, err = single[SavedResponse](ctx, t, `select request_hash, status, headers, response from idempotency_keys where account_id = $1 and key = $2`,
		t.actor.account, key)
	return saved, false, err
}

// KnowsKey tells whether a request with this key has been made before.
func (t *Tx) KnowsKey(ctx context.Context, key string) (known bool, err error) {
	err = t.tx.QueryRow(ctx, `select exists (select from idempotency_keys where account_id = $1 and key = $2
		and created_at > now() - interval '24 hours')`, t.actor.account, key).Scan(&known)
	return known, err
}

// FinishKey keeps the answer for repeated requests. An account has room for a number of answers and bytes; the oldest
// go first, and the one just given stays in any case.
func (t *Tx) FinishKey(ctx context.Context, key string, r SavedResponse, maxKeys int, maxBytes int64) error {
	if err := t.exec(ctx, `delete from idempotency_keys k using (
			select key, row_number() over latest as n, sum(length(response)) over latest as bytes from idempotency_keys
			where account_id = $1 and key <> $2 and status <> 0 window latest as (order by created_at desc, key)) o
		where k.account_id = $1 and k.key = o.key and (o.n >= $3 or o.bytes > $4)`,
		t.actor.account, key, maxKeys, maxBytes-int64(len(r.Body))); err != nil {
		return err
	}
	return t.one(ctx, `update idempotency_keys set status = $3, headers = $4, response = $5 where account_id = $1 and key = $2`,
		t.actor.account, key, r.Status, r.Headers, r.Body)
}

// DropKey releases a key whose request has failed.
func (t *Tx) DropKey(ctx context.Context, key string) error {
	return t.exec(ctx, `delete from idempotency_keys where account_id = $1 and key = $2`, t.actor.account, key)
}
