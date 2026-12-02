package service

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"cloudenest_go/internal/agentauth"
	"cloudenest_go/internal/agentstatus"
	"cloudenest_go/internal/service/contract"
	"cloudenest_go/model"

	"github.com/redis/go-redis/v9"
)

const frpStatusKeyPrefix = "frp:device:status:"

var (
	// ErrFrpForbidden 表示当前用户无权限访问目标资源。
	ErrFrpForbidden = contract.ErrForbidden
	// ErrFrpNoMapping 表示设备没有可用映射。
	ErrFrpNoMapping = errors.New("frp mapping not found")
	// ErrFrpBadConfig 表示配置参数不合法。
	ErrFrpBadConfig = errors.New("frp config invalid")
	// ErrFrpNeedServer 表示缺少服务端地址。
	ErrFrpNeedServer = errors.New("frp server_addr is required")
)

// FrpService 承接 FRP 模块业务逻辑。
type FrpService struct {
	repo contract.FrpRepository
	rdb  *redis.Client
}

func NewFrpService(repo contract.FrpRepository, rdb *redis.Client) *FrpService {
	return &FrpService{repo: repo, rdb: rdb}
}

// UpdateDeviceInput 表示设备更新输入。
type UpdateDeviceInput struct {
	ClientIP   string
	DeviceName string
	DeviceIP   string
	Status     *int8
	ClearIP    bool
	Expected   *contract.FrpDeviceSnapshot
}

// CreateMappingInput 表示映射创建输入。
type CreateMappingInput struct {
	ServerID   int64
	ClientIP   string
	DeviceID   int64
	LocalPort  int
	RemotePort *int
	Domain     string
	Status     *int8
}

// UpdateMappingInput 表示映射更新输入。
type UpdateMappingInput struct {
	ClientIP   string
	LocalPort  *int
	RemotePort *int
	Domain     *string
	Status     *int8
	Expected   *contract.FrpMappingSnapshot
}

// DeviceDetailResult 表示设备详情结果。
type DeviceDetailResult struct {
	Device           model.Device
	MappingCount     int64
	LatestConfigTime *time.Time
}

// SaveConfigInput 表示保存配置输入。
type SaveConfigInput struct {
	ServerID         int64
	ServerRevisionID int64
	ClientIP         string
	DeviceID         int64
	ServerAddr       string
	ServerPort       int
	Token            string
}

// DeviceStatusResult 表示设备最近状态结果。
type DeviceStatusResult struct {
	Online          bool
	LastHeartbeat   *string
	LastError       string
	ClientVersion   string
	UpdatedAt       string
	CurrentConfigID string
	Runtime         *agentstatus.Report
	RuntimeProxies  []agentstatus.ProxyView
}

// CreateDevice 创建设备并绑定当前用户。
func (s *FrpService) CreateDevice(ctx context.Context, uid int64, deviceName string, deviceIP string, clientIP ...string) (model.Device, error) {
	device := model.Device{
		UserID:     uid,
		DeviceName: strings.TrimSpace(deviceName),
		DeviceIP:   strings.TrimSpace(deviceIP),
		Status:     1,
	}
	actor := contract.FrpActor{UserID: uid}
	if len(clientIP) > 0 {
		actor.ClientIP = clientIP[0]
	}
	return s.repo.CreateDevice(ctx, actor, device)
}

// ListDevices 查询当前用户可见的设备；管理员可查看全部。
func (s *FrpService) ListDevices(ctx context.Context, uid int64, isAdmin bool, statusFilter *int8, retired ...bool) ([]model.Device, error) {
	return s.repo.ListDevices(ctx, uid, isAdmin, statusFilter, len(retired) > 0 && retired[0])
}

// GetDeviceDetail 查询设备详情（含映射数量、最近配置时间）。
func (s *FrpService) GetDeviceDetail(ctx context.Context, uid int64, isAdmin bool, deviceID int64, retired ...bool) (DeviceDetailResult, error) {
	device, err := s.findDeviceWithPermission(ctx, uid, isAdmin, deviceID, retired...)
	if err != nil {
		return DeviceDetailResult{}, err
	}

	meta, err := s.repo.GetDeviceDetailMeta(ctx, device.ID)
	if err != nil {
		return DeviceDetailResult{}, err
	}

	return DeviceDetailResult{
		Device:           device,
		MappingCount:     meta.MappingCount,
		LatestConfigTime: meta.LatestConfigTime,
	}, nil
}

