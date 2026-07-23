package codec

import (
	"bytes"
	"compress/flate"
	"io"

	"google.golang.org/grpc/encoding"
)

// FlateCompressor 演示自定义 compressor（比 gzip 稍轻，仅作注册示例）。
type FlateCompressor struct{}

func (FlateCompressor) Name() string { return "flate" }

func (FlateCompressor) Compress(w io.Writer) (io.WriteCloser, error) {
	return flate.NewWriter(w, flate.DefaultCompression)
}

func (FlateCompressor) Decompress(r io.Reader) (io.Reader, error) {
	return flate.NewReader(r), nil
}

func RegisterFlate() {
	encoding.RegisterCompressor(FlateCompressor{})
}

// RoundTrip 帮助测试：压一下再解。
func RoundTrip(in []byte) ([]byte, error) {
	var buf bytes.Buffer
	wc, err := (FlateCompressor{}).Compress(&buf)
	if err != nil {
		return nil, err
	}
	if _, err := wc.Write(in); err != nil {
		return nil, err
	}
	if err := wc.Close(); err != nil {
		return nil, err
	}
	rc, err := (FlateCompressor{}).Decompress(&buf)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(rc)
}
