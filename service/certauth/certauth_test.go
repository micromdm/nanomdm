package certauth

import (
	"context"
	"crypto/x509"
	"errors"
	"testing"

	"github.com/micromdm/nanomdm/mdm"
	"github.com/micromdm/nanomdm/service"
	"github.com/micromdm/nanomdm/storage/inmem"
	"github.com/micromdm/nanomdm/test"
)

func newCert(t *testing.T, cn string) *x509.Certificate {
	t.Helper()
	_, cert, err := test.SimpleSelfSignedRSAKeypair(cn, 1)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}

func newReq(cert *x509.Certificate, udid string) *mdm.Request {
	r := mdm.NewRequestWithContext(context.Background(), cert)
	r.EnrollID = &mdm.EnrollID{Type: mdm.Device, ID: udid}
	return r
}

func authenticate(udid string) *mdm.Authenticate {
	return &mdm.Authenticate{Enrollment: mdm.Enrollment{UDID: udid}}
}

func tokenUpdate(udid string) *mdm.TokenUpdate {
	return &mdm.TokenUpdate{Enrollment: mdm.Enrollment{UDID: udid}}
}

func expectErr(t *testing.T, have, want error) {
	t.Helper()
	if !errors.Is(have, want) {
		t.Errorf("have: %v; want: %v", have, want)
	}
}

func TestCommonNameHasID(t *testing.T) {
	id := &mdm.EnrollID{Type: mdm.Device, ID: "UDID-B"}
	for _, tc := range []struct {
		cn   string
		want error
	}{
		{"UDID-B", nil},
		{"Device Identity UDID-B 1700000000000", nil},
		{"Device Identity UDID-A", ErrCertNoMatch},
		{"Device Identity UDID-BB", ErrCertNoMatch},
		{"Device Identity XUDID-B", ErrCertNoMatch},
		{"", ErrCertNoMatch},
	} {
		expectErr(t, CommonNameHasID(newCert(t, tc.cn), id), tc.want)
	}
	expectErr(t, CommonNameHasID(nil, id), ErrCertNoMatch)
	expectErr(t, CommonNameHasID(newCert(t, "UDID-B"), nil), ErrCertNoMatch)
}

func TestWithCertMatcher(t *testing.T) {
	svc := New(&service.NopService{}, inmem.New(), WithCertMatcher(CommonNameHasID))
	certB := newCert(t, "Device Identity UDID-B")
	certA := newCert(t, "Device Identity UDID-A")

	expectErr(t, svc.Authenticate(newReq(certB, "UDID-B"), authenticate("UDID-B")), nil)
	expectErr(t, svc.Authenticate(newReq(certA, "UDID-B"), authenticate("UDID-B")), ErrCertNoMatch)
	expectErr(t, svc.TokenUpdate(newReq(certA, "UDID-B"), tokenUpdate("UDID-B")), ErrCertNoMatch)
	expectErr(t, svc.TokenUpdate(newReq(certB, "UDID-B"), tokenUpdate("UDID-B")), nil)

	// device A still enrolls with its own certificate
	expectErr(t, svc.Authenticate(newReq(certA, "UDID-A"), authenticate("UDID-A")), nil)
	expectErr(t, svc.TokenUpdate(newReq(certA, "UDID-A"), tokenUpdate("UDID-A")), nil)
}

func TestWithCertMatcherRetroactive(t *testing.T) {
	svc := New(&service.NopService{}, inmem.New(), WithCertMatcher(CommonNameHasID), WithAllowRetroactive())

	certA := newCert(t, "Device Identity UDID-A")
	expectErr(t, svc.TokenUpdate(newReq(certA, "UDID-B"), tokenUpdate("UDID-B")), ErrCertNoMatch)

	certB := newCert(t, "Device Identity UDID-B")
	expectErr(t, svc.TokenUpdate(newReq(certB, "UDID-B"), tokenUpdate("UDID-B")), nil)
}

func TestWithCertMatcherExistingAssociation(t *testing.T) {
	store := inmem.New()
	// UDID-A's certificate was associated with UDID-B before the matcher was turned on.
	certA := newCert(t, "Device Identity UDID-A")
	plain := New(&service.NopService{}, store)
	expectErr(t, plain.Authenticate(newReq(certA, "UDID-B"), authenticate("UDID-B")), nil)
	expectErr(t, plain.TokenUpdate(newReq(certA, "UDID-B"), tokenUpdate("UDID-B")), nil)

	// With the matcher on, that association no longer works for any message.
	svc := New(&service.NopService{}, store, WithCertMatcher(CommonNameHasID))
	expectErr(t, svc.Authenticate(newReq(certA, "UDID-B"), authenticate("UDID-B")), ErrCertNoMatch)
	expectErr(t, svc.TokenUpdate(newReq(certA, "UDID-B"), tokenUpdate("UDID-B")), ErrCertNoMatch)
	_, err := svc.CommandAndReportResults(newReq(certA, "UDID-B"), &mdm.CommandResults{Enrollment: mdm.Enrollment{UDID: "UDID-B"}, Status: "Idle"})
	expectErr(t, err, ErrCertNoMatch)
	_, err = svc.DeclarativeManagement(newReq(certA, "UDID-B"), &mdm.DeclarativeManagement{Enrollment: mdm.Enrollment{UDID: "UDID-B"}})
	expectErr(t, err, ErrCertNoMatch)

	// A matching certificate keeps working.
	certB := newCert(t, "Device Identity UDID-B")
	expectErr(t, svc.Authenticate(newReq(certB, "UDID-B"), authenticate("UDID-B")), nil)
	expectErr(t, svc.TokenUpdate(newReq(certB, "UDID-B"), tokenUpdate("UDID-B")), nil)
}

func TestWithCertMatcherUserChannel(t *testing.T) {
	svc := New(&service.NopService{}, inmem.New(), WithCertMatcher(CommonNameHasID))
	certB := newCert(t, "Device Identity UDID-B")
	expectErr(t, svc.Authenticate(newReq(certB, "UDID-B"), authenticate("UDID-B")), nil)
	// A user-channel message is matched on its device ID.
	r := newReq(certB, "UDID-B")
	expectErr(t, svc.TokenUpdate(r, &mdm.TokenUpdate{Enrollment: mdm.Enrollment{UDID: "UDID-B", UserID: "USER-1"}}), nil)
	certA := newCert(t, "Device Identity UDID-A")
	expectErr(t, svc.TokenUpdate(newReq(certA, "UDID-B"), &mdm.TokenUpdate{Enrollment: mdm.Enrollment{UDID: "UDID-B", UserID: "USER-1"}}), ErrCertNoMatch)
}

func TestWithCertMatcherCustomError(t *testing.T) {
	errCustom := errors.New("custom")
	svc := New(&service.NopService{}, inmem.New(), WithCertMatcher(func(*x509.Certificate, *mdm.EnrollID) error {
		return errCustom
	}))
	err := svc.Authenticate(newReq(newCert(t, "UDID-B"), "UDID-B"), authenticate("UDID-B"))
	expectErr(t, err, ErrCertNoMatch)
}
