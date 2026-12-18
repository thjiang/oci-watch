package capacity

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"github.com/oracle/oci-go-sdk/v65/common"
	"net/http"
	"testing"
)

func TestPerTaskProxy(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	raw := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	p := common.NewRawConfigurationProvider("test", "user", "ap-tokyo-1", "fp", string(raw), nil)
	for _, mode := range []string{"direct", "http://127.0.0.1:7897", "socks5://localhost:1080"} {
		o, err := NewOCI(p, "ap-tokyo-1", "test")
		if err != nil {
			t.Fatal(err)
		}
		if err := o.SetProxy(mode); err != nil {
			t.Fatal(err)
		}
		for _, dispatcher := range []common.HTTPRequestDispatcher{o.id.HTTPClient, o.compute.HTTPClient} {
			wrapper := dispatcher.(*http.Client).Transport.(*common.OciHTTPTransportWrapper)
			if err := wrapper.Refresh(false); err != nil {
				t.Fatal(err)
			}
			proxy := wrapper.Delegate().(*http.Transport).Proxy
			if mode == "direct" {
				if proxy != nil {
					t.Fatal("direct inherited proxy")
				}
			} else if u, err := proxy(nil); err != nil || u.String() != mode {
				t.Fatal(u, err)
			}
		}
	}
}
