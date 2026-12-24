package release

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

const UnsignedPublisher = "CN=BearList, OID.2.25.311729368913984317654407730594956997722=1"

// Both paths require a signed release manifest. Only the dedicated Windows 11
// development identity may omit the Windows package signature.
func CheckMSIX(src io.ReaderAt, size int64, version string, unsigned bool) error {
	z, err := zip.NewReader(src, size)
	if err != nil {
		return errors.New("MSIX 文件格式错误")
	}
	parts := map[string]*zip.File{"AppxManifest.xml": nil, "AppxBlockMap.xml": nil, "AppxSignature.p7x": nil, "[Content_Types].xml": nil}
	for _, f := range z.File {
		if old, ok := parts[f.Name]; ok {
			if old != nil || f.UncompressedSize64 == 0 {
				return errors.New("MSIX 包含重复或空的必需文件")
			}
			parts[f.Name] = f
		}
	}
	if unsigned {
		if parts["AppxSignature.p7x"] != nil {
			return errors.New("包内已有 Windows 签名，请使用签名包流程")
		}
		delete(parts, "AppxSignature.p7x")
	}
	for _, f := range parts {
		if f == nil {
			return errors.New("MSIX 缺少必需的清单或签名文件")
		}
	}
	manifest := parts["AppxManifest.xml"]
	if manifest.UncompressedSize64 > 1<<20 {
		return errors.New("MSIX 清单过大")
	}
	r, err := manifest.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, 1<<20+1))
	var pkg struct {
		XMLName    xml.Name `xml:"Package"`
		Identities []struct {
			Name      string `xml:"Name,attr"`
			Publisher string `xml:"Publisher,attr"`
			Version   string `xml:"Version,attr"`
			Arch      string `xml:"ProcessorArchitecture,attr"`
		} `xml:"Identity"`
	}
	if err != nil || len(data) > 1<<20 || xml.Unmarshal(data, &pkg) != nil || len(pkg.Identities) != 1 {
		return errors.New("无法读取 MSIX 应用标识")
	}
	id := pkg.Identities[0]
	if unsigned {
		if id.Name != "BearList.DirectPreview" || id.Publisher != UnsignedPublisher {
			return errors.New("未签名包须使用 Windows 11 独立测试标识，不可使用商店样包")
		}
	} else if id.Name == "BearList.DirectPreview" || id.Publisher == UnsignedPublisher {
		return errors.New("未签名测试标识不能作为签名包发布")
	}
	if id.Version != version+".0" || id.Arch != "x64" || id.Name == "" || id.Publisher == "" || strings.EqualFold(id.Name, "BearList.StorePreview") || strings.EqualFold(id.Publisher, "CN=BearList Store Preview") {
		return errors.New("MSIX 版本、架构或正式应用标识不匹配")
	}
	return nil
}
