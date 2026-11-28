package selfhost

import (
	"errors"
	"sort"
	"strings"

	"nvs-server/models"
)

// ─── 路由写操作（热加载由 InvalidateRoutes 完成） ───

func UpsertRoute(in Route) (*Route, error) {
	in.ID = 0
	if err := ValidatePrefix(in.Prefix); err != nil {
		return nil, err
	}
	target, err := ValidateUpstream(in.Target)
	if err != nil {
		return nil, err
	}
	in.Target = target
	p, err := GetProjectRaw(in.ProjectID)
	if err != nil {
		return nil, errors.New("项目不存在")
	}
	if p.ReviewStatus != ReviewApproved {
		return nil, errors.New("项目尚未审核通过，不能建立对外路由")
	}
	if err := isolationBlocks(in.ProjectID); err != nil {
		return nil, err
	}
	if in.Timeout < 1 || in.Timeout > 120 {
		in.Timeout = 10
	}
	var old Route
	notFound := models.DB.Where("project_id = ?", in.ProjectID).First(&old).Error != nil
	if !notFound {
		in.ID = old.ID
		in.CreatedAt = old.CreatedAt
		if err := models.DB.Save(&in).Error; err != nil {
			return nil, err
		}
	} else if err := models.DB.Create(&in).Error; err != nil {
		return nil, err
	}
	InvalidateRoutes()
	return &in, nil
}

func SetRouteEnabled(id uint, enabled bool) (*Route, error) {
	var r Route
	if err := models.DB.First(&r, id).Error; err != nil {
		return nil, err
	}
	p, err := GetProjectRaw(r.ProjectID)
	if err != nil {
		return nil, err
	}
	if enabled && p.ReviewStatus != ReviewApproved {
		return nil, errors.New("项目未审核通过或已被停止，不能启用路由")
	}
	if enabled {
		if err := isolationBlocks(r.ProjectID); err != nil {
			return nil, err
		}
	}
	r.Enabled = enabled
	r.Status = RouteStopped
	if enabled {
		r.Status = RouteRunning
	}
	r.LastError = ""
	if err := models.DB.Save(&r).Error; err != nil {
		return nil, err
	}
	InvalidateRoutes()
	return &r, nil
}

func DeleteRoute(id uint) error {
	if err := models.DB.Delete(&Route{}, id).Error; err != nil {
		return err
	}
	InvalidateRoutes()
	return nil
}

func ListRoutes(keyword string) ([]Route, error) {
	var list []Route
	q := models.DB.Model(&Route{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		q = q.Where("prefix LIKE ? OR target LIKE ?", "%"+kw+"%", "%"+kw+"%")
	}
	err := q.Order("prefix ASC").Find(&list).Error
	return list, err
}

// SortedEnabledRoutes 供代理表热加载：只返回已审核通过且启用的路由。
func SortedEnabledRoutes() ([]Route, error) {
	var list []Route
	err := models.DB.Table("selfhost_routes").
		Select("selfhost_routes.*").
		Joins("JOIN selfhost_projects ON selfhost_projects.id = selfhost_routes.project_id").
		Where("selfhost_routes.enabled = ? AND selfhost_projects.review_status = ? AND selfhost_projects.deleted_at IS NULL", true, ReviewApproved).
		Find(&list).Error
	if err != nil {
		return nil, err
	}
	// 纵深防御：历史数据里若有保留段前缀（ValidatePrefix 上线前写入的），加载时再挡一次，
	// 避免 NoRoute 抢走 API/静态资源/前端页面。
	out := list[:0]
	for _, r := range list {
		first := strings.SplitN(strings.TrimPrefix(r.Prefix, "/"), "/", 2)[0]
		if reservedProxyPrefixes[first] {
			continue
		}
		out = append(out, r)
	}
	// 最长前缀优先；proxycore 内部也不依赖此顺序（matchPath 取最长）。
	sort.Slice(out, func(i, j int) bool { return len(out[i].Prefix) > len(out[j].Prefix) })
	return out, nil
}

func RouteCount() (int64, int64, error) {
	var total, active int64
	if err := models.DB.Model(&Route{}).Count(&total).Error; err != nil {
		return 0, 0, err
	}
	err := models.DB.Model(&Route{}).Where("enabled = ?", true).Count(&active).Error
	return total, active, err
}
