package services

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"law-oa-go/internal/models"
	"law-oa-go/internal/repositories"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// MockClientRepository Mock客户端仓储
type MockClientRepository struct {
	mock.Mock
}

func (m *MockClientRepository) Create(ctx context.Context, client *models.Client) error {
	args := m.Called(ctx, client)
	return args.Error(0)
}

func (m *MockClientRepository) FindByID(ctx context.Context, id uint) (*models.Client, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Client), args.Error(1)
}

func (m *MockClientRepository) FindByEmail(ctx context.Context, email string) (*models.Client, error) {
	args := m.Called(ctx, email)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Client), args.Error(1)
}

func (m *MockClientRepository) Update(ctx context.Context, client *models.Client) error {
	args := m.Called(ctx, client)
	return args.Error(0)
}

func (m *MockClientRepository) UpdateWithVersion(ctx context.Context, client *models.Client, expectedVersion uint) error {
	args := m.Called(ctx, client, expectedVersion)
	return args.Error(0)
}

func (m *MockClientRepository) Delete(ctx context.Context, id uint) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockClientRepository) List(ctx context.Context, params *repositories.ClientListParams) ([]*models.Client, int64, error) {
	args := m.Called(ctx, params)
	return args.Get(0).([]*models.Client), args.Get(1).(int64), args.Error(2)
}

func (m *MockClientRepository) GetStats(ctx context.Context) (*repositories.ClientStats, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*repositories.ClientStats), args.Error(1)
}

// TestNewClientService 测试客户端服务创建
func TestNewClientService(t *testing.T) {
	mockRepo := &MockClientRepository{}
	service := NewClientService(mockRepo)

	assert.NotNil(t, service)
	assert.Equal(t, mockRepo, service.clientRepo)
}

// TestClientService_CreateClient_Success 测试创建客户端成功
func TestClientService_CreateClient_Success(t *testing.T) {
	mockRepo := &MockClientRepository{}
	service := NewClientService(mockRepo)

	ctx := context.Background()
	req := &CreateClientRequest{
		Name:    "测试客户",
		Type:    "个人",
		Email:   "test@example.com",
		Phone:   "13800138000",
		Address: "测试地址",
		Company: "测试公司",
		Notes:   "测试备注",
	}

	_ = &models.Client{ // unused workaround
		ID:        1,
		Name:      req.Name,
		Email:     req.Email,
		Phone:     req.Phone,
		Address:   req.Address,
		Company:   req.Company,
		Notes:     req.Notes,
		Status:    "active",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	// 设置Mock期望
	mockRepo.On("FindByEmail", ctx, req.Email).Return(nil, nil)
	mockRepo.On("Create", ctx, mock.AnythingOfType("*models.Client")).Return(nil)

	// 执行测试
	result, err := service.CreateClient(ctx, req)

	// 验证结果
	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, req.Name, result.Name)
	assert.Equal(t, req.Email, result.Email)
	assert.Equal(t, models.MaskPhone(req.Phone), result.Phone)
	assert.Equal(t, req.Address, result.Address)
	assert.Equal(t, req.Company, result.Company)
	assert.Equal(t, req.Notes, result.Notes)
	assert.Equal(t, "active", result.Status)

	// 验证Mock调用
	mockRepo.AssertExpectations(t)
}

func TestClientService_CreateEnterpriseClientUsesSocialCreditIdentity(t *testing.T) {
	mockRepo := &MockClientRepository{}
	service := NewClientService(mockRepo)
	ctx := context.Background()
	req := &CreateClientRequest{
		Name: "虚构企业客户", Type: "企业", Email: "enterprise-identity@example.test",
		IdentityType: "SOCIAL_CREDIT_CODE", IdentityNumber: "91310000TEST000018",
		CreatedBy: 7,
	}
	mockRepo.On("FindByEmail", ctx, req.Email).Return(nil, nil)
	mockRepo.On("Create", ctx, mock.MatchedBy(func(client *models.Client) bool {
		return client.IdentityType == models.IdentityTypeSocialCredit &&
			client.IdentityNumber == "91310000TEST000018" && client.IDCard == "" && client.CreatedBy == 7
	})).Return(nil)

	result, err := service.CreateClient(ctx, req)
	require.NoError(t, err)
	require.Equal(t, models.IdentityTypeSocialCredit, result.IdentityType)
	require.Equal(t, "913***0018", result.IdentityNumber)
	require.Empty(t, result.IDCard)
	mockRepo.AssertExpectations(t)
}

// TestClientService_CreateClient_EmailAlreadyExists 测试邮箱已存在
func TestClientService_CreateClient_EmailAlreadyExists(t *testing.T) {
	mockRepo := &MockClientRepository{}
	service := NewClientService(mockRepo)

	ctx := context.Background()
	req := &CreateClientRequest{
		Name:  "测试客户",
		Type:  "个人",
		Email: "existing@example.com",
	}

	existingClient := &models.Client{
		ID:    1,
		Name:  "已存在客户",
		Email: "existing@example.com",
	}

	// 设置Mock期望
	mockRepo.On("FindByEmail", ctx, req.Email).Return(existingClient, nil)

	// 执行测试
	result, err := service.CreateClient(ctx, req)

	// 验证结果
	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "Email already exists")

	// 验证Mock调用
	mockRepo.AssertExpectations(t)
}

