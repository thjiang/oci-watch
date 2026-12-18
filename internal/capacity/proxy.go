package capacity

import (
	"crypto/tls"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/oracle/oci-go-sdk/v65/common"
)

func ValidateProxy(raw string) error {
	if raw == "env" || raw == "direct" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.ForceQuery || u.Path != "" || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "socks5" && u.Scheme != "socks5h") {
		return errors.New("invalid proxy")
	}
	if port, err := strconv.Atoi(u.Port()); err != nil || port < 1 || port > 65535 {
		return errors.New("invalid proxy port")
	}
	return nil
}

// SetProxy configures both new SDK clients before their first request.
// Retain the SDK's TLS certificate refresh and never mutate process-wide settings.
func (o *OCI) SetProxy(raw string) error {
	return applyProxy(raw, o.id.HTTPClient, o.compute.HTTPClient)
}

func applyProxy(raw string, dispatchers ...common.HTTPRequestDispatcher) error {
	if err := ValidateProxy(raw); err != nil {
		return err
	}
	if raw == "env" {
		return nil
	}
	var proxy func(*http.Request) (*url.URL, error)
	if raw != "direct" {
		u, _ := url.Parse(raw)
		proxy = http.ProxyURL(u)
	}
	for _, dispatcher := range dispatchers {
		client, ok := dispatcher.(*http.Client)
		if !ok {
			return errors.New("unexpected OCI HTTP client")
		}
		wrapper, ok := client.Transport.(*common.OciHTTPTransportWrapper)
		if !ok {
			return errors.New("unexpected OCI transport")
		}
		wrapper.TransportTemplate = func(cfg *tls.Config) (http.RoundTripper, error) {
			tr, err := common.DefaultTransport(cfg)
			if err != nil {
				return nil, err
			}
			tr.Proxy = proxy
			return tr, nil
		}
	}
	return nil
}
