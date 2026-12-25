package api

import (
	"context"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/attachments"
	"github.com/jack-barr3tt/donna/shared/auth"
	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/clarifications"
	"github.com/jack-barr3tt/donna/shared/followups"
	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/memory"
	"github.com/jack-barr3tt/donna/shared/plans"
	syncsvc "github.com/jack-barr3tt/donna/shared/sync"
	"github.com/jack-barr3tt/donna/shared/tools"
)

// Pinger is the database ping used by GET /api/health.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Availability is a chat or embedding probe used by GET /api/health.
type Availability interface {
	Probe(ctx context.Context) error
}

var _ ServerInterface = (*Server)(nil)

type deviceStore interface {
	RegisterDevice(ctx context.Context, id uuid.UUID, name, token string) error
}

type accountAuth interface {
	SetupRequired(ctx context.Context) (bool, error)
	Setup(ctx context.Context, password string) (auth.Tokens, error)
	Login(ctx context.Context, password string) (auth.Tokens, error)
	Refresh(ctx context.Context, refreshToken string) (auth.Tokens, error)
	Logout(ctx context.Context, refreshToken string) error
}

type robotAuth interface {
	ListRobots(ctx context.Context) ([]auth.Robot, error)
	CreateRobot(ctx context.Context, name string, endpoints []string) (auth.CreatedRobot, error)
	UpdateRobot(ctx context.Context, id uuid.UUID, endpoints []string) (auth.Robot, error)
	RevokeRobot(ctx context.Context, id uuid.UUID) error
	ExchangeRobotCredential(ctx context.Context, credential string) (auth.RobotToken, error)
}

// Server implements the generated OpenAPI handlers.
type Server struct {
	captures       *captures.Service
	devices        deviceStore
	account        accountAuth
	robots         robotAuth
	sync           *syncsvc.Service
	attachments    *attachments.Service
	db             Pinger
	inference      Availability
	embedding      Availability
	runtime        *inference.Runtime
	plans          *plans.Service
	clarifications *clarifications.Service
	tools          *tools.Catalogue
	memory         *memory.Service
	followups      *followups.Service
}

// NewServer returns the API server. captures, devices, sync and attachments may be nil in health-only tests.
func NewServer(svc *captures.Service, devices deviceStore, syncSvc *syncsvc.Service, atts *attachments.Service) *Server {
	return &Server{captures: svc, devices: devices, sync: syncSvc, attachments: atts}
}

// SetDatabase sets the pool used by GET /api/health to report database reachability.
func (s *Server) SetDatabase(db Pinger) {
	s.db = db
}

// SetInference sets the chat and embedding probes used by GET /api/health.
func (s *Server) SetInference(chat, embedding Availability) {
	s.inference = chat
	s.embedding = embedding
}

// SetInferenceRuntime sets the live settings used by GET/PUT /inference.
func (s *Server) SetInferenceRuntime(runtime *inference.Runtime) {
	s.runtime = runtime
}

// SetPlans sets the store used by GET /captures/{id} to include rounds, plans and tool calls.
func (s *Server) SetPlans(store *plans.Service) {
	s.plans = store
}

// SetClarifications sets the store used by GET /captures/{id} to include questions.
func (s *Server) SetClarifications(store *clarifications.Service) {
	s.clarifications = store
}

// SetTools sets the catalogue used by the /tools routes.
func (s *Server) SetTools(catalogue *tools.Catalogue) {
	s.tools = catalogue
}

// SetMemory sets the store used by the /memories routes.
func (s *Server) SetMemory(store *memory.Service) {
	s.memory = store
}

// SetFollowups sets the store used by GET /followups and capture detail.
func (s *Server) SetFollowups(store *followups.Service) {
	s.followups = store
}

// SetAuth sets the account login service used by the /auth routes.
func (s *Server) SetAuth(account accountAuth) {
	s.account = account
}

// SetRobots sets the robot store used by Settings and robot token exchange.
func (s *Server) SetRobots(robots robotAuth) {
	s.robots = robots
}
