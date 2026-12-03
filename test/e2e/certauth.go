package e2e

import (
	"context"
	"crypto/x509"
	"errors"
	"testing"

	"github.com/micromdm/nanomdm/mdm"
	"github.com/micromdm/nanomdm/service"
	"github.com/micromdm/nanomdm/service/certauth"
	"github.com/micromdm/nanomdm/storage"
	"github.com/micromdm/nanomdm/test"
	"github.com/micromdm/nanomdm/test/enrollment"
	"github.com/micromdm/plist"
)

func certAuth(t *testing.T, ctx context.Context, store storage.CertAuthStore) {
	d, auth, tok, err := setupEnrollment()
	if err != nil {
		t.Fatal(err)
	}

	// init service
	svc := certauth.New(&service.NopService{}, store)

	// send a non-Authenticate message (without an initial Authenticate message)
	err = svc.TokenUpdate(d.NewMDMRequest(ctx), tok)
	expectErr(t, err, certauth.ErrNoCertAssoc)

	// send another one to make sure we're not accidentally allowing retroactive mode
	err = svc.TokenUpdate(d.NewMDMRequest(ctx), tok)
	expectErr(t, err, certauth.ErrNoCertAssoc)

	// sent an authenticate message. this should associate our cert hash.
	err = svc.Authenticate(d.NewMDMRequest(ctx), auth)
	expectErr(t, err, nil)

	// now send an a message that should be authenticated
	err = svc.TokenUpdate(d.NewMDMRequest(ctx), tok)
	expectErr(t, err, nil)

	// lets swap out the device identity. i.e. attempt to spoof the device with another cert.
	err = enrollment.ReplaceIdentityRandom(d)
	if err != nil {
		t.Fatal(err)
	}

	// try the spoofed request
	err = svc.TokenUpdate(d.NewMDMRequest(ctx), tok)
	expectErr(t, err, certauth.ErrNoCertAssoc)
}

func certAuthRetro(t *testing.T, ctx context.Context, store storage.CertAuthStore) {
	d, _, tok, err := setupEnrollment()
	if err != nil {
		t.Fatal(err)
	}

	// init service with retroactive
	svc := certauth.New(&service.NopService{}, store, certauth.WithAllowRetroactive())

	// without retroactive a non-Authenticate message would generate an ErrNoCertAssoc.
	// however with retro on it should allow the association.
	err = svc.TokenUpdate(d.NewMDMRequest(ctx), tok)
	expectErr(t, err, nil)

	// send another one to make sure the reto association is still good.
	err = svc.TokenUpdate(d.NewMDMRequest(ctx), tok)
	expectErr(t, err, nil)

	// lets swap out the device identity. i.e. attempt to spoof the device with another cert.
	err = enrollment.ReplaceIdentityRandom(d)
	if err != nil {
		t.Fatal(err)
	}

	// try the spoofed request post-association
	err = svc.TokenUpdate(d.NewMDMRequest(ctx), tok)
	expectErr(t, err, certauth.ErrNoCertReuse)
}

// certAuthMatcher checks that, with a cert matcher, a certificate issued
// to one device cannot be associated with another device's enrollment.
func certAuthMatcher(t *testing.T, ctx context.Context, store storage.CertAuthStore) {
	svc := certauth.New(&service.NopService{}, store, certauth.WithCertMatcher(certauth.CommonNameHasID))

	victim, _, _, err := setupEnrollment()
	if err != nil {
		t.Fatal(err)
	}
	udid := victim.ID()
	newReq := func(cert *x509.Certificate) *mdm.Request {
		r := mdm.NewRequestWithContext(ctx, cert)
		r.EnrollID = &mdm.EnrollID{Type: mdm.Device, ID: udid}
		return r
	}
	newCert := func(cn string) *x509.Certificate {
		_, cert, err := test.SimpleSelfSignedRSAKeypair(cn, 1)
		if err != nil {
			t.Fatal(err)
		}
		return cert
	}
	auth := &mdm.Authenticate{Enrollment: mdm.Enrollment{UDID: udid}}
	tok := &mdm.TokenUpdate{Enrollment: mdm.Enrollment{UDID: udid}}

	victimCert := newCert("Device Identity " + udid)
	err = svc.Authenticate(newReq(victimCert), auth)
	expectErr(t, err, nil)

	// a certificate issued to another device is refused
	otherCert := newCert("Device Identity " + udid + "-OTHER")
	err = svc.Authenticate(newReq(otherCert), auth)
	expectErr(t, err, certauth.ErrCertNoMatch)

	// and on every later message, not only Authenticate
	err = svc.TokenUpdate(newReq(otherCert), tok)
	expectErr(t, err, certauth.ErrCertNoMatch)

	// the victim is unaffected
	err = svc.TokenUpdate(newReq(victimCert), tok)
	expectErr(t, err, nil)

	// an association made while the matcher was off is refused once it is on
	lateCert := newCert("Device Identity " + udid + "-LATE")
	err = certauth.New(&service.NopService{}, store).Authenticate(newReq(lateCert), auth)
	expectErr(t, err, nil)
	err = svc.TokenUpdate(newReq(lateCert), tok)
	expectErr(t, err, certauth.ErrCertNoMatch)
}

func expectErr(t *testing.T, have, want error) {
	if !errors.Is(have, want) {
		t.Helper()
		t.Errorf("have: %v; want: %v", have, want)
	}
}

func setupEnrollment() (*enrollment.Enrollment, *mdm.Authenticate, *mdm.TokenUpdate, error) {
	// create our test device
	d, err := enrollment.NewRandomDeviceEnrollment(nil, "com.apple.test-topic", "/", "")
	if err != nil {
		return d, nil, nil, err
	}

	// gen the Authenticate msg and turn into NanoMDM msg
	r, err := d.GenAuthenticate()
	if err != nil {
		return d, nil, nil, err
	}
	auth := new(mdm.Authenticate)
	err = plist.NewDecoder(r).Decode(auth)
	if err != nil {
		return d, auth, nil, err
	}

	// gen the TokenUpdate msg and turn into NanoMDM msg
	r, err = d.GenTokenUpdate()
	if err != nil {
		return d, auth, nil, err
	}
	tok := new(mdm.TokenUpdate)
	err = plist.NewDecoder(r).Decode(tok)
	if err != nil {
		return d, auth, tok, err
	}

	return d, auth, tok, err
}
