package collect

import (
	"bytes"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	qrcode "github.com/skip2/go-qrcode"
	"gorm.io/gorm"
)

// 二维码生成与标签打印。
//
// 几千个维度组合要贴到实物上，所以除了单个二维码，还要能批量导出：
//   - GET /collect/qrcode?text=...&size=320  单张 PNG，弹窗预览用
//   - GET /collect/collections/:id/labels.zip 全部组合的 PNG 打包
//   - GET /collect/collections/:id/labels.pdf A4 标签页，可直接打印裁切

// handleQRCode 按文本生成二维码 PNG。公开接口：填写页分享弹窗与维度页都要用，
// 内容由调用方给定，不涉及数据泄露。
func handleQRCode(c *gin.Context) {
	text := strings.TrimSpace(c.Query("text"))
	if text == "" {
		c.Status(http.StatusBadRequest)
		return
	}
	if len(text) > 2000 {
		c.Status(http.StatusBadRequest)
		return
	}
	size := 320
	if v := c.Query("size"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 80 && n <= 1024 {
			size = n
		}
	}
	// 纠错级别用中等：标签可能被磨损或反光，M 级在尺寸与容错间比较平衡。
	img, err := qrcode.Encode(text, qrcode.Medium, size)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	c.Header("Content-Type", "image/png")
	c.Header("Cache-Control", "public, max-age=86400")
	_, _ = c.Writer.Write(img)
}

// qrPNG 生成二维码 PNG 字节，供导出复用。
func qrPNG(text string, size int) ([]byte, error) {
	return qrcode.Encode(text, qrcode.Medium, size)
}

// unitScanURL 拼出扫码地址。scanBase 由调用方给（服务端知道自己对外的基址）。
func unitScanURL(scanBase, code string) string {
	base := strings.TrimRight(scanBase, "/")
	return base + "/s/" + code
}

var _ = bytes.MinRead
var _ = gorm.ErrRecordNotFound
