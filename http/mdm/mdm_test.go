package mdm

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/micromdm/nanolib/log"
)

const (
	testHash = "ZZZYYYXXX"
	testID   = "AAABBBCCC"
)

func testHashCert(_ *x509.Certificate) string {
	return testHash
}

type testCertAuthRetriever struct{}

func (c *testCertAuthRetriever) EnrollmentFromHash(ctx context.Context, hash string) (string, error) {
	if hash != testHash {
		return "", errors.New("invalid test hash")
	}
	return testID, nil
}

func TestCertWithEnrollmentIDMiddleware(t *testing.T) {
	response := []byte("mock response")

	// mock handler
	var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write(response)
	})

	handler = CertWithEnrollmentIDMiddleware(handler, testHashCert, &testCertAuthRetriever{}, true, log.NopLogger)

	req, err := http.NewRequest("GET", "/test", nil)
	if err != nil {
		t.Fatal(err)
	}

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	// we requested enforcement, and did not include a cert, so make sure we get a BadResponse
	if have, want := rr.Code, http.StatusBadRequest; have != want {
		t.Errorf("have: %d, want: %d", have, want)
	}

	req, err = http.NewRequest("GET", "/test", nil)
	if err != nil {
		t.Fatal(err)
	}

	// mock "cert"
	req = req.WithContext(context.WithValue(req.Context(), contextKeyCert{}, &x509.Certificate{}))

	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	// now that we have a "cert" included, we should get an OK
	if have, want := rr.Code, http.StatusOK; have != want {
		t.Errorf("have: %d, want: %d", have, want)
	}

	// verify the actual body, too
	if !bytes.Equal(rr.Body.Bytes(), response) {
		t.Error("body not equal")
	}
}

func TestCertMatchesEnrollmentIDMiddleware(t *testing.T) {
	var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	match := func(cert *x509.Certificate, id string) error {
		if cert.Subject.CommonName != "Identity "+id {
			return errors.New("no match")
		}
		return nil
	}
	handler = CertWithEnrollmentIDMiddleware(CertMatchesEnrollmentIDMiddleware(handler, match, log.NopLogger), testHashCert, &testCertAuthRetriever{}, true, log.NopLogger)

	for _, tc := range []struct {
		cn   string
		want int
	}{
		{"Identity " + testID, http.StatusOK},
		{"Identity SOMEONE-ELSE", http.StatusBadRequest},
	} {
		cert := &x509.Certificate{}
		cert.Subject.CommonName = tc.cn
		req, err := http.NewRequest("GET", "/test", nil)
		if err != nil {
			t.Fatal(err)
		}
		req = req.WithContext(context.WithValue(req.Context(), contextKeyCert{}, cert))
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if have := rr.Code; have != tc.want {
			t.Errorf("%s: have: %d, want: %d", tc.cn, have, tc.want)
		}
	}
}