// UpdateDevice 更新设备名称、IP 和状态。
func (s *FrpService) UpdateDevice(ctx context.Context, uid int64, isAdmin bool, deviceID int64, req UpdateDeviceInput) (model.Device, error) {
	updates := map[string]interface{}{}
	if strings.TrimSpace(req.DeviceName) != "" {
		updates["device_name"] = strings.TrimSpace(req.DeviceName)
	}
	if req.ClearIP {
		if strings.TrimSpace(req.DeviceIP) != "" {
			return model.Device{}, contract.ErrInvalidInput
		}
		updates["device_ip"] = ""
	} else if strings.TrimSpace(req.DeviceIP) != "" {
		updates["device_ip"] = strings.TrimSpace(req.DeviceIP)
	}
	if req.Status != nil {
		updates["status"] = *req.Status
	}

	if len(updates) == 0 {
		return model.Device{}, contract.ErrInvalidInput
	}

	actor := contract.FrpActor{UserID: uid, Admin: isAdmin, ClientIP: req.ClientIP}
	if req.Expected != nil {
		return s.repo.UpdateDevice(ctx, actor, deviceID, updates, *req.Expected)
	}
	return s.repo.UpdateDevice(ctx, actor, deviceID, updates)
}

// DeleteDevice retires the device while preserving its history and reservations.
func (s *FrpService) DeleteDevice(ctx context.Context, uid int64, isAdmin bool, deviceID int64, clientIP ...string) (model.Device, error) {
	actor := contract.FrpActor{UserID: uid, Admin: isAdmin}
	if len(clientIP) > 0 {
		actor.ClientIP = clientIP[0]
	}
	return s.repo.DeleteDevice(ctx, actor, deviceID)
}

// CreateMapping 创建映射，支持自动分配 remote_port。
func (s *FrpService) CreateMapping(ctx context.Context, uid int64, isAdmin bool, req CreateMappingInput) (model.FrpMapping, error) {
	status := int8(1)
	if req.Status != nil {
		status = *req.Status
	}

	return s.repo.CreateMapping(ctx, contract.FrpCreateMappingInput{
		ServerID:   req.ServerID,
		FrpActor:   contract.FrpActor{UserID: uid, Admin: isAdmin, ClientIP: req.ClientIP},
		DeviceID:   req.DeviceID,
		LocalPort:  req.LocalPort,
		RemotePort: req.RemotePort,
		Domain:     req.Domain,
		Status:     status,
	})
}

// ListDeviceMappings 查询某个设备下的映射列表。
func (s *FrpService) ListDeviceMappings(ctx context.Context, uid int64, isAdmin bool, deviceID int64) ([]model.FrpMapping, error) {
	_, err := s.findDeviceWithPermission(ctx, uid, isAdmin, deviceID)
	if err != nil {
		return nil, err
	}

	return s.repo.ListMappingsByDeviceID(ctx, deviceID)
}

// UpdateMapping 更新映射信息（端口、域名、状态）。
func (s *FrpService) UpdateMapping(ctx context.Context, uid int64, isAdmin bool, mappingID int64, req UpdateMappingInput) (model.FrpMapping, error) {
	return s.repo.UpdateMapping(ctx, contract.FrpUpdateMappingInput{
		FrpActor:   contract.FrpActor{UserID: uid, Admin: isAdmin, ClientIP: req.ClientIP},
		MappingID:  mappingID,
		LocalPort:  req.LocalPort,
		RemotePort: req.RemotePort,
		Domain:     req.Domain,
		Status:     req.Status,
		Expected:   req.Expected,
	})
}

// DeleteMapping 删除映射。
func (s *FrpService) DeleteMapping(ctx context.Context, uid int64, isAdmin bool, mappingID int64, clientIP ...string) (model.FrpMapping, error) {
	actor := contract.FrpActor{UserID: uid, Admin: isAdmin}
	if len(clientIP) > 0 {
		actor.ClientIP = clientIP[0]
	}
	return s.repo.DeleteMapping(ctx, actor, mappingID)
}

// PreviewConfig 预览某设备的 frpc.yaml 内容（不入库）。
func (s *FrpService) PreviewConfig(ctx context.Context, uid int64, isAdmin bool, req SaveConfigInput) (string, int64, error) {
	if req.ServerID != 0 || req.ServerRevisionID != 0 {
		_, text, err := s.buildServerConfig(ctx, uid, isAdmin, req, true)
		return text, req.DeviceID, err
	}
	if !validFRPScalar(req.Token, 1024) {
		return "", 0, ErrFrpBadConfig
	}
	if req.Token != "" {
		req.Token = "[redacted]"
	}
	return s.buildConfigTextForDevice(ctx, uid, isAdmin, req.DeviceID, req.ServerAddr, req.ServerPort, req.Token)
}

