package interfaces

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type countingReader struct {
	reader io.Reader
	read   int
}

func (reader *countingReader) Read(payload []byte) (int, error) {
	read, err := reader.reader.Read(payload)
	reader.read += read
	return read, err
}

func TestReadRequestModelStopsAfterModel(t *testing.T) {
	payload := `{"model":"alias","messages":[{"role":"user","content":"` + strings.Repeat("x", 1<<20) + `"}]}`
	source := &countingReader{reader: strings.NewReader(payload)}
	r := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", source)

	model, err := readRequestModel(r)
	if err != nil || model != "alias" {
		t.Fatalf("model=%q err=%v", model, err)
	}
	if source.read >= len(payload) {
		t.Fatalf("read %d bytes, want less than %d", source.read, len(payload))
	}

	got, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != payload {
		t.Fatalf("body was not preserved: got %d bytes, want %d", len(got), len(payload))
	}
}

func TestReadRequestModelAfterLongField(t *testing.T) {
	payload := `{"messages":[{"role":"user","content":"` + strings.Repeat("x", 1<<20) + `"}],"model":"alias"}`
	source := &countingReader{reader: strings.NewReader(payload)}
	r := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", source)

	model, err := readRequestModel(r)
	if err != nil || model != "alias" {
		t.Fatalf("model=%q err=%v", model, err)
	}

	got, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != payload {
		t.Fatalf("body was not preserved: got %d bytes, want %d", len(got), len(payload))
	}
}

func TestReadRequestModelKeepsMalformedJSON(t *testing.T) {
	payload := `{"PRIVATE_PROMPT":`
	r := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(payload))

	model, err := readRequestModel(r)
	if err != nil || model != "" {
		t.Fatalf("model=%q err=%v", model, err)
	}

	got, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != payload {
		t.Fatalf("body was not preserved: got %q", got)
	}
}

func TestReadRequestModelNonObjectAndQuery(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`[]`))
	if model, err := readRequestModel(r); err != nil || model != "" {
		t.Fatalf("model=%q err=%v", model, err)
	}

	r = httptest.NewRequest(http.MethodPost, "/v1/chat/completions?model=query", strings.NewReader(`{}`))
	if model, err := readRequestModel(r); err != nil || model != "query" {
		t.Fatalf("model=%q err=%v", model, err)
	}
}

func TestReadRequestModelReadFailure(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	r = r.WithContext(ctx)
	body := &failedRequestBody{err: io.ErrUnexpectedEOF, cancel: cancel}
	r.Body = body

	if _, err := readRequestModel(r); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("err=%v", err)
	}
}
