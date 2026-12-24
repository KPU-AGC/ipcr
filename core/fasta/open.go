package fasta

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"io"
	"os"
)

type readCloser struct {
	io.Reader
	close func() error
}

func (r readCloser) Close() error { return r.close() }

// openReader opens a FASTA path, or stdin for "-". It recognizes gzip by content,
// so compressed stdin and files without a .gz suffix work, and it skips a UTF-8
// byte-order mark.
func openReader(path string) (io.ReadCloser, error) {
	in := io.NopCloser(os.Stdin)
	if path != "-" {
		fh, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		in = fh
	}
	br := bufio.NewReader(in)
	if sig, _ := br.Peek(2); bytes.Equal(sig, []byte{0x1f, 0x8b}) {
		gz, err := gzip.NewReader(br)
		if err != nil {
			_ = in.Close()
			return nil, err
		}
		br = bufio.NewReader(gz)
	}
	bom := []byte("\xef\xbb\xbf")
	if start, _ := br.Peek(len(bom)); bytes.Equal(start, bom) {
		_, _ = br.Discard(len(bom))
	}
	return readCloser{br, in.Close}, nil
}