// SaveConfig 生成并保存设备配置到 frp_config 表。
func (s *FrpService) SaveConfig(ctx context.Context, uid int64, isAdmin bool, req SaveConfigInput) (model.FrpConfig, error) {
	if req.ServerID != 0 || req.ServerRevisionID != 0 {
		cfg, _, err := s.buildServerConfig(ctx, uid, isAdmin, req, false)
		return cfg, err
	}
	text, deviceID, err := s.buildConfigTextForDevice(ctx, uid, isAdmin, req.DeviceID, req.ServerAddr, req.ServerPort, req.Token)
	if err != nil {
		return model.FrpConfig{}, err
	}

	return s.repo.CreateConfig(ctx, uid, isAdmin, model.FrpConfig{DeviceID: &deviceID, ConfigText: text}, req.ClientIP)
}

// ListDeviceConfigs 查询设备配置历史（按时间倒序）。
func (s *FrpService) ListDeviceConfigs(ctx context.Context, uid int64, isAdmin bool, deviceID int64) ([]model.FrpConfig, error) {
	_, err := s.findDeviceWithPermission(ctx, uid, isAdmin, deviceID)
	if err != nil {
		return nil, err
	}

	return s.repo.ListConfigsByDeviceID(ctx, deviceID)
}

// RollbackConfig 将历史配置复制为最新版本，实现回滚。
func (s *FrpService) RollbackConfig(ctx context.Context, uid int64, isAdmin bool, configID int64, clientIP ...string) (model.FrpConfig, model.FrpConfig, error) {
	return s.repo.RollbackConfig(ctx, uid, isAdmin, configID, clientIP...)
}

// GetDeviceStatus 查询设备最近状态。
func (s *FrpService) GetDeviceStatus(ctx context.Context, uid int64, isAdmin bool, deviceID int64) (DeviceStatusResult, error) {
	heartbeat, err := s.repo.GetAgentHeartbeat(ctx, uid, isAdmin, deviceID)
	if err != nil {
		return DeviceStatusResult{}, err
	}
	if heartbeat != nil {
		state := DeviceStatusResult{ClientVersion: heartbeat.ClientVersion}
		if heartbeat.Active && heartbeat.LastSeenAt != nil {
			received := heartbeat.LastSeenAt.UTC().Format(time.RFC3339Nano)
			state.LastHeartbeat = &received
			state.UpdatedAt = received
			state.Online = freshFRPHeartbeat(*heartbeat.LastSeenAt)
			if state.Online {
				state.Runtime = heartbeat.Runtime
				state.RuntimeProxies = heartbeat.RuntimeProxies
			}
		}
		return state, nil
	}

	statusKey := frpStatusKeyPrefix + strconv.FormatInt(deviceID, 10)
	data, err := s.rdb.HGetAll(ctx, statusKey).Result()
	if err != nil {
		return DeviceStatusResult{}, err
	}
	if len(data) == 0 {
		return DeviceStatusResult{Online: false, LastHeartbeat: nil, LastError: "", ClientVersion: ""}, nil
	}

	lastHeartbeat := data["last_heartbeat"]
	// Legacy cache is retained history; only independent Agent heartbeats establish liveness.
	return DeviceStatusResult{
		Online:          false,
		LastHeartbeat:   &lastHeartbeat,
		LastError:       data["last_error"],
		ClientVersion:   data["client_version"],
		UpdatedAt:       data["updated_at"],
		CurrentConfigID: data["current_config_id"],
	}, nil
}

func freshFRPHeartbeat(receivedAt time.Time) bool {
	age := time.Since(receivedAt)
	return age >= 0 && age < agentauth.HeartbeatTTL
}

// findDeviceWithPermission 查询设备并校验当前用户是否有权限访问。
func (s *FrpService) findDeviceWithPermission(ctx context.Context, userID int64, isAdmin bool, deviceID int64, retired ...bool) (model.Device, error) {
	device, err := s.repo.GetDeviceByID(ctx, deviceID, retired...)
	if err != nil {
		return model.Device{}, err
	}
	if isAdmin || device.UserID == userID {
		return device, nil
	}
	return model.Device{}, ErrFrpForbidden
}

// findMappingWithPermission 查询映射并校验当前用户权限。
func (s *FrpService) findMappingWithPermission(ctx context.Context, userID int64, isAdmin bool, mappingID int64) (model.FrpMapping, model.Device, error) {
	mapping, err := s.repo.GetMappingByID(ctx, mappingID)
	if err != nil {
		return model.FrpMapping{}, model.Device{}, err
	}
	device, err := s.findDeviceWithPermission(ctx, userID, isAdmin, mapping.DeviceID)
	if err != nil {
		return model.FrpMapping{}, model.Device{}, err
	}
	return mapping, device, nil
}