// TestClientService_CreateClient_InvalidEmail 测试无效邮箱
func TestClientService_CreateClient_InvalidEmail(t *testing.T) {
	mockRepo := &MockClientRepository{}
	service := NewClientService(mockRepo)

	ctx := context.Background()
	req := &CreateClientRequest{
		Name:  "测试客户",
		Type:  "个人",
		Email: "invalid-email",
	}

	// 执行测试
	result, err := service.CreateClient(ctx, req)

	// 验证结果
	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "Invalid email format")

	// 验证Mock调用 - 不应该有任何数据库调用
	mockRepo.AssertNotCalled(t, "FindByEmail")
	mockRepo.AssertNotCalled(t, "Create")
}

// TestClientService_CreateClient_InvalidPhone 测试无效电话
func TestClientService_CreateClient_InvalidPhone(t *testing.T) {
	mockRepo := &MockClientRepository{}
	service := NewClientService(mockRepo)

	ctx := context.Background()
	req := &CreateClientRequest{
		Name:  "测试客户",
		Type:  "个人",
		Phone: "invalid-phone-with-chinese-中文",
	}

	// 执行测试
	result, err := service.CreateClient(ctx, req)

	// 验证结果
	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "Invalid phone format")
}

// TestClientService_GetClientByID_Success 测试根据ID获取客户端成功
func TestClientService_GetClientByID_Success(t *testing.T) {
	mockRepo := &MockClientRepository{}
	service := NewClientService(mockRepo)

	ctx := context.Background()
	clientID := uint(1)

	expectedClient := &models.Client{
		ID:        clientID,
		Name:      "测试客户",
		Email:     "test@example.com",
		Status:    "active",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	// 设置Mock期望
	mockRepo.On("FindByID", ctx, clientID).Return(expectedClient, nil)

	// 执行测试
	result, err := service.GetClientByID(ctx, clientID)

	// 验证结果
	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, clientID, result.ID)
	assert.Equal(t, expectedClient.Name, result.Name)
	assert.Equal(t, expectedClient.Email, result.Email)
	assert.Equal(t, expectedClient.Status, result.Status)

	// 验证Mock调用
	mockRepo.AssertExpectations(t)
}

// TestClientService_GetClientByID_NotFound 测试客户端不存在
func TestClientService_GetClientByID_NotFound(t *testing.T) {
	mockRepo := &MockClientRepository{}
	service := NewClientService(mockRepo)

	ctx := context.Background()
	clientID := uint(999)

	// 设置Mock期望
	mockRepo.On("FindByID", ctx, clientID).Return(nil, nil)

	// 执行测试
	result, err := service.GetClientByID(ctx, clientID)

	// 验证结果
	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "Client not found")

	// 验证Mock调用
	mockRepo.AssertExpectations(t)
}

// TestClientService_UpdateClient_Success 测试更新客户端成功
func TestClientService_UpdateClient_Success(t *testing.T) {
	mockRepo := &MockClientRepository{}
	service := NewClientService(mockRepo)

	ctx := context.Background()
	clientID := uint(1)

	existingClient := &models.Client{
		ID:        clientID,
		Name:      "原始名称",
		Email:     "original@example.com",
		Status:    "active",
		Version:   1,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	updateReq := &UpdateClientRequest{
		Version: clientUintPtr(1),
		Name:    clientStringPtr("更新名称"),
		Email:   clientStringPtr("updated@example.com"),
		Phone:   clientStringPtr("13900139000"),
		Address: clientStringPtr("更新地址"),
		Status:  clientStringPtr("inactive"),
	}

	// 设置Mock期望
	mockRepo.On("FindByID", ctx, clientID).Return(existingClient, nil)
	mockRepo.On("FindByEmail", ctx, "updated@example.com").Return(nil, nil)
	mockRepo.On("UpdateWithVersion", ctx, mock.AnythingOfType("*models.Client"), uint(1)).Return(nil)
	mockRepo.On("FindByID", ctx, clientID).Return(existingClient, nil) // 更新后再次查询

	// 执行测试
	result, err := service.UpdateClient(ctx, clientID, updateReq)

	// 验证结果
	require.NoError(t, err)
	assert.NotNil(t, result)

	// 验证Mock调用
	mockRepo.AssertExpectations(t)
}

// TestClientService_UpdateClient_VersionConflict 测试更新时版本冲突
func TestClientService_UpdateClient_VersionConflict(t *testing.T) {
	mockRepo := &MockClientRepository{}
	service := NewClientService(mockRepo)

	ctx := context.Background()
	clientID := uint(1)
	existingClient := &models.Client{
		ID:      clientID,
		Name:    "原始客户",
		Email:   "original@example.com",
		Status:  "active",
		Version: 2,
	}

	updateReq := &UpdateClientRequest{
		Version: clientUintPtr(1),
		Name:    clientStringPtr("更新名称"),
	}

	mockRepo.On("FindByID", ctx, clientID).Return(existingClient, nil)
	mockRepo.On("UpdateWithVersion", ctx, mock.AnythingOfType("*models.Client"), uint(1)).Return(repositories.ErrClientVersionConflict)

	result, err := service.UpdateClient(ctx, clientID, updateReq)

	assert.ErrorIs(t, err, ErrClientVersionConflict)
	assert.Nil(t, result)
	mockRepo.AssertExpectations(t)
}

// TestClientService_UpdateClient_EmailConflict 测试更新时邮箱冲突
func TestClientService_UpdateClient_EmailConflict(t *testing.T) {
	mockRepo := &MockClientRepository{}
	service := NewClientService(mockRepo)

	ctx := context.Background()
	clientID := uint(1)

	existingClient := &models.Client{
		ID:      clientID,
		Name:    "原始客户",
		Email:   "original@example.com",
		Version: 1,
	}

	anotherClient := &models.Client{
		ID:    2,
		Name:  "另一个客户",
		Email: "another@example.com",
	}

	updateReq := &UpdateClientRequest{
		Version: clientUintPtr(1),
		Name:    clientStringPtr("更新名称"),
		Email:   clientStringPtr("another@example.com"), // 使用已存在的邮箱
	}

	// 设置Mock期望
	mockRepo.On("FindByID", ctx, clientID).Return(existingClient, nil)
	mockRepo.On("FindByEmail", ctx, "another@example.com").Return(anotherClient, nil)

	// 执行测试
	result, err := service.UpdateClient(ctx, clientID, updateReq)

	// 验证结果
	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "Email already exists")

	// 验证Mock调用
	mockRepo.AssertExpectations(t)
}

