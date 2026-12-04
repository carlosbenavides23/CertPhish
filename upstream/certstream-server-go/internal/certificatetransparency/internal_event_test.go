package certificatetransparency

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	stdx509 "crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"github.com/google/certificate-transparency-go/asn1"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/d-Rickyy-b/certstream-server-go/event"
	"github.com/d-Rickyy-b/certstream-server-go/internal/broadcast"
	"github.com/d-Rickyy-b/certstream-server-go/internal/models"
	ct "github.com/google/certificate-transparency-go"
	ctx509 "github.com/google/certificate-transparency-go/x509"
	ctpkix "github.com/google/certificate-transparency-go/x509/pkix"
)

func certificateFixture(t *testing.T, names bool) ([]byte, []byte) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &stdx509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Unix(0, 0), NotAfter: time.Unix(86400, 0)}
	if names {
		template.Subject = pkix.Name{CommonName: "cn.example", Organization: []string{"Issuer"}}
		template.DNSNames = []string{"san.example"}
	}
	der, err := stdx509.CreateCertificate(rand.Reader, template, template, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := stdx509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return der, cert.RawTBSCertificate
}
func TestInternalEventProtocols(t *testing.T) {
	der, tbs := certificateFixture(t, true)
	for _, protocol := range []string{models.SourceIsRFC6962, models.SourceIsTiled} {
		for _, pre := range []bool{false, true} {
			t.Run(protocol+map[bool]string{false: "/certificate", true: "/precertificate"}[pre], func(t *testing.T) {
				leaf := TileLeaf{Timestamp: 1234, X509Entry: der}
				if pre {
					leaf.EntryType = 1
					leaf.PrecertEntry = tbs
				}
				raw := ConvertTileLeafToRawLogEntry(leaf, 0)
				if protocol == models.SourceIsRFC6962 && pre {
					raw.Cert = ct.ASN1Cert{Data: der}
				}
				entry, err := ParseCertstreamEntry(raw, "op", "log", "https://ct.example", protocol)
				if err != nil {
					t.Fatal(err)
				}
				e := entry.Data.InternalEvent
				if e == nil || e.Index != 0 || e.Source.Protocol != protocol || e.Source.URL != "https://ct.example" || e.CommonName == nil || *e.CommonName != "cn.example" || len(e.DNSNames) != 1 || e.DNSNames[0] != "san.example" || len(e.Domains) != 2 || e.Issuer == nil || !e.NotBefore.Equal(time.Unix(0, 0)) || !e.NotAfter.Equal(time.Unix(86400, 0)) || !e.OriginTime.Equal(time.UnixMilli(1234)) || e.ObservedTime == nil {
					t.Fatalf("metadata: %+v", e)
				}
				if pre {
					if e.Kind != "precertificate" {
						t.Fatal(e.Kind)
					}
				} else if e.Kind != "certificate" {
					t.Fatal(e.Kind)
				}
				if protocol == models.SourceIsTiled && pre {
					if e.Identity != nil {
						t.Fatal("invented Static precert identity")
					}
				} else if e.Identity == nil || e.Identity.SHA256 != entry.Data.LeafCert.SHA256 {
					t.Fatal("missing identity")
				}
				wire, err := json.Marshal(entry)
				if err != nil || strings.Contains(string(wire), "InternalEvent") {
					t.Fatal("metadata leaked into JSON")
				}
				// The real pre-serialization handler delivers independently and still forwards legacy entries.
				previous := broadcast.ClientHandler
				broadcast.ClientHandler = &broadcast.Dispatcher{MessageQueue: make(chan models.Entry, 1)}
				defer func() { broadcast.ClientHandler = previous }()
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				received := make(chan event.Event, 1)
				d := event.NewDelivery(ctx, 1, func(_ context.Context, e event.Event) error { received <- e; return nil })
				entries := make(chan models.Entry, 1)
				entries <- entry
				close(entries)
				certHandlerWithDelivery(entries, d)
				select {
				case got := <-received:
					if got.Source != e.Source || got.Kind != e.Kind {
						t.Fatal("wrong delivered event")
					}
				case <-time.After(3 * time.Second):
					t.Fatal("no structured event")
				}
				if len(broadcast.ClientHandler.MessageQueue) != 1 {
					t.Fatal("legacy distribution lost")
				}
				cancel()
				select {
				case <-d.Done():
				case <-time.After(3 * time.Second):
					t.Fatal("consumer did not stop")
				}
			})
		}
	}
}
func TestInternalEventAbsentFields(t *testing.T) {
	der, _ := certificateFixture(t, false)
	raw := ConvertTileLeafToRawLogEntry(TileLeaf{X509Entry: der}, 0)
	entry, err := ParseCertstreamEntry(raw, "", "", "https://ct.example", models.SourceIsTiled)
	if err != nil {
		t.Fatal(err)
	}
	e := entry.Data.InternalEvent
	if e.CommonName != nil || e.DNSNames != nil || e.Issuer != nil || e.Identity == nil || e.Index != 0 || !e.OriginTime.Equal(time.Unix(0, 0)) {
		t.Fatalf("absence/zero: %+v", e)
	}
}

func TestInternalEventPresentEmptyNames(t *testing.T) {
	cert := &ctx509.Certificate{
		Subject:    ctpkix.Name{Names: []ctpkix.AttributeTypeAndValue{{Type: asn1.ObjectIdentifier{2, 5, 4, 3}, Value: ""}}},
		Extensions: []ctpkix.Extension{{Id: ctx509.OIDExtensionSubjectAltName}},
	}
	data := models.Data{LeafCert: leafCertFromX509cert(*cert)}
	e := parsedEvent(cert, data, nil, false, 0)
	if e.CommonName == nil || *e.CommonName != "" || e.DNSNames == nil || len(e.DNSNames) != 0 || e.Identity != nil {
		t.Fatalf("present empty values lost: %+v", e)
	}
}