// buildConfigTextForDevice 根据设备和映射生成 frpc.yaml 文本。
func (s *FrpService) buildConfigTextForDevice(ctx context.Context, userID int64, isAdmin bool, deviceID int64, serverAddr string, serverPort int, token string) (string, int64, error) {
	if deviceID <= 0 {
		return "", 0, ErrFrpBadConfig
	}

	if _, err := s.findDeviceWithPermission(ctx, userID, isAdmin, deviceID); err != nil {
		return "", 0, err
	}

	serverAddr = strings.TrimSpace(serverAddr)
	if serverAddr == "" {
		return "", 0, ErrFrpNeedServer
	}
	if serverPort == 0 {
		serverPort = 7000
	}
	if serverPort < 1 || serverPort > 65535 {
		return "", 0, ErrFrpBadConfig
	}

	mappings, err := s.repo.ListActiveMappingsByDeviceID(ctx, deviceID)
	if err != nil {
		return "", 0, err
	}
	if len(mappings) == 0 {
		return "", 0, ErrFrpNoMapping
	}

	text, err := generateFRPCYaml(serverAddr, serverPort, token, mappings)
	return text, deviceID, err
}

// generateFRPCYaml 生成基础 frpc.yaml 文本，支持 tcp/http/https 三类代理。
func generateFRPCYaml(serverAddr string, serverPort int, token string, mappings []model.FrpMapping) (string, error) {
	if !validFRPHost(serverAddr) || serverPort < 1 || serverPort > 65535 || !validFRPScalar(token, 1024) || len(mappings) == 0 || len(mappings) > 512 {
		return "", ErrFrpBadConfig
	}
	b := strings.Builder{}
	b.WriteString("serverAddr: ")
	b.WriteString(strconv.Quote(serverAddr))
	b.WriteString("\n")
	b.WriteString("serverPort: ")
	b.WriteString(fmt.Sprintf("%d", serverPort))
	b.WriteString("\n")
	if token != "" {
		b.WriteString("auth:\n")
		b.WriteString("  token: ")
		b.WriteString(strconv.Quote(token))
		b.WriteString("\n")
	}
	b.WriteString("proxies:\n")

	for _, m := range mappings {
		if m.LocalPort < 1 || m.LocalPort > 65535 || (m.Domain == "" && (m.RemotePort < 1 || m.RemotePort > 65535)) {
			return "", ErrFrpBadConfig
		}
		proxyName := fmt.Sprintf("device_%d_map_%d", m.DeviceID, m.ID)
		typeName := "tcp"
		if m.Domain != "" {
			if strings.HasPrefix(m.Domain, "https://") {
				typeName = "https"
			} else {
				typeName = "http"
			}
		}

		b.WriteString("  - name: ")
		b.WriteString(proxyName)
		b.WriteString("\n")
		b.WriteString("    type: ")
		b.WriteString(typeName)
		b.WriteString("\n")
		b.WriteString("    localPort: ")
		b.WriteString(fmt.Sprintf("%d", m.LocalPort))
		b.WriteString("\n")

		if typeName == "tcp" {
			b.WriteString("    remotePort: ")
			b.WriteString(fmt.Sprintf("%d", m.RemotePort))
			b.WriteString("\n")
		} else {
			domain := strings.TrimPrefix(strings.TrimPrefix(m.Domain, "https://"), "http://")
			b.WriteString("    customDomains:\n")
			b.WriteString("      - ")
			if !validFRPHost(strings.TrimPrefix(domain, "*.")) {
				return "", ErrFrpBadConfig
			}
			b.WriteString(strconv.Quote(domain))
			b.WriteString("\n")
		}
	}

	if b.Len() > 32<<10 {
		return "", ErrFrpBadConfig
	}
	return b.String(), nil
}

// FRP evaluates templates before parsing configuration. Quoting alone cannot
// stop template expansion, so reject template delimiters in operator input.
func validFRPScalar(s string, limit int) bool {
	return len(s) <= limit && utf8.ValidString(s) && !strings.Contains(s, "{{") && !strings.Contains(s, "}}") && strings.IndexFunc(s, unicode.IsControl) < 0
}

func validFRPHost(host string) bool {
	if host == "" || !validFRPScalar(host, 253) {
		return false
	}
	if a, err := netip.ParseAddr(host); err == nil {
		return a.Zone() == ""
	}
	for _, label := range strings.Split(strings.TrimSuffix(host, "."), ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
}

// isDuplicateKeyErr 判断是否为唯一键冲突。
func isDuplicateKeyErr(err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "duplicate") || strings.Contains(text, "1062")
}
