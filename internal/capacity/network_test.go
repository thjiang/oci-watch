package capacity

import (
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"testing"

	"github.com/oracle/oci-go-sdk/v65/common"
)

type failedTransport struct {
	mockHTTP
	cause error
}

func (m failedTransport) Do(req *http.Request) (*http.Response, error) {
	return nil, &url.Error{Op: "Get", URL: req.URL.String(), Err: m.cause}
}

func TestNetworkDiagnostic(t *testing.T) {
	for _, tc := range []struct {
		cause error
		want  string
	}{
		{&net.DNSError{Name: "hidden"}, "DNS"},
		{&net.OpError{Op: "proxyconnect", Err: syscall.ECONNREFUSED}, "连接代理时"},
		{&tls.CertificateVerificationError{Err: errors.New("hidden")}, "TLS"},
		{syscall.ECONNRESET, "重置"},
		{io.EOF, "EOF"},
		{errors.New("hidden"), "HTTP 请求未完成"},
	} {
		m := &failedTransport{cause: tc.cause}
		o := OCI{compartment: common.String("ocid1.tenancy.oc1..hidden")}
		o.id.BaseClient = common.BaseClient{UserAgent: "offline-test", Host: "https://mock.invalid", Signer: m, HTTPClient: m}
		r := Check(t.Context(), &o, target)
		d := r.Failure
		if d == nil || d.Operation != "ListAvailabilityDomains" || d.Kind != "NETWORK" || !strings.Contains(d.Message, tc.want) || strings.Contains(d.Message, "hidden") {
			t.Fatalf("%+v", d)
		}
	}
}