// TestClientService_DeleteClient_Success 测试删除客户端成功
func TestClientService_DeleteClient_Success(t *testing.T) {
	mockRepo := &MockClientRepository{}
	service := NewClientService(mockRepo)

	ctx := context.Background()
	clientID := uint(1)

	// 设置Mock期望
	mockRepo.On("Delete", ctx, clientID).Return(nil)

	// 执行测试
	err := service.DeleteClient(ctx, clientID)

	// 验证结果
	assert.NoError(t, err)

	// 验证Mock调用
	mockRepo.AssertExpectations(t)
}

// TestClientService_DeleteClient_NotFound 测试删除不存在的客户端
func TestClientService_DeleteClient_NotFound(t *testing.T) {
	mockRepo := &MockClientRepository{}
	service := NewClientService(mockRepo)

	ctx := context.Background()
	clientID := uint(999)

	// 设置Mock期望
	mockRepo.On("Delete", ctx, clientID).Return(gorm.ErrRecordNotFound)

	// 执行测试
	err := service.DeleteClient(ctx, clientID)

	// 验证结果
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "Client not found")

	// 验证Mock调用
	mockRepo.AssertExpectations(t)
}

// TestClientService_ListClients_Success 测试获取客户端列表成功
func TestClientService_ListClients_Success(t *testing.T) {
	mockRepo := &MockClientRepository{}
	service := NewClientService(mockRepo)

	ctx := context.Background()
	req := &ClientListRequest{
		Page:     1,
		PageSize: 10,
		Status:   "active",
		Search:   "测试",
	}

	expectedClients := []*models.Client{
		{
			ID:     1,
			Name:   "测试客户1",
			Status: "active",
		},
		{
			ID:     2,
			Name:   "测试客户2",
			Status: "active",
		},
	}

	// 设置Mock期望
	mockRepo.On("List", ctx, &repositories.ClientListParams{
		Page:     1,
		PageSize: 10,
		Status:   "active",
		Search:   "测试",
	}).Return(expectedClients, int64(2), nil)

	// 执行测试
	result, total, err := service.ListClients(ctx, req)

	// 验证结果
	require.NoError(t, err)
	assert.Len(t, result, 2)
	assert.Equal(t, int64(2), total)
	assert.Equal(t, "测试客户1", result[0].Name)
	assert.Equal(t, "测试客户2", result[1].Name)

	// 验证Mock调用
	mockRepo.AssertExpectations(t)
}

// TestClientService_GetClientStats_Success 测试获取客户端统计成功
func TestClientService_GetClientStats_Success(t *testing.T) {
	mockRepo := &MockClientRepository{}
	service := NewClientService(mockRepo)

	ctx := context.Background()

	expectedStats := &repositories.ClientStats{
		TotalClients:        100,
		ActiveClients:       80,
		InactiveClients:     20,
		NewClientsThisMonth: 5,
	}

	// 设置Mock期望
	mockRepo.On("GetStats", ctx).Return(expectedStats, nil)

	// 执行测试
	result, err := service.GetClientStats(ctx)

	// 验证结果
	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, int64(100), result.Total)
	assert.Equal(t, int64(80), result.ActiveClients)
	assert.Equal(t, int64(20), result.InactiveClients)
	assert.Equal(t, int64(5), result.MonthlyNew)

	// 验证Mock调用
	mockRepo.AssertExpectations(t)
}

// TestClientService_CreateClient_WithoutEmail 测试不提供邮箱创建客户端
func TestClientService_CreateClient_WithoutEmail(t *testing.T) {
	mockRepo := &MockClientRepository{}
	service := NewClientService(mockRepo)

	ctx := context.Background()
	req := &CreateClientRequest{
		Name:    "测试客户",
		Type:    "个人",
		Phone:   "13800138000",
		Address: "测试地址",
	}

	// 设置Mock期望
	mockRepo.On("Create", ctx, mock.AnythingOfType("*models.Client")).Return(nil)

	// 执行测试
	result, err := service.CreateClient(ctx, req)

	// 验证结果
	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, req.Name, result.Name)
	assert.Equal(t, models.MaskPhone(req.Phone), result.Phone)
	assert.Equal(t, "", result.Email) // 邮箱应该为空

	// 验证Mock调用
	mockRepo.AssertExpectations(t)
}

