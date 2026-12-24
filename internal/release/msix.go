package release

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

// CheckMSIX checks the container, not publisher trust. The release machine
// runs SignTool before signing the hash. The site verifies that signed hash.
func CheckMSIX(src io.ReaderAt, size int64, version string) error {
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
	for _, f := range parts {
		if f == nil {
			return errors.New("MSIX 缺少签名或清单，请上传正式签名包")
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
	if id.Version != version+".0" || id.Arch != "x64" || id.Name == "" || id.Publisher == "" || strings.EqualFold(id.Name, "BearList.StorePreview") || strings.EqualFold(id.Publisher, "CN=BearList Store Preview") {
		return errors.New("MSIX 版本、架构或正式应用标识不匹配")
	}
	return nil
}
