package collect

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"smallgo/server/config"
	"smallgo/server/response"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// 单文件上限与临时文件保留时长。
const (
	MaxAttachmentSize = 20 << 20 // 20 MiB
	tmpRetention      = 24 * time.Hour
	maxUploadRequest  = MaxAttachmentSize + (1 << 20) // multipart 开销余量
)

// 扩展名白名单：以扩展名为准（不信任 Content-Type）。图片、常用文档与压缩包。
var allowedExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true,
	".bmp": true, ".heic": true,
	".pdf": true, ".doc": true, ".docx": true, ".xls": true, ".xlsx": true,
	".ppt": true, ".pptx": true, ".txt": true, ".md": true, ".csv": true,
	".zip": true, ".rar": true, ".7z": true,
}

// 存储名是服务端生成的 "UUID.<白名单扩展名>"，下载/落位前都按此校验，
// 即使数据库被写入畸形值也无法构造出路径穿越。
var storedNameRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(jpg|jpeg|png|gif|webp|bmp|heic|pdf|doc|docx|xls|xlsx|ppt|pptx|txt|md|csv|zip|rar|7z)$`)

// uploadsBase 附件根目录：<UploadDir>/collect/。
func uploadsBase() string {
	return filepath.Join(config.C.UploadDir, "collect")
}

func tmpDir() string {
	return filepath.Join(uploadsBase(), "tmp")
}

func responseDir(collectionID, responseID uint) string {
	return filepath.Join(uploadsBase(), strconv.FormatUint(uint64(collectionID), 10),
		strconv.FormatUint(uint64(responseID), 10))
}

// saveTmpFile 把上传的文件写进临时区，返回存储名（UUID.ext）。
func saveTmpFile(fh *multipart.FileHeader) (string, string, error) {
	ext := strings.ToLower(filepath.Ext(fh.Filename))
	if !allowedExts[ext] {
		return "", "", fmt.Errorf("不支持的文件类型 %s", ext)
	}

	src, err := fh.Open()
	if err != nil {
		return "", "", fmt.Errorf("读取文件失败")
	}
	defer src.Close()

	stored := uuid.NewString() + ext
	if err := os.MkdirAll(tmpDir(), 0755); err != nil {
		return "", "", fmt.Errorf("创建目录失败")
	}
	dst, err := os.Create(filepath.Join(tmpDir(), stored))
	if err != nil {
		return "", "", fmt.Errorf("保存文件失败")
	}
	defer dst.Close()

	// 只拷贝上限内的字节，双保险防超限。
	if _, err := io.Copy(dst, io.LimitReader(src, MaxAttachmentSize+1)); err != nil {
		return "", "", fmt.Errorf("保存文件失败")
	}
	return stored, ext, nil
}

// cleanTmpFiles 删除临时区超过 age 的文件。惰性触发 + 每日调度兜底，
// 失败只记日志（临时文件残留无业务影响）。
func cleanTmpFiles(age time.Duration) {
	entries, err := os.ReadDir(tmpDir())
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-age)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		os.Remove(filepath.Join(tmpDir(), e.Name()))
	}
}

// placeFiles 把 Values 里附件字段引用的临时文件落位到正式目录，并写
// Attachment 行。keepExisting=true（修改场景）时，引用了已有附件的存储名
// 直接保留；false（新建/覆盖场景）要求全部来自临时区。
// 调用方保证 resp 已持久化（需要 ID 建目录）。
func placeFiles(db *gorm.DB, collectionID uint, resp *Response, fields []Field, values map[string]interface{}, keepExisting bool) error {
	existing := map[string]Attachment{}
	if keepExisting {
		var rows []Attachment
		if err := db.Where("collection_id = ? AND response_id = ?", collectionID, resp.ID).Find(&rows).Error; err != nil {
			return err
		}
		for _, a := range rows {
			existing[a.StoredName] = a
		}
	}

	kept := map[string]bool{}
	for _, f := range fields {
		if f.Type != FieldFile {
			continue
		}
		refs, _ := values[f.Key].([]fileRef)
		for _, ref := range refs {
			// 修改场景的回显引用：前端对已有附件发 att:<id>，解析回存储名。
			if keepExisting && strings.HasPrefix(ref.Key, "att:") {
				if id, err := strconv.ParseUint(strings.TrimPrefix(ref.Key, "att:"), 10, 64); err == nil {
					var att Attachment
					if err := db.Where("id = ? AND response_id = ? AND collection_id = ?", uint(id), resp.ID, collectionID).
						First(&att).Error; err == nil {
						ref.Key = att.StoredName
					}
				}
			}
			if _, ok := existing[ref.Key]; ok && keepExisting {
				kept[ref.Key] = true
				continue
			}
			if !storedNameRe.MatchString(ref.Key) {
				return fmt.Errorf("「%s」的附件无效，请重新上传", f.Label)
			}
			src := filepath.Join(tmpDir(), ref.Key)
			if _, err := os.Stat(src); err != nil {
				return fmt.Errorf("「%s」的附件不存在或已过期，请重新上传", f.Label)
			}
			if err := os.MkdirAll(responseDir(collectionID, resp.ID), 0755); err != nil {
				return fmt.Errorf("创建目录失败")
			}
			dst := filepath.Join(responseDir(collectionID, resp.ID), ref.Key)
			if err := os.Rename(src, dst); err != nil {
				return fmt.Errorf("保存附件失败")
			}
			att := Attachment{
				CollectionID: collectionID,
				ResponseID:   resp.ID,
				FieldKey:     f.Key,
				OriginalName: sanitizeOriginalName(ref.Name),
				StoredName:   ref.Key,
				Size:         ref.Size,
				ContentType:  detectContentType(dst),
			}
			if err := db.Create(&att).Error; err != nil {
				return err
			}
			kept[ref.Key] = true
		}
	}

	// 清理未再被引用的旧附件（修改场景：换了附件 / 删了附件）。
	for name, att := range existing {
		if kept[name] {
			continue
		}
		if err := db.Delete(&Attachment{}, att.ID).Error; err != nil {
			return err
		}
		os.Remove(filepath.Join(responseDir(collectionID, resp.ID), name))
	}
	return nil
}

// quarantineUploadPath 把待删除目录原子移动到同盘隔离区。数据库事务失败时
// 可以原样还原；提交成功后再由清理任务删除隔离区。
func quarantineUploadPath(path string) (string, error) {
	if _, err := os.Lstat(path); err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	root := filepath.Join(uploadsBase(), ".quarantine")
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(root, "purge-")
	if err != nil {
		return "", err
	}
	dest := filepath.Join(tmp, "payload")
	if err := os.Rename(path, dest); err != nil {
		_ = os.RemoveAll(tmp)
		return "", err
	}
	return dest, nil
}

func restoreQuarantinedPath(original, quarantined string) error {
	if quarantined == "" {
		return nil
	}
	if err := os.Rename(quarantined, original); err != nil {
		return err
	}
	return os.Remove(filepath.Dir(quarantined))
}

func removeQuarantinedPath(quarantined string) error {
	if quarantined == "" {
		return nil
	}
	return os.RemoveAll(filepath.Dir(quarantined))
}

// removeResponseFiles 删除一条提交的全部附件（行 + 文件）。
func removeResponseFiles(db *gorm.DB, collectionID, responseID uint) error {
	_, err := purgeResponseData(db, collectionID, responseID, nil, false)
	return err
}

// purgeResponseData 以“条件删除数据库行 + 文件隔离”为单元永久删除一条提交。
// deletedBefore 非 nil 时只删除该时间前已软删除的记录；requireDeleted 用于
// 回收站手工删除，避免与恢复接口并发时把刚恢复的记录删掉。
func purgeResponseData(db *gorm.DB, collectionID, responseID uint, deletedBefore *time.Time, requireDeleted bool) (bool, error) {
	original := responseDir(collectionID, responseID)
	quarantined, err := quarantineUploadPath(original)
	if err != nil {
		return false, err
	}
	purged := false
	err = db.Transaction(func(tx *gorm.DB) error {
		query := tx.Unscoped().Where("id = ? AND collection_id = ?", responseID, collectionID)
		if requireDeleted {
			query = query.Where("deleted_at IS NOT NULL")
		}
		if deletedBefore != nil {
			query = query.Where("deleted_at IS NOT NULL AND deleted_at < ?", *deletedBefore)
		}
		result := query.Delete(&Response{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		if err := tx.Unscoped().Where("collection_id = ? AND response_id = ?", collectionID, responseID).Delete(&Attachment{}).Error; err != nil {
			return err
		}
		purged = true
		return nil
	})
	if err != nil {
		if restoreErr := restoreQuarantinedPath(original, quarantined); restoreErr != nil {
			return false, fmt.Errorf("purge response: %w; restore files: %v", err, restoreErr)
		}
		return false, err
	}
	if !purged {
		if err := restoreQuarantinedPath(original, quarantined); err != nil {
			return false, err
		}
		return false, nil
	}
	if err := removeQuarantinedPath(quarantined); err != nil {
		return true, err
	}
	return true, nil
}

// deleteCollectionData 级联删除一个搜集的提交、附件与整个附件目录
// （用户删除清理与搜集删除共用）。
func deleteCollectionData(db *gorm.DB, coll *Collection) error {
	_, err := purgeCollectionData(db, coll.ID, nil, false)
	return err
}

// purgeCollectionData 先条件删除父行，再在事务内级联删除子行；目录在事务前
// 隔离，任一步失败都可回滚数据库并还原文件。
func purgeCollectionData(db *gorm.DB, collectionID uint, deletedBefore *time.Time, requireDeleted bool) (bool, error) {
	original := filepath.Join(uploadsBase(), strconv.FormatUint(uint64(collectionID), 10))
	quarantined, err := quarantineUploadPath(original)
	if err != nil {
		return false, err
	}
	purged := false
	err = db.Transaction(func(tx *gorm.DB) error {
		query := tx.Unscoped().Where("id = ?", collectionID)
		if requireDeleted {
			query = query.Where("deleted_at IS NOT NULL")
		}
		if deletedBefore != nil {
			query = query.Where("deleted_at IS NOT NULL AND deleted_at < ?", *deletedBefore)
		}
		result := query.Delete(&Collection{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		if err := tx.Unscoped().Where("collection_id = ?", collectionID).Delete(&Attachment{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("collection_id = ?", collectionID).Delete(&Response{}).Error; err != nil {
			return err
		}
		purged = true
		return nil
	})
	if err != nil {
		if restoreErr := restoreQuarantinedPath(original, quarantined); restoreErr != nil {
			return false, fmt.Errorf("purge collection: %w; restore files: %v", err, restoreErr)
		}
		return false, err
	}
	if !purged {
		if err := restoreQuarantinedPath(original, quarantined); err != nil {
			return false, err
		}
		return false, nil
	}
	if err := removeQuarantinedPath(quarantined); err != nil {
		return true, err
	}
	return true, nil
}

// detectContentType 探测落位文件的真实类型（仅记录，用于下载响应头）。
func detectContentType(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	buf := make([]byte, 512)
	n, _ := f.Read(buf)
	return http.DetectContentType(buf[:n])
}

// sanitizeOriginalName 清洗展示用原始文件名：去路径与控制字符，限长。
func sanitizeOriginalName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" {
		name = "未命名附件"
	}
	if len(name) > 255 {
		name = name[len(name)-255:]
	}
	return name
}

// handlePublicUpload 公开附件上传：校验搜集开放（截止/关闭后凭有效修改码仍可
// 上传，供修改流程换附件）→ 白名单 + 限长 → 临时区。
// 返回 {key, name, size}，提交时凭 key 落位。
func handlePublicUpload(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		coll, err := findCollectionByToken(db, c.Param("token"))
		if err != nil {
			response.ErrorNotFound(c, "搜集不存在或链接已失效")
			return
		}
		if reason := closedReason(coll); reason != "" {
			// 修改流程：请求带有效修改码时放行（与公开修改接口同一规则）。
			code := c.Query("code")
			if code == "" {
				response.ErrorForbidden(c, reason)
				return
			}
			if _, err := findResponseByEditCode(db, coll.ID, code); err != nil {
				response.ErrorForbidden(c, reason)
				return
			}
		}

		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadRequest)
		fh, err := c.FormFile("file")
		if err != nil {
			response.ErrorBadRequest(c, "请上传文件")
			return
		}
		if fh.Size > MaxAttachmentSize {
			response.ErrorBadRequest(c, fmt.Sprintf("文件过大（最大 %d MB）", MaxAttachmentSize>>20))
			return
		}
		if fh.Size <= 0 {
			response.ErrorBadRequest(c, "文件不能为空")
			return
		}

		stored, _, err := saveTmpFile(fh)
		if err != nil {
			response.ErrorBadRequest(c, err.Error())
			return
		}

		// 惰性清理过期临时文件，不阻塞本次响应。
		go cleanTmpFiles(tmpRetention)

		response.Success(c, gin.H{
			"key":  stored,
			"name": sanitizeOriginalName(fh.Filename),
			"size": fh.Size,
		})
	}
}

// handleDownloadAttachment 组织者下载单个附件（校验搜集归属）。
func handleDownloadAttachment(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		att, ok := attachmentForOrganizer(db, c, "id")
		if !ok {
			return
		}
		if !storedNameRe.MatchString(att.StoredName) {
			response.ErrorNotFound(c, "附件不存在")
			return
		}
		path := filepath.Join(responseDir(att.CollectionID, att.ResponseID), att.StoredName)
		if _, err := os.Stat(path); err != nil {
			response.ErrorNotFound(c, "附件文件已丢失")
			return
		}
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Content-Disposition", mimeDisposition(att.OriginalName))
		if att.ContentType != "" {
			c.Header("Content-Type", att.ContentType)
		}
		c.File(path)
	}
}

// handleZipExport 把搜集的全部附件按「序号-判重摘要/字段标签/文件名」打包。
func handleZipExport(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		coll, ok := collectionForOrganizer(db, c, "id")
		if !ok {
			return
		}
		fields, err := ParseFields(coll.Fields)
		if err != nil {
			response.ErrorInternal(c, "字段定义损坏")
			return
		}

		// 序号与判重摘要：按提交分组编号，目录名形如 001-张三。
		var responses []Response
		if err := db.Where("collection_id = ?", coll.ID).Order("submitted_at ASC, id ASC").Find(&responses).Error; err != nil {
			response.ErrorInternal(c, "查询失败")
			return
		}
		responseIDs := make([]uint, 0, len(responses))
		seqByID := map[uint]int{}
		for i, r := range responses {
			responseIDs = append(responseIDs, r.ID)
			seqByID[r.ID] = i + 1
		}
		if len(responseIDs) == 0 {
			response.ErrorNotFound(c, "暂无附件可下载")
			return
		}
		var atts []Attachment
		if err := db.Where("collection_id = ? AND response_id IN ?", coll.ID, responseIDs).Order("response_id ASC, id ASC").Find(&atts).Error; err != nil {
			response.ErrorInternal(c, "查询失败")
			return
		}
		if len(atts) == 0 {
			response.ErrorNotFound(c, "暂无附件可下载")
			return
		}

		c.Header("Content-Type", "application/zip")
		c.Header("Content-Disposition", mimeDisposition(exportBaseName(coll.Title)+"-附件.zip"))
		zw := zip.NewWriter(c.Writer)
		defer zw.Close()

		usedNames := map[string]bool{}
		for _, att := range atts {
			label := att.FieldKey
			if f := FindField(fields, att.FieldKey); f != nil {
				label = f.Label
			}
			dir := fmt.Sprintf("%03d", seqByID[att.ResponseID])
			if dv := dedupDisplay(coll, responses, att.ResponseID); dv != "" {
				dir += "-" + sanitizeZipSegment(dv)
			}
			name := sanitizeZipSegment(att.OriginalName)
			entry := filepath.ToSlash(filepath.Join(dir, sanitizeZipSegment(label), name))
			if usedNames[entry] {
				entry = entry + "-" + strconv.FormatUint(uint64(att.ID), 10)
			}
			usedNames[entry] = true

			w, err := zw.Create(entry)
			if err != nil {
				return
			}
			f, err := os.Open(filepath.Join(responseDir(att.CollectionID, att.ResponseID), att.StoredName))
			if err != nil {
				continue // 文件丢失：zip 里留空位，不中断整个下载
			}
			_, _ = io.Copy(w, f)
			f.Close()
		}
	}
}

// dedupDisplay 打包目录名里的判重值摘要（无判重字段返回 ""）。
func dedupDisplay(coll *Collection, responses []Response, responseID uint) string {
	fields, err := ParseFields(coll.Fields)
	if err != nil || coll.DedupField == "" {
		return ""
	}
	for _, r := range responses {
		if r.ID != responseID {
			continue
		}
		var values map[string]interface{}
		if json.Unmarshal([]byte(r.Values), &values) != nil {
			return ""
		}
		return dedupValue(coll, fields, values)
	}
	return ""
}

// sanitizeZipSegment 清洗 zip 路径段：去分隔符/点号开头/控制字符，限长。
func sanitizeZipSegment(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|' {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if s == "" {
		s = "未命名"
	}
	if len(s) > 80 {
		s = s[:80]
	}
	return s
}

// mimeDisposition 生成 RFC 5987 兼容的附件下载头（中文文件名安全）。
func mimeDisposition(name string) string {
	return mimeFormatDisposition(name)
}

// attachmentForOrganizer 取附件并校验所属搜集归属当前用户；失败时已写响应。
func attachmentForOrganizer(db *gorm.DB, c *gin.Context, param string) (*Attachment, bool) {
	id, err := strconv.ParseUint(c.Param(param), 10, 64)
	if err != nil || id == 0 {
		response.ErrorBadRequest(c, "无效的 ID")
		return nil, false
	}
	var att Attachment
	if err := db.First(&att, uint(id)).Error; err != nil {
		response.ErrorNotFound(c, "附件不存在")
		return nil, false
	}
	var resp Response
	if err := db.Where("id = ?", att.ResponseID).First(&resp).Error; err != nil {
		response.ErrorNotFound(c, "附件不存在")
		return nil, false
	}
	var coll Collection
	if err := db.First(&coll, att.CollectionID).Error; err != nil || coll.UserID != currentUserID(c) {
		response.ErrorNotFound(c, "附件不存在")
		return nil, false
	}
	return &att, true
}