// TestClientService_CreateClient_ValidationError 测试创建客户端验证错误
func TestClientService_CreateClient_ValidationError(t *testing.T) {
	mockRepo := &MockClientRepository{}
	service := NewClientService(mockRepo)

	ctx := context.Background()

	testCases := []struct {
		name   string
		req    *CreateClientRequest
		errMsg string
	}{
		{
			name: "空名称",
			req: &CreateClientRequest{
				Name: "",
			},
			errMsg: "name is required",
		},
		{
			name: "名称过长",
			req: &CreateClientRequest{
				Name: string(make([]byte, 101)), // 101个字符
			},
			errMsg: "name is too long",
		},
		{
			name: "电话过长",
			req: &CreateClientRequest{
				Name:  "正常名称",
				Phone: string(make([]byte, 21)), // 21个字符
			},
			errMsg: "phone is too long",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// 执行测试
			result, err := service.CreateClient(ctx, tc.req)

			// 验证结果
			assert.Error(t, err)
			assert.Nil(t, result)
		})
	}
}

// TestClientService_toClientResponse 测试客户端响应转换
func TestClientService_toClientResponse(t *testing.T) {
	mockRepo := &MockClientRepository{}
	service := NewClientService(mockRepo)

	client := &models.Client{
		ID:        1,
		Name:      "测试客户",
		Email:     "test@example.com",
		Phone:     "13800138000",
		Address:   "测试地址",
		Company:   "测试公司",
		Notes:     "测试备注",
		Status:    "active",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	// 执行测试
	result := service.toClientResponse(client)

	// 验证结果
	assert.NotNil(t, result)
	assert.Equal(t, client.ID, result.ID)
	assert.Equal(t, client.Name, result.Name)
	assert.Equal(t, client.Email, result.Email)
	assert.Equal(t, models.MaskPhone(client.Phone), result.Phone)
	assert.Equal(t, client.Address, result.Address)
	assert.Equal(t, client.Company, result.Company)
	assert.Equal(t, client.Notes, result.Notes)
	assert.Equal(t, client.Status, result.Status)
	assert.Equal(t, client.CreatedAt, result.CreatedAt)
	assert.Equal(t, client.UpdatedAt, result.UpdatedAt)
}

// BenchmarkClientService_CreateClient 基准测试创建客户端性能
func BenchmarkClientService_CreateClient(b *testing.B) {
	mockRepo := &MockClientRepository{}
	service := NewClientService(mockRepo)

	ctx := context.Background()
	req := &CreateClientRequest{
		Name:    "基准测试客户",
		Type:    "个人",
		Email:   "benchmark@example.com",
		Phone:   "13800138000",
		Address: "基准测试地址",
	}

	// 设置Mock期望
	mockRepo.On("FindByEmail", ctx, req.Email).Return(nil, nil)
	mockRepo.On("Create", ctx, mock.AnythingOfType("*models.Client")).Return(nil)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := service.CreateClient(ctx, req)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// 辅助函数
func clientStringPtr(s string) *string {
	return &s
}

func clientUintPtr(v uint) *uint {
	return &v
}

// TestClientService_Integration_CompleteWorkflow 测试客户端服务完整工作流
func TestClientService_Integration_CompleteWorkflow(t *testing.T) {
	mockRepo := &MockClientRepository{}
	service := NewClientService(mockRepo)

	ctx := context.Background()

	// 1. 创建客户端
	createReq := &CreateClientRequest{
		Name:    "集成测试客户",
		Type:    "个人",
		Email:   "integration@example.com",
		Phone:   "13800138000",
		Address: "集成测试地址",
	}

	_ = &models.Client{ // unused workaround
		ID:        1,
		Name:      createReq.Name,
		Email:     createReq.Email,
		Phone:     createReq.Phone,
		Address:   createReq.Address,
		Status:    "active",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	// 2. 获取客户端
	getClient := &models.Client{
		ID:        1,
		Name:      createReq.Name,
		Email:     createReq.Email,
		Status:    "active",
		Version:   1,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	// 3. 更新客户端
	updatedClient := &models.Client{
		ID:        1,
		Name:      "更新后的集成测试客户",
		Email:     createReq.Email,
		Status:    "active",
		Version:   2,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	// 设置Mock期望 - 创建
	mockRepo.On("FindByEmail", ctx, createReq.Email).Return(nil, nil)
	mockRepo.On("Create", ctx, mock.AnythingOfType("*models.Client")).Return(nil)

	// 设置Mock期望 - 获取
	mockRepo.On("FindByID", ctx, uint(1)).Return(getClient, nil)

	// 设置Mock期望 - 更新
	mockRepo.On("FindByID", ctx, uint(1)).Return(getClient, nil)
	mockRepo.On("UpdateWithVersion", ctx, mock.AnythingOfType("*models.Client"), uint(1)).Return(nil)
	mockRepo.On("FindByID", ctx, uint(1)).Return(updatedClient, nil)

	// 设置Mock期望 - 删除
	mockRepo.On("Delete", ctx, uint(1)).Return(nil)

	// 执行工作流测试

	// 1. 创建客户端
	created, err := service.CreateClient(ctx, createReq)
	require.NoError(t, err)
	assert.NotNil(t, created)

	// 2. 获取客户端
	fetched, err := service.GetClientByID(ctx, 1)
	require.NoError(t, err)
	assert.NotNil(t, fetched)

	// 3. 更新客户端
	updateReq := &UpdateClientRequest{
		Version: clientUintPtr(1),
		Name:    clientStringPtr("更新后的集成测试客户"),
	}
	updated, err := service.UpdateClient(ctx, 1, updateReq)
	require.NoError(t, err)
	assert.NotNil(t, updated)

	// 4. 删除客户端
	err = service.DeleteClient(ctx, 1)
	assert.NoError(t, err)

	// 验证所有Mock调用
	mockRepo.AssertExpectations(t)
}

type asyncConflictRepoMock struct {
	mu      sync.Mutex
	records map[string]*models.ConflictCheckRecord
}

func newAsyncConflictRepoMock() *asyncConflictRepoMock {
	return &asyncConflictRepoMock{records: make(map[string]*models.ConflictCheckRecord)}
}

func (r *asyncConflictRepoMock) SaveCheckRecord(_ context.Context, record *models.ConflictCheckRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	copied := *record
	r.records[record.CheckID] = &copied
	return nil
}

func (r *asyncConflictRepoMock) GetCheckRecord(_ context.Context, checkID string) (*models.ConflictCheckRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	record := r.records[checkID]
	if record == nil {
		return nil, nil
	}
	copied := *record
	return &copied, nil
}

func (r *asyncConflictRepoMock) GetTaskResultRecord(ctx context.Context, checkID string) (*models.ConflictCheckRecord, error) {
	return r.GetCheckRecord(ctx, checkID)
}

func (r *asyncConflictRepoMock) UpdateCheckRecord(_ context.Context, record *models.ConflictCheckRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	copied := *record
	r.records[record.CheckID] = &copied
	return nil
}

func (r *asyncConflictRepoMock) ClaimConflictCheckRun(_ context.Context, checkID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	record, ok := r.records[checkID]
	if !ok || record.CheckStatus != ConflictTaskStatusQueued {
		return errors.New("conflict check task not claimable")
	}
	record.CheckStatus = ConflictTaskStatusRunning
	record.UpdatedAt = time.Now()
	return nil
}

func (r *asyncConflictRepoMock) FinalizeConflictCheck(_ context.Context, record *models.ConflictCheckRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	stored, ok := r.records[record.CheckID]
	if !ok || stored.CheckStatus != ConflictTaskStatusRunning {
		return errors.New("conflict check task not running")
	}
	copied := *record
	r.records[record.CheckID] = &copied
	return nil
}

func (r *asyncConflictRepoMock) FinalizeConflictCheckWithAssociation(ctx context.Context, record *models.ConflictCheckRecord, _ repositories.ConflictSubjectAssociation) error {
	return r.FinalizeConflictCheck(ctx, record)
}

func (r *asyncConflictRepoMock) GetCheckHistory(context.Context, string, int) ([]*models.ConflictCheckRecord, error) {
	return nil, nil
}

func (r *asyncConflictRepoMock) GetConflictCases(context.Context, *repositories.ConflictSearchParams) ([]*models.ConflictCase, error) {
	return nil, nil
}

func (r *asyncConflictRepoMock) GetPotentialConflicts(context.Context, string, uint, []string, time.Time) ([]*models.ConflictCase, error) {
	return nil, nil
}

func (r *asyncConflictRepoMock) GetClientRelations(context.Context, string) ([]*models.ClientRelation, error) {
	return nil, nil
}

func (r *asyncConflictRepoMock) SaveConflictCases(context.Context, []*models.ConflictCase) error {
	return nil
}

func (r *asyncConflictRepoMock) GetConflictRules(context.Context, bool) ([]*models.ConflictRule, error) {
	return nil, nil
}

func (r *asyncConflictRepoMock) SaveConflictRule(context.Context, *models.ConflictRule) error {
	return nil
}

func (r *asyncConflictRepoMock) UpdateConflictRule(context.Context, *models.ConflictRule) error {
	return nil
}

func (r *asyncConflictRepoMock) GetMCPStandards(context.Context, bool) (*models.MCPStandards, error) {
	return nil, nil
}

func (r *asyncConflictRepoMock) SaveMCPStandards(context.Context, *models.MCPStandards) error {
	return nil
}

func (r *asyncConflictRepoMock) GetConflictStats(context.Context, string) (*repositories.ConflictStats, error) {
	return nil, nil
}

type fakeConflictDetectionService struct{}

func (fakeConflictDetectionService) PerformConflictCheck(_ context.Context, request *models.ConflictCheckRequest) (*models.ConflictCheckResponse, error) {
	return &models.ConflictCheckResponse{
		CheckID:       request.CheckID,
		HasConflict:   false,
		ConflictCases: []*models.ConflictCase{},
		RiskAssessment: &models.RiskAssessment{
			OverallRisk: "LOW",
			RiskScore:   0.1,
		},
		Recommendations: []string{"可以继续处理此案件"},
		CheckTime:       time.Now(),
		Duration:        12,
	}, nil
}

func (fakeConflictDetectionService) GetCheckHistory(context.Context, string, int) ([]*models.ConflictCheckRecord, error) {
	return nil, nil
}

func (fakeConflictDetectionService) GetConflictStats(context.Context, string) (*repositories.ConflictStats, error) {
	return nil, nil
}

func TestAsyncConflictCheckService_CreateTaskAndGetResult(t *testing.T) {
	repo := newAsyncConflictRepoMock()
	service := NewAsyncConflictCheckService(repo, fakeConflictDetectionService{})

	task, err := service.CreateTask(context.Background(), &models.ConflictCheckRequest{
		ClientID:    "1",
		ClientName:  "测试客户",
		ClientType:  "PERSON",
		CaseName:    "测试案件",
		CaseType:    "civil",
		SearchDepth: "STANDARD",
		UserID:      "1",
		SearchYears: 5,
		RequestTime: time.Now(),
	})

	require.NoError(t, err)
	require.NotEmpty(t, task.TaskID)
	assert.Equal(t, ConflictTaskStatusQueued, task.Status)

	require.Eventually(t, func() bool {
		taskStatus, err := service.GetTask(context.Background(), task.TaskID)
		return err == nil && taskStatus.Status == ConflictTaskStatusCompleted
	}, time.Second, 10*time.Millisecond)

	result, err := service.GetTaskResult(context.Background(), task.TaskID)
	require.NoError(t, err)
	require.NotNil(t, result.Task)
	assert.Equal(t, ConflictTaskStatusCompleted, result.Task.Status)
	assert.Equal(t, task.TaskID, result.Result["checkId"])
}

type waiverWorkflowRepoMock struct {
	applications map[string]*models.WaiverApplication
	records      map[string][]*models.WaiverApprovalRecord
	review       *models.ConflictReview
}

func newWaiverWorkflowRepoMock() *waiverWorkflowRepoMock {
	return &waiverWorkflowRepoMock{
		applications: make(map[string]*models.WaiverApplication),
		records:      make(map[string][]*models.WaiverApprovalRecord),
	}
}

func (r *waiverWorkflowRepoMock) WithLockedWaiverCheck(_ context.Context, _ string, run func(*gorm.DB) error) error {
	return run(nil)
}

func (r *waiverWorkflowRepoMock) GetLatestConflictReview(context.Context, string) (*models.ConflictReview, error) {
	return r.review, nil
}

func (r *waiverWorkflowRepoMock) CreateWaiverApplication(_ context.Context, application *models.WaiverApplication) error {
	copied := *application
	r.applications[application.ID] = &copied
	return nil
}

func (r *waiverWorkflowRepoMock) GetWaiverApplication(_ context.Context, id string) (*models.WaiverApplication, error) {
	application := r.applications[id]
	if application == nil {
		return nil, gorm.ErrRecordNotFound
	}
	copied := *application
	return &copied, nil
}

func (r *waiverWorkflowRepoMock) GetWaiverApplicationsByConflictCheck(_ context.Context, conflictCheckID string) ([]*models.WaiverApplication, error) {
	var applications []*models.WaiverApplication
	for _, application := range r.applications {
		if application.ConflictCheckID == conflictCheckID {
			copied := *application
			applications = append(applications, &copied)
		}
	}
	return applications, nil
}

func (r *waiverWorkflowRepoMock) UpdateWaiverApplication(_ context.Context, application *models.WaiverApplication) error {
	copied := *application
	r.applications[application.ID] = &copied
	return nil
}

func (r *waiverWorkflowRepoMock) CreateWaiverApprovalRecord(_ context.Context, record *models.WaiverApprovalRecord) error {
	copied := *record
	r.records[record.WaiverApplicationID] = append(r.records[record.WaiverApplicationID], &copied)
	return nil
}

func (r *waiverWorkflowRepoMock) GetWaiverApprovalRecords(_ context.Context, applicationID string) ([]*models.WaiverApprovalRecord, error) {
	records := r.records[applicationID]
	copied := make([]*models.WaiverApprovalRecord, 0, len(records))
	for _, record := range records {
		recordCopy := *record
		copied = append(copied, &recordCopy)
	}
	return copied, nil
}

func TestWaiverWorkflowService_StatusTransitions(t *testing.T) {
	ctx := context.Background()
	db := setupSQLiteForConflictDetection(t)
	waiverRepo := newWaiverWorkflowRepoMock()
	conflictRepo := newAsyncConflictRepoMock()
	check := &models.ConflictCheckRecord{
		CheckID:          "check-001",
		SearchParameters: models.JSON{"coverage_status": "COMPLETE", "subjectCaseId": "900002"},
		ClientID:         "client-001",
		CaseName:         "股权收购专项",
		HasConflict:      true,
		RiskLevel:        "HIGH",
		UserID:           42,
		CheckStatus:      "COMPLETED",
		CheckResult: models.JSON{
			"riskAssessment": map[string]interface{}{
				"riskLevel": "HIGH",
				"score":     0.87,
			},
		},
	}
	require.NoError(t, conflictRepo.SaveCheckRecord(ctx, check))
	users := waiverTestUsers(t, db)
	waiverGateFixture(t, db, check, 900002)
	service := NewWaiverWorkflowService(waiverRepo, conflictRepo, nil, users).WithIndependenceGate(db)
	durationDays := 180
	application, err := service.CreateWaiver(ctx, "approval-001", "7", "申请律师", "admin", &CreateWaiverRequest{
		ConflictCheckID:    "check-001",
		Rationale:          "客户已充分知情，且可通过隔离措施降低风险。",
		AssignedReviewer:   "9",
		ProposedConditions: []string{"建立信息隔离墙", "限制项目组访问范围"},
		ReviewPriority:     "HIGH",
		DurationDays:       &durationDays,
	})
	require.NoError(t, err)
	require.NotNil(t, application)
	assert.Equal(t, WaiverStatusUnderReview, application.Status)
	assert.Equal(t, "client-001", application.ClientID)
	assert.Equal(t, "42", application.LawyerID)
	assert.Equal(t, "COMPLIANCE_REVIEW", valueOrEmpty(application.CurrentStage))
	require.NotNil(t, application.RequestedExpiryDate)

	decided, err := service.DecideWaiver(ctx, application.ID, "9", "合规负责人", "compliance", &WaiverDecisionRequest{
		Decision:       "approve",
		DecisionReason: "风险可通过附加条件控制",
		ApprovedConditions: map[string]interface{}{
			"items": []string{"月度复核", "禁止共享敏感资料"},
		},
	})
	require.NoError(t, err)
	require.NotNil(t, decided)
	assert.Equal(t, WaiverStatusApproved, decided.Status)
	assert.Equal(t, "FINAL_APPROVAL", valueOrEmpty(decided.CurrentStage))
	updatedConflict, err := conflictRepo.GetCheckRecord(ctx, "check-001")
	require.NoError(t, err)
	require.NotContains(t, updatedConflict.CheckResult, "decision")
	require.NotContains(t, updatedConflict.CheckResult, "waiver")

	records, err := waiverRepo.GetWaiverApprovalRecords(ctx, application.ID)
	require.NoError(t, err)
	require.Len(t, records, 1)
	assert.Equal(t, WaiverDecisionApprove, records[0].Decision)
	require.NotNil(t, records[0].EffectiveDate)
	require.NotNil(t, records[0].ExpiryDate)
	require.NotNil(t, records[0].NextReviewDate)

	past := time.Now().Add(-time.Hour)
	waiverRepo.applications[application.ID].RequestedExpiryDate = &past
	expired, err := service.GetConflictWaiver(ctx, "check-001", "7", "admin")
	require.NoError(t, err)
	assert.Equal(t, WaiverStatusExpired, expired.Status)
	updatedConflict, err = conflictRepo.GetCheckRecord(ctx, "check-001")
	require.NoError(t, err)
	require.NotContains(t, updatedConflict.CheckResult, "decision")
	require.Equal(t, WaiverStatusApproved, waiverRepo.applications[application.ID].Status)
}

func TestWaiverWorkflowService_EnforcesOwnershipAndSeparationOfDuties(t *testing.T) {
	ctx := context.Background()
	db := setupSQLiteForConflictDetection(t)
	users := waiverTestUsers(t, db)
	waiverRepo := newWaiverWorkflowRepoMock()
	conflictRepo := newAsyncConflictRepoMock()
	secure := &models.ConflictCheckRecord{
		CheckID: "check-secure", SearchParameters: models.JSON{"coverage_status": "COMPLETE", "subjectCaseId": "900004"}, ClientID: "client-secure", UserID: 7, CheckStatus: "COMPLETED", CheckResult: models.JSON{"decision": map[string]interface{}{"status": "BLOCKED"}},
	}
	require.NoError(t, conflictRepo.SaveCheckRecord(ctx, secure))
	waiverGateFixture(t, db, secure, 900004)
	service := NewWaiverWorkflowService(waiverRepo, conflictRepo, nil, users).WithIndependenceGate(db)
	require.NoError(t, conflictRepo.SaveCheckRecord(ctx, &models.ConflictCheckRecord{
		CheckID: "check-unbound", UserID: 7, CheckResult: models.JSON{"decision": map[string]interface{}{"status": "BLOCKED"}},
	}))
	_, err := service.CreateWaiver(ctx, "", "7", "申请律师", "lawyer", &CreateWaiverRequest{
		ConflictCheckID: "check-unbound", Rationale: "未绑定主体的记录不应进入豁免流程", AssignedReviewer: "9", ProposedConditions: []string{"无"},
	})
	require.ErrorContains(t, err, "缺少客户或承办律师绑定")
	require.NoError(t, conflictRepo.SaveCheckRecord(ctx, &models.ConflictCheckRecord{
		CheckID: "check-clear", SearchParameters: models.JSON{"coverage_status": "COMPLETE"}, ClientID: "client-clear", UserID: 7, CheckStatus: "COMPLETED", CheckResult: models.JSON{"decision": map[string]interface{}{"status": "CLEAR"}},
	}))
	_, err = service.CreateWaiver(ctx, "", "7", "申请律师", "lawyer", &CreateWaiverRequest{
		ConflictCheckID: "check-clear", Rationale: "无冲突记录不应申请豁免", AssignedReviewer: "9", ProposedConditions: []string{"无"},
	})
	require.ErrorContains(t, err, "only available")

	_, err = service.CreateWaiver(ctx, "", "8", "其他律师", "lawyer", &CreateWaiverRequest{
		ConflictCheckID: "check-secure", Rationale: "无权申请", AssignedReviewer: "9", ProposedConditions: []string{"隔离"},
	})
	require.ErrorContains(t, err, "task owner")
	_, err = service.CreateWaiver(ctx, "", "7", "申请律师", "lawyer", &CreateWaiverRequest{
		ConflictCheckID: "check-secure", Rationale: "非法类型不应写入数据库", AssignedReviewer: "9",
		ProposedConditions: []string{"隔离"}, WaiverType: "ARBITRARY",
	})
	require.ErrorContains(t, err, "unsupported waiver_type")

	application, err := service.CreateWaiver(ctx, "", "7", "申请律师", "lawyer", &CreateWaiverRequest{
		ConflictCheckID: "check-secure", Rationale: "申请知情同意并建立隔离措施", AssignedReviewer: "9", ProposedConditions: []string{"建立信息隔离墙"},
	})
	require.NoError(t, err)
	record, err := conflictRepo.GetCheckRecord(ctx, "check-secure")
	require.NoError(t, err)
	decision := record.CheckResult["decision"].(map[string]interface{})
	assert.Equal(t, "BLOCKED", decision["status"])

	_, err = service.DecideWaiver(ctx, application.ID, "7", "申请律师", "admin", &WaiverDecisionRequest{
		Decision: "approve", DecisionReason: "尝试自批",
	})
	require.ErrorIs(t, err, ErrWaiverForbidden)
	_, err = service.DecideWaiver(ctx, application.ID, "8", "无关人员", "lawyer", &WaiverDecisionRequest{
		Decision: "approve", DecisionReason: "无权审批",
	})
	require.ErrorIs(t, err, ErrWaiverForbidden)
}

func TestWaiverReviewerAndApprovalGate(t *testing.T) {
	ctx := context.Background()
	db := setupSQLiteForConflictDetection(t)
	users := waiverTestUsers(t, db)
	waivers := newWaiverWorkflowRepoMock()
	checks := newAsyncConflictRepoMock()
	check := &models.ConflictCheckRecord{
		CheckID: "review-gates", ClientID: "1", UserID: 7, HasConflict: true, CheckStatus: "COMPLETED",
		SearchParameters: models.JSON{"coverage_status": "COMPLETE", "subjectCaseId": "900003"},
		CheckResult:      models.JSON{"decision": models.JSON{"status": "REVIEW_REQUIRED", "coverageStatus": "COVERAGE_LIMITED"}},
	}
	require.NoError(t, checks.SaveCheckRecord(ctx, check))
	waiverGateFixture(t, db, check, 900003)
	service := NewWaiverWorkflowService(waivers, checks, nil, users).WithIndependenceGate(db)
	req := &CreateWaiverRequest{ConflictCheckID: check.CheckID, Rationale: "synthetic", ProposedConditions: []string{"separate teams"}, AssignedReviewer: "9"}
	create := func() (*models.WaiverApplication, error) {
		return service.CreateWaiver(ctx, "", "7", "owner", "lawyer", req)
	}
	assertGate := func(err error, code string) {
		t.Helper()
		var gate *ApprovalConflictGateError
		require.ErrorAs(t, err, &gate)
		require.Equal(t, code, gate.Code)
	}
	_, err := create()
	assertGate(err, "CONFLICT_COVERAGE_INCOMPLETE")
	check.CheckResult["decision"] = models.JSON{"coverageStatus": "COMPLETE"}
	check.CheckResult["review"] = models.JSON{"decision": "insufficient_information"}
	require.NoError(t, checks.UpdateCheckRecord(ctx, check))
	_, err = create()
	assertGate(err, "CONFLICT_REVIEW_INSUFFICIENT")
	delete(check.CheckResult, "review")
	require.NoError(t, checks.UpdateCheckRecord(ctx, check))
	for _, id := range []string{"7", "8", "10", "99999", "invalid"} {
		req.AssignedReviewer = id
		_, err = create()
		require.ErrorIs(t, err, ErrWaiverForbidden, id)
	}
	require.Empty(t, waivers.applications)
	req.AssignedReviewer = "9"
	app, err := create()
	require.NoError(t, err)
	decide := func(actor, action string) (*models.WaiverApplication, error) {
		return service.DecideWaiver(ctx, app.ID, actor, "forged", "director", &WaiverDecisionRequest{Decision: action, DecisionReason: "synthetic"})
	}
	waivers.review = &models.ConflictReview{CheckID: check.CheckID, Decision: "insufficient_information"}
	_, err = create()
	assertGate(err, "CONFLICT_REVIEW_INSUFFICIENT")
	_, err = decide("8", "APPROVE")
	require.ErrorIs(t, err, ErrWaiverForbidden)
	require.NoError(t, db.Model(&models.User{}).Where("id = 9").Update("status", "inactive").Error)
	_, err = decide("9", "REJECT")
	require.ErrorIs(t, err, ErrWaiverForbidden)
	require.NoError(t, db.Model(&models.User{}).Where("id = 9").Updates(map[string]any{"role": "lawyer", "status": "active"}).Error)
	_, err = decide("9", "APPROVE")
	require.ErrorIs(t, err, ErrWaiverForbidden)
	require.NoError(t, db.Model(&models.User{}).Where("id = 9").Update("role", "conflict_officer").Error)
	_, err = decide("9", "APPROVED")
	require.ErrorContains(t, err, "unsupported waiver decision")
	_, err = decide("9", "APPROVE")
	assertGate(err, "CONFLICT_REVIEW_INSUFFICIENT")
	require.Empty(t, waivers.records[app.ID])
	require.Equal(t, WaiverStatusUnderReview, waivers.applications[app.ID].Status)
	for _, action := range []string{"REQUEST_CHANGES", "ESCALATE", "REJECT"} {
		changed, err := decide("9", action)
		require.NoError(t, err)
		if action == "REJECT" {
			require.Equal(t, WaiverStatusRejected, changed.Status)
		} else {
			require.Equal(t, WaiverStatusUnderReview, changed.Status)
		}
	}
	require.Len(t, waivers.records[app.ID], 3)
}
