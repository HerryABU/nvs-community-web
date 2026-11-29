package selfhost

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"nvs-server/config"
	"nvs-server/models"
)

func GetProject(id uint) (*Project, error) {
	var p Project
	err := models.DB.Preload("Runtime").Preload("Route").First(&p, id).Error
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func GetProjectRaw(id uint) (*Project, error) {
	var p Project
	err := models.DB.First(&p, id).Error
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func ListMyProjects(userID uint, keyword string) ([]Project, int64, error) {
	var list []Project
	var total int64
	q := models.DB.Model(&Project{}).Where("user_id = ?", userID)
	if keyword = strings.TrimSpace(keyword); keyword != "" {
		q = q.Where("name LIKE ? OR slug LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := q.Order("updated_at DESC").Find(&list).Error
	return list, total, err
}

// ListPublic 广场只展示审核通过、公开、且已配置可用路由的项目。
func ListPublic(keyword, lang string) ([]Project, int64, error) {
	var list []Project
	var total int64
	q := models.DB.Model(&Project{}).
		Where("review_status = ? AND visibility = ?", ReviewApproved, VisPublic)
	if lang = normalizeLang(lang); lang != "" {
		q = q.Where("language = ?", lang)
	}
	if keyword = strings.TrimSpace(keyword); keyword != "" {
		q = q.Where("name LIKE ? OR description LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := q.Order("updated_at DESC").Find(&list).Error
	return list, total, err
}

func ListRuntimes(enabledOnly bool) ([]Runtime, error) {
	var list []Runtime
	q := models.DB.Model(&Runtime{})
	if enabledOnly {
		q = q.Where("enabled = ?", true)
	}
	err := q.Order("language ASC, sort ASC, id ASC").Find(&list).Error
	return list, err
}

func FindRuntime(id uint) (*Runtime, error) {
	var r Runtime
	if err := models.DB.First(&r, id).Error; err != nil {
		return nil, err
	}
	return &r, nil
}

func ListReviewLogs(projectID uint) ([]ReviewLog, error) {
	var list []ReviewLog
	err := models.DB.Where("project_id = ?", projectID).Order("id DESC").Limit(50).Find(&list).Error
	return list, err
}

func SourceRequiredByConfig() bool {
	return models.GetPlatformConfig(SourceRequiredConfigKey) != "0"
}

// ─── 写操作 ───

func CreateRuntime(in Runtime) (*Runtime, error) {
	if err := ValidateRuntime(&in); err != nil {
		return nil, err
	}
	var dup int64
	models.DB.Model(&Runtime{}).Where("language = ? AND version = ?", in.Language, in.Version).Count(&dup)
	if dup > 0 {
		return nil, errors.New("该语言版本已存在")
	}
	if err := models.DB.Create(&in).Error; err != nil {
		return nil, err
	}
	return &in, nil
}

func UpdateRuntime(id uint, in Runtime) (*Runtime, error) {
	r, err := FindRuntime(id)
	if err != nil {
		return nil, err
	}
	if err := ValidateRuntime(&in); err != nil {
		return nil, err
	}
	r.Language, r.Version, r.Label, r.Kind = in.Language, in.Version, in.Label, in.Kind
	r.InstallHint, r.DownloadURL, r.Checksum = in.InstallHint, in.DownloadURL, in.Checksum
	r.ExecPath = in.ExecPath
	r.Enabled, r.Sort = in.Enabled, in.Sort
	if err := models.DB.Save(r).Error; err != nil {
		return nil, err
	}
	// 运行时目录变更可能改变「是否必须附源码」的口径，立即刷新代理表。
	InvalidateRoutes()
	return r, nil
}

func DeleteRuntime(id uint) error {
	var used int64
	models.DB.Model(&Project{}).Where("runtime_id = ?", id).Count(&used)
	if used > 0 {
		return errors.New("仍有项目绑定该运行时，不能删除")
	}
	return models.DB.Delete(&Runtime{}, id).Error
}

// CreateProject 建项目。初始状态 draft，绝不直接对外。
func CreateProject(userID uint, in Project) (*Project, error) {
	in.ID = 0
	in.UserID = userID
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.Language = normalizeLang(in.Language)
	in.Mode = strings.ToLower(strings.TrimSpace(in.Mode))
	if err := ValidateSlug(in.Slug); err != nil {
		return nil, err
	}
	if len([]rune(in.Name)) < 2 || len([]rune(in.Name)) > 128 {
		return nil, errors.New("项目名称长度应为 2-128 字")
	}
	if !langRe.MatchString(in.Language) {
		return nil, errors.New("语言标识不合法")
	}
	if in.Mode != ModeSource && in.Mode != ModeCompiled {
		return nil, errors.New("项目模式只能是 source 或 compiled")
	}
	if in.RuntimeID == 0 {
		return nil, errors.New("请选择运行时版本")
	}
	in.ReviewStatus = ReviewDraft
	in.ReviewNote = ""
	in.ReviewerFieldsClear()
	in.Visibility = VisPrivate
	in.LocalExec = false // 预留开关：本轮不接受置真
	if err := models.DB.Create(&in).Error; err != nil {
		return nil, err
	}
	return &in, nil
}

func (p *Project) ReviewerFieldsClear() {
	p.ReviewedBy = 0
	p.ReviewedAt = nil
}

func UpdateProject(userID uint, id uint, in Project, isAdminUser bool) (*Project, error) {
	p, err := GetProjectRaw(id)
	if err != nil {
		return nil, err
	}
	if !isAdminUser && p.UserID != userID {
		return nil, errors.New("无权修改该项目")
	}
	if p.ReviewStatus == ReviewApproved || p.ReviewStatus == ReviewPending {
		// 已过审/待审内容改动后必须重新审核，避免「先审后改」绕过门禁。
		p.ReviewStatus = ReviewDraft
		p.ReviewNote = "内容已修改，需重新提交审核"
		p.ReviewedBy, p.ReviewedAt = 0, nil
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	in.Language = normalizeLang(in.Language)
	p.Name, p.Description = in.Name, in.Description
	p.Language = in.Language
	p.RuntimeID = in.RuntimeID
	p.BuildCommand, p.StartCommand = in.BuildCommand, in.StartCommand
	if in.Upstream != "" {
		up, err := ValidateUpstream(in.Upstream)
		if err != nil {
			return nil, err
		}
		p.Upstream = up
	}
	if err := models.DB.Save(p).Error; err != nil {
		return nil, err
	}
	InvalidateRoutes()
	return p, nil
}

// DeleteProject 同时清理落盘文件与路由。
func DeleteProject(userID, id uint, isAdminUser bool) error {
	p, err := GetProjectRaw(id)
	if err != nil {
		return err
	}
	if !isAdminUser && p.UserID != userID {
		return errors.New("无权删除该项目")
	}
	models.DB.Where("project_id = ?", id).Delete(&Route{})
	models.DB.Where("project_id = ?", id).Delete(&ReviewLog{})
	if err := models.DB.Delete(&Project{}, id).Error; err != nil {
		return err
	}
	// 落盘目录按「项目所有者」拼，不能用操作者 userID：管理员删他人项目时
	// 用操作者 ID 会指向不存在的目录，导致真实文件永久残留在磁盘上。
	dir := filepath.Join(config.SelfHostDir, strconv.FormatUint(uint64(p.UserID), 10), strconv.FormatUint(uint64(id), 10))
	_ = os.RemoveAll(dir)
	// 顺带清掉该项目的限额配置与文件授权，避免残留孤儿行。
	models.DB.Where("project_id = ?", id).Delete(&ProjectLimit{})
	models.DB.Where("project_id = ?", id).Delete(&FileGrant{})
	InvalidateRoutes()
	refreshQuotaState()
	return nil
}

// AttachFile 保存上传文件并更新项目字段（调用方已做权限校验）。
func AttachFile(p *Project, suffix string, relPath, origName string) error {
	if suffix == "source" {
		p.SourceFile, p.SourceName = relPath, origName
	} else {
		p.BinaryFile, p.BinaryName = relPath, origName
	}
	// 换文件即需重审：只更新白名单字段，避免整结构体 Updates 误写审核状态。
	fields := map[string]interface{}{
		"review_status": ReviewDraft,
		"review_note":   "",
	}
	if suffix == "source" {
		fields["source_file"], fields["source_name"] = relPath, origName
	} else {
		fields["binary_file"], fields["binary_name"] = relPath, origName
	}
	if err := models.DB.Model(&Project{}).Where("id = ?", p.ID).Updates(fields).Error; err != nil {
		return err
	}
	if suffix == "source" {
		p.SourceFile, p.SourceName = relPath, origName
	} else {
		p.BinaryFile, p.BinaryName = relPath, origName
	}
	p.ReviewStatus, p.ReviewNote = ReviewDraft, ""
	return nil
}

// SubmitForReview 提交审核（源码门禁在这里再验一次，防止旧项目绕过）。
func SubmitForReview(id, userID uint) error {
	p, err := GetProjectRaw(id)
	if err != nil {
		return err
	}
	if p.UserID != userID {
		return errors.New("只能提交自己的项目")
	}
	if p.ReviewStatus == ReviewPending {
		return errors.New("项目正在审核中")
	}
	if p.SourceFile == "" {
		return errors.New("请先上传源码包")
	}
	if p.Mode == ModeCompiled && p.BinaryFile == "" && SourceRequired(p.Language, p.SourceWaived) {
		return errors.New("编译版项目需同时提供可执行文件")
	}
	// 可执行文件必须有启动参数/命令，否则运维与隔离检测都无从下手。
	if p.BinaryFile != "" && strings.TrimSpace(p.StartCommand) == "" {
		return errors.New("上传可执行文件的项目必须填写启动参数（启动命令）")
	}
	if p.Upstream == "" {
		return errors.New("请先填写作者自带服务地址")
	}
	if err := isolationBlocks(p.ID); err != nil {
		return err
	}
	p.ReviewStatus = ReviewPending
	p.ReviewNote = ""
	if err := models.DB.Model(&Project{}).Where("id = ?", p.ID).Select("review_status", "review_note", "updated_at").Updates(p).Error; err != nil {
		return err
	}
	return addLog(id, userID, "submit", "")
}

func ReviewProject(id, operatorID uint, approve bool, note string, waiveSource bool) error {
	p, err := GetProjectRaw(id)
	if err != nil {
		return err
	}
	if p.ReviewStatus != ReviewPending {
		return errors.New("只有待审项目可审核")
	}
	action := ReviewApproved
	if !approve {
		action = ReviewRejected
	} else if waiveSource {
		p.SourceWaived = true
	}
	p.ReviewStatus = action
	p.ReviewNote = strings.TrimSpace(note)
	p.ReviewedBy, p.ReviewedAt = operatorID, timePtr(time.Now())
	if err := models.DB.Model(&Project{}).Where("id = ?", p.ID).Select("review_status", "review_note", "reviewed_by", "reviewed_at", "source_waived", "updated_at").
		Updates(p).Error; err != nil {
		return err
	}
	if addErr := addLog(id, operatorID, action, p.ReviewNote); addErr != nil {
		return addErr
	}
	InvalidateRoutes()
	return nil
}

func SuspendProject(id, operatorID uint, suspend bool, note string) error {
	p, err := GetProjectRaw(id)
	if err != nil {
		return err
	}
	action := ReviewApproved
	verb := "restore"
	if suspend {
		action, verb = ReviewSuspended, "suspend"
	}
	p.ReviewStatus = action
	p.ReviewNote = strings.TrimSpace(note)
	p.ReviewedBy, p.ReviewedAt = operatorID, timePtr(time.Now())
	if err := models.DB.Model(&Project{}).Where("id = ?", p.ID).Select("review_status", "review_note", "reviewed_by", "reviewed_at", "updated_at").Updates(p).Error; err != nil {
		return err
	}
	InvalidateRoutes()
	return addLog(id, operatorID, verb, p.ReviewNote)
}

func SetVisibility(id, userID uint, vis string, isAdminUser bool) error {
	p, err := GetProjectRaw(id)
	if err != nil {
		return err
	}
	if !isAdminUser && p.UserID != userID {
		return errors.New("无权修改该项目")
	}
	if vis != VisPrivate && vis != VisPublic {
		return errors.New("可见性只能是 private 或 public")
	}
	if vis == VisPublic && p.ReviewStatus != ReviewApproved {
		return errors.New("项目审核通过后才能设为公开")
	}
	p.Visibility = vis
	return models.DB.Model(&Project{}).Where("id = ?", p.ID).Update("visibility", vis).Error
}

func addLog(projectID, operatorID uint, action, note string) error {
	return models.DB.Create(&ReviewLog{ProjectID: projectID, OperatorID: operatorID, Action: action, Note: note}).Error
}

func timePtr(t time.Time) *time.Time { return &t }
