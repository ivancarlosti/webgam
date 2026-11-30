package handlers

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ivancarlosti/webgam/internal/services"
)

type upload struct {
	Reader      io.Reader
	ContentType string
}

func multipartUpload(t *testing.T, kind string, content []byte) upload {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if kind != "" {
		if err := writer.WriteField("kind", kind); err != nil {
			t.Fatalf("field: %v", err)
		}
	}
	part, err := writer.CreateFormFile("file", "credentials.json")
	if err != nil {
		t.Fatalf("form file: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	return upload{Reader: &body, ContentType: writer.FormDataContentType()}
}

func (e *apiEnv) do(t *testing.T, method, path string, body any, cookie string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	contentType := ""
	if body != nil {
		switch value := body.(type) {
		case upload:
			reader = value.Reader
			contentType = value.ContentType
		case string:
			reader = bytes.NewReader([]byte(value))
		default:
			payload, err := json.Marshal(value)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			reader = bytes.NewReader(payload)
			contentType = "application/json"
		}
	}
	request := httptest.NewRequest(method, path, reader)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	if cookie != "" {
		request.AddCookie(&http.Cookie{Name: services.SessionCookieName, Value: cookie})
	}
	recorder := httptest.NewRecorder()
	e.Engine.ServeHTTP(recorder, request)
	return recorder
}

func sessionCookie(recorder *httptest.ResponseRecorder) string {
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == services.SessionCookieName && cookie.Value != "" {
			return cookie.Value
		}
	}
	return ""
}

func decodeBody[T any](t *testing.T, recorder *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(recorder.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode from %q: %v", recorder.Body.String(), err)
	}
	return out
}
