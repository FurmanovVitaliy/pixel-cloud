package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLimitBody(t *testing.T) {
	t.Parallel()

	var read int

	handler := LimitBody(10)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		read = len(data)

		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		w.WriteHeader(http.StatusOK)
	}))

	send := func(body string, chunked bool) int {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/auth/login", strings.NewReader(body))
		if chunked {
			req.ContentLength = -1
		}

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		return rec.Code
	}

	assert.Equal(t, http.StatusOK, send("0123456789", false), "a body at the limit")
	assert.Equal(t, http.StatusRequestEntityTooLarge, send("0123456789X", false), "a declared length over it")
	assert.Equal(t, http.StatusBadRequest, send("0123456789X", true), "a body without a length, over it")
	assert.LessOrEqual(t, read, 10, "no more than the limit is read")
}
