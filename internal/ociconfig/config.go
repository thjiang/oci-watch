package ociconfig

import (
	"os"
	"os/user"
	"path/filepath"

	"github.com/oracle/oci-go-sdk/v65/common"
	"oci-watch/internal/capacity"
)

type quiet struct{}

func (quiet) LogLevel() int                         { return 0 }
func (quiet) Log(int, string, ...interface{}) error { return nil }

func Quiet() { common.SetSDKLogger(quiet{}) }
func Tokyo() capacity.Target {
	return capacity.Target{Region: "ap-tokyo-1", AD: "AP-TOKYO-1-AD-1", Shape: "VM.Standard.A1.Flex", OCPUs: 2, Memory: 12}
}

func Connect(t capacity.Target) (*capacity.OCI, common.ConfigurationProvider, *capacity.Diagnostic) {
	fail := func(msg string) (*capacity.OCI, common.ConfigurationProvider, *capacity.Diagnostic) {
		return nil, nil, &capacity.Diagnostic{Operation: "DefaultConfigProvider", Kind: "CONFIG", Message: msg}
	}
	path := os.Getenv("OCI_CONFIG_FILE")
	if path == "" {
		path = filepath.Join("config", "config")
	}
	u, err := user.Current()
	if err != nil {
		return fail("无法确定 SDK 默认用户目录")
	}
	// DefaultConfigProvider checks ~/.oci/config before OCI_CONFIG_FILE.
	primary := filepath.Join(u.HomeDir, ".oci", "config")
	path, err = filepath.Abs(path)
	if err != nil {
		return fail("无法解析配置路径")
	}
	if _, err = os.Stat(primary); path != primary && !os.IsNotExist(err) {
		return fail("无法排除 ~/.oci/config 优先加载，请检查默认路径冲突")
	}
	if _, err = os.Stat(filepath.Join(u.HomeDir, ".oraclebmc", "config")); !os.IsNotExist(err) {
		return fail("检测到 SDK 备用配置路径冲突 ~/.oraclebmc/config")
	}
	for _, suffix := range []string{"private_key_path", "tenancy_ocid", "user_ocid", "fingerprint", "region"} {
		if _, ok := os.LookupEnv("TF_VAR_" + suffix); ok {
			return fail("请在无 OCI TF_VAR 备用凭证的环境中运行")
		}
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return fail("请检查 ./config/config 或 OCI_CONFIG_FILE 指定的文件")
	}
	if err = os.Setenv("OCI_CONFIG_FILE", path); err != nil {
		return fail("无法设置 OCI_CONFIG_FILE")
	}
	provider := common.DefaultConfigProvider()
	client, err := capacity.NewOCI(provider, t.Region, "")
	if err != nil {
		return fail("检查 DEFAULT 配置、tenancy、region、API 签名密钥及文件权限")
	}
	return client, provider, nil
}
