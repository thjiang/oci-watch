package bridge

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"oci-watch/internal/ociconfig"
)

const repo = "https://github.com/thjiang/oci-watch"

type Preferences struct {
	Version, Build string
	Select         func() (string, error)
	Open           func(string) error
}

func (p *Preferences) Info() []string {
	path := os.Getenv("OCI_CONFIG_FILE")
	if path == "" {
		path = "config/config"
	}
	_, err := os.Stat(path)
	return []string{p.Version, p.Build, runtime.GOOS + " " + runtime.GOARCH, strconv.FormatBool(err == nil)}
}

func (p *Preferences) Visit(releases bool) error {
	url := repo
	if releases {
		url += "/releases"
	}
	return p.Open(url)
}

var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)

func newer(tag, current string) bool {
	if !strings.HasPrefix(tag, "v") {
		return false
	}
	a, b := versionPattern.FindStringSubmatch(tag[1:]), versionPattern.FindStringSubmatch(current)
	if a == nil || b == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		x, _ := strconv.Atoi(a[i])
		y, _ := strconv.Atoi(b[i])
		if x != y {
			return x > y
		}
	}
	return false
}

func (p *Preferences) Latest() []string {
	failed := []string{"检查失败，请查看 GitHub 发布页"}
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := client.Get("https://api.github.com/repos/thjiang/oci-watch/releases/latest")
	if err != nil {
		return failed
	}
	defer r.Body.Close()
	var data struct {
		Tag  string `json:"tag_name"`
		Body string `json:"body"`
	}
	if r.StatusCode != 200 || json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&data) != nil || !strings.HasPrefix(data.Tag, "v") || !versionPattern.MatchString(data.Tag[1:]) {
		return failed
	}
	if newer(data.Tag, p.Version) {
		return []string{"发现新版本 " + data.Tag, data.Body}
	}
	return []string{"已是最新版本"}
}

// Import only a new file. The webview never receives a path or credentials.
func (p *Preferences) Import(public bool) string {
	path, err := p.Select()
	if err != nil || path == "" {
		return "未选择文件"
	}
	f, err := os.Open(path)
	if err != nil {
		return "无法读取文件"
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() || st.Size() > 65536 {
		return "请选择 64 KB 以内的普通文件"
	}
	data, err := io.ReadAll(io.LimitReader(f, 65537))
	if err != nil || len(data) > 65536 {
		return "读取失败"
	}
	name := "config"
	var content string
	if public {
		name = "october_authorized_keys.pub"
		keys, ok := ociconfig.AuthorizedKeys(strings.NewReader(string(data)))
		if !ok {
			return "请使用不重复的 Ed25519 公钥，每行一把"
		}
		content = strings.Join(keys, "\n") + "\n"
	} else {
		if os.Getenv("OCI_CONFIG_FILE") != "" {
			return "已指定 OCI_CONFIG_FILE，请检查该配置"
		}
		home, _ := os.UserHomeDir()
		if _, err := os.Stat(filepath.Join(home, ".oci", "config")); err == nil {
			return "已有 ~/.oci/config，请通过 OCI_CONFIG_FILE 指定它，避免账户冲突"
		}
		content = defaultProfile(string(data))
		if content == "" {
			return "请检查 DEFAULT、东京区域和私钥绝对路径"
		}
	}
	if os.MkdirAll("config", 0700) != nil {
		return "无法创建配置目录"
	}
	target := filepath.Join("config", name)
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "文件已存在或不可写，未覆盖"
	}
	_, err = out.WriteString(content)
	if out.Close() != nil || err != nil {
		os.Remove(target)
		return "写入失败"
	}
	return "已导入，请先启动只读监控验证配置"
}

func defaultProfile(raw string) string {
	values := map[string]string{}
	active := false
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			active = line == "[DEFAULT]"
			continue
		}
		if !active || line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if !ok || values[k] != "" || strings.ContainsAny(v, "\r\x00") {
			return ""
		}
		values[k] = v
	}
	if values["region"] != "ap-tokyo-1" || !filepath.IsAbs(values["key_file"]) || !strings.HasPrefix(values["user"], "ocid1.user.") || !strings.HasPrefix(values["tenancy"], "ocid1.tenancy.") {
		return ""
	}
	result := "[DEFAULT]\n"
	for _, k := range []string{"user", "tenancy", "fingerprint", "region", "key_file"} {
		if values[k] == "" {
			return ""
		}
		result += k + "=" + values[k] + "\n"
	}
	return result
}
