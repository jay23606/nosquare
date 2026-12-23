package store

import (
	"context"
	"encoding/binary"
	"io"
)

// Content is something that is stored as gzip and may be large. It is read in pieces, each in a transaction of its own:
// a slow reader holds neither much memory nor a connection to the database, and a right that is withdrawn ends the
// reading.
type Content struct {
	Size  int64 // of the stored bytes
	query string
	key   []any
}

const piece = 64 << 10

// Read returns the stored bytes from offset on, size of them.
func (s *Store) Read(ctx context.Context, actor Actor, c Content, offset, size int64) io.Reader {
	return &reader{ctx: ctx, store: s, actor: actor, content: c, next: offset, end: offset + size}
}

type reader struct {
	ctx       context.Context
	store     *Store
	actor     Actor
	content   Content
	next, end int64
	data      []byte
}

func (r *reader) Read(target []byte) (int, error) {
	if len(r.data) == 0 {
		if r.next >= r.end {
			return 0, io.EOF
		}
		size := min(piece, r.end-r.next)
		if err := r.store.As(r.ctx, r.actor, func(tx *Tx) error {
			return tx.tx.QueryRow(r.ctx, r.content.query, append([]any{r.next + 1, size}, r.content.key...)...).Scan(&r.data)
		}); err != nil {
			return 0, err
		}
		if int64(len(r.data)) != size {
			return 0, io.ErrUnexpectedEOF
		}
		r.next += size
	}
	n := copy(target, r.data)
	r.data = r.data[n:]
	return n, nil
}

// Packed is a file of a version as it is stored.
type Packed struct {
	Content
	Raw int64  // size of the file
	CRC uint32 // of the file
}

const (
	gzipHead = 10 // Pack writes neither name nor comment
	gzipTail = 8  // checksum and size
)

// Deflated returns the compressed file without the frame of gzip, which is what a zip archive holds too.
func (s *Store) Deflated(ctx context.Context, actor Actor, p Packed) (content io.Reader, size int64) {
	size = p.Size - gzipHead - gzipTail
	return s.Read(ctx, actor, p.Content, gzipHead, size), size
}

// Packed describes the files of a version by their hash, without their content.
func (t *Tx) Packed(ctx context.Context, v Version) (map[string]Packed, error) {
	type row struct {
		Hash      string
		Size, Raw int64
		CRC       []byte
	}
	rows, err := collect[row](ctx, t, `select encode(hash, 'hex'), length(data)::bigint, raw_size, substring(data from length(data) - 7 for 4)
		from blobs where building_id = $1 and encode(hash, 'hex') = any ($2)`, v.BuildingID, v.hashes())
	if err != nil {
		return nil, err
	}
	result := make(map[string]Packed, len(rows))
	for _, r := range rows {
		result[r.Hash] = Packed{Content{r.Size, `select substring(data from $1::int for $2::int) from blobs
			where building_id = $3 and hash = decode($4, 'hex')`, []any{v.BuildingID, r.Hash}}, r.Raw, binary.LittleEndian.Uint32(r.CRC)}
	}
	return result, nil
}
