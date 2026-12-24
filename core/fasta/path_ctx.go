// core/fasta/path_ctx.go
package fasta

import (
	"bytes"
	"context"
	"errors"
	"fmt"
)

// StreamChunksPathCtx opens path, scans FASTA, and emits overlapped chunks.
// With chunking enabled, sequence is emitted with a rolling window and the full
// FASTA record is not buffered. With chunking disabled, the full record is
// emitted as one Record and is therefore buffered until its next header/EOF.
// Cancellation via ctx is honored between input fragments and between chunks.
//
// chunkSize <= 0  → whole record as one chunk (no overlap considered)
// overlap < 0     → treated as 0
//
// emit is called for each chunk. Return a non-nil error (e.g., ctx.Err()) to stop early.
func StreamChunksPathCtx(
	ctx context.Context,
	path string,
	chunkSize, overlap int,
	emit func(Record) error,
) error {
	if overlap < 0 {
		overlap = 0
	}
	rc, err := openReader(path)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()

	if chunkSize <= 0 || overlap >= chunkSize {
		err = streamWholeRecords(ctx, rc, emit)
	} else {
		err = streamRollingChunks(ctx, rc, chunkSize, overlap, emit)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// handOffSize is the record size from which the read buffer is given to the
// consumer instead of copied.
const handOffSize = 1 << 20

// checkBeforeHeader rejects input with content before the first header, which
// means that it is not FASTA.
func checkBeforeHeader(index int, line []byte) error {
	if index < 0 && len(bytes.TrimSpace(line)) > 0 {
		return errors.New("not a FASTA file: text before the first '>' header")
	}
	return nil
}

// recordID returns the name in a header, or a positional name if it has none.
func recordID(header []byte, index int) string {
	if id := parseHeaderID(header); id != "" {
		return id
	}
	return fmt.Sprintf("record_%d", index+1)
}

func streamWholeRecords(ctx context.Context, r interface {
	Read([]byte) (int, error)
}, emit func(Record) error,
) error {
	var (
		id    string
		index = -1
		seq   = make([]byte, 0, 1<<20)
	)

	flush := func() error {
		if id == "" {
			return nil
		}
		rec := Record{ID: id, Seq: seq, Index: index}
		if len(seq) >= handOffSize {
			seq = nil // the consumer owns it now
		} else {
			rec.Seq = append([]byte(nil), seq...)
		}
		return emit(rec)
	}

	err := scanFASTALines(
		ctx, r,
		func(header []byte) error {
			if err := flush(); err != nil {
				return err
			}
			index++
			id = recordID(header, index)
			seq = seq[:0]
			return nil
		},
		func(line []byte) error {
			if id == "" {
				return checkBeforeHeader(index, line)
			}
			seq = appendNormalizedSeqLine(seq, line)
			return nil
		},
	)
	if err != nil {
		return err
	}
	return flush()
}

func streamRollingChunks(ctx context.Context, r interface {
	Read([]byte) (int, error)
}, chunkSize, overlap int, emit func(Record) error,
) error {
	step := chunkSize - overlap
	if step <= 0 {
		return streamWholeRecords(ctx, r, emit)
	}

	var (
		id             string
		index          = -1
		window         = make([]byte, 0, chunkSize+1)
		windowStart    int
		totalLen       int
		lastEmittedEnd int
		emittedChunk   bool
	)

	reset := func(newID string) {
		id = newID
		index++
		window = window[:0]
		windowStart = 0
		totalLen = 0
		lastEmittedEnd = 0
		emittedChunk = false
	}

	emitChunk := func(start, end int, seq []byte) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if err := emit(Record{ID: id, Seq: append([]byte(nil), seq...), Offset: start, Index: index}); err != nil {
			return err
		}
		lastEmittedEnd = end
		emittedChunk = true
		return nil
	}

	flush := func() error {
		if id == "" {
			return nil
		}
		if !emittedChunk {
			if err := emit(Record{ID: id, Seq: append([]byte(nil), window...), Index: index}); err != nil {
				return err
			}
			return nil
		}
		if lastEmittedEnd < totalLen {
			return emitChunk(windowStart, totalLen, window)
		}
		return nil
	}

	appendSeq := func(line []byte) error {
		if id == "" {
			return checkBeforeHeader(index, line)
		}
		before := len(window)
		window = appendNormalizedSeqLine(window, line)
		totalLen += len(window) - before

		for len(window) > chunkSize {
			if err := emitChunk(windowStart, windowStart+chunkSize, window[:chunkSize]); err != nil {
				return err
			}
			if step >= len(window) {
				window = window[:0]
			} else {
				copy(window, window[step:])
				window = window[:len(window)-step]
			}
			windowStart += step
		}
		return nil
	}

	err := scanFASTALines(
		ctx, r,
		func(header []byte) error {
			if err := flush(); err != nil {
				return err
			}
			reset(recordID(header, index+1))
			return nil
		},
		appendSeq,
	)
	if err != nil {
		return err
	}
	return flush()
}
