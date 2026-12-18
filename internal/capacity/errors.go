package capacity

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"syscall"

	"github.com/oracle/oci-go-sdk/v65/common"
)

type Diagnostic struct {
	Operation string `json:"operation"`
	Kind      string `json:"kind"`
	HTTP      int    `json:"httpStatus,omitempty"`
	Code      string `json:"code,omitempty"`
	RequestID string `json:"requestId,omitempty"`
	Message   string `json:"message"`
}

func invalid(op, msg string) *Diagnostic {
	return &Diagnostic{Operation: op, Kind: "UNEXPECTED_RESPONSE", Message: msg}
}

var sensitive = regexp.MustCompile(`(?i)authorization|bearer|signature|password|passphrase|token|private.?key|fingerprint|keyid|secret|-----BEGIN|https?://`)
var identifiers = regexp.MustCompile(`(?i)ocid[0-9]+\.[^\s"',;]+|[A-Za-z0-9_+/.=-]{48,}`)
var safeID = regexp.MustCompile(`^[a-zA-Z0-9_:/.-]{1,256}$`)

func cleanID(s string) string {
	if s == "" || safeID.MatchString(s) && !strings.Contains(strings.ToLower(s), "ocid1.") {
		return s
	}
	return "[redacted]"
}

func clean(s string) string {
	if sensitive.MatchString(s) {
		return "[redacted]"
	}
	return strings.Join(strings.Fields(identifiers.ReplaceAllString(s, "[redacted]")), " ")
}

func diagnose(op string, err error) *Diagnostic {
	d := &Diagnostic{Operation: op, Kind: "SDK", Message: "SDK 请求失败，请检查配置和响应格式"}
	var service common.ServiceError
	var network net.Error
	switch {
	case errors.As(err, &service):
		d.HTTP = service.GetHTTPStatusCode()
		d.Code = cleanID(service.GetCode())
		d.RequestID = cleanID(service.GetOpcRequestID())
		d.Message = clean(service.GetMessage())
		switch {
		case d.Code == "NotAuthorizedOrNotFound":
			d.Kind = "FORBIDDEN_OR_NOT_FOUND"
		case d.HTTP == 401:
			d.Kind = "AUTHENTICATION"
		case d.HTTP == 403:
			d.Kind = "PERMISSION"
		case d.HTTP == 429:
			d.Kind = "THROTTLED"
		case d.HTTP == 400 || d.HTTP == 422:
			d.Kind = "BAD_REQUEST"
		default:
			d.Kind = "SERVICE"
		}
	case errors.Is(err, context.Canceled):
		d.Kind = "CANCELED"
		d.Message = "用户取消"
	case timedOut(err):
		d.Kind = "TIMEOUT"
		d.Message = networkMessage(err, "查询超时")
	case errors.As(err, &network):
		d.Kind = "NETWORK"
		d.Message = networkMessage(err, "HTTP 请求未完成")
	}
	var failure *readFailure
	if errors.As(err, &failure) {
		d.Message += fmt.Sprintf("（尝试 %d 次，最后阶段：%s）", failure.attempts, failure.stage)
	}
	return d
}

// Never print url.Error directly: its URL may contain the compartment OCID.
func networkMessage(err error, fallback string) string {
	var request *url.Error
	route := ""
	if errors.As(err, &request) {
		if u, e := url.Parse(request.URL); e == nil && u.Scheme == "https" {
			proxy, e := http.ProxyFromEnvironment(&http.Request{URL: u})
			switch {
			case e != nil:
				return "代理配置无效，请检查 HTTPS_PROXY"
			case proxy != nil:
				route = " [环境代理]"
			default:
				route = " [未使用环境代理]"
			}
		}
	}
	return networkReason(err, fallback, route)
}

func networkReason(err error, fallback, route string) string {
	var dns *net.DNSError
	var op *net.OpError
	var cert *tls.CertificateVerificationError
	var authority x509.UnknownAuthorityError
	var record tls.RecordHeaderError
	var timeout net.Error
	if errors.As(err, &op) && op.Op == "proxyconnect" {
		route = " [连接代理时]"
	}
	switch {
	case errors.As(err, &dns):
		if dns.Timeout() {
			return "DNS 解析超时" + route
		}
		return "DNS 解析失败，请检查域名解析" + route
	case errors.As(err, &cert) || errors.As(err, &authority):
		return "TLS 证书验证失败，请检查系统时间、信任链和代理证书" + route
	case errors.As(err, &record):
		return "TLS 握手收到非 TLS 数据，请检查代理协议" + route
	case errors.Is(err, syscall.ECONNREFUSED):
		return "连接被拒绝，请检查目标或代理端口" + route
	case errors.Is(err, syscall.ECONNRESET):
		return "连接被重置，请检查网络或代理" + route
	case errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.EHOSTUNREACH):
		return "网络或主机不可达" + route
	case errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF):
		return "连接提前关闭 (EOF)，请检查代理或网络中断" + route
	case errors.As(err, &timeout) && timeout.Timeout():
		return "请求超时，请检查网络或代理连通性" + route
	}
	return fallback + route
}
