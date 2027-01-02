package api

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/shared/attachments"
	"github.com/jack-barr3tt/donna/shared/auth"
	"github.com/jack-barr3tt/donna/shared/followups"
	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/memory"
	"github.com/jack-barr3tt/donna/shared/plans"
	"github.com/jack-barr3tt/donna/shared/questions"
	"github.com/jack-barr3tt/donna/shared/registry"
	"github.com/jack-barr3tt/donna/shared/store"
	syncsvc "github.com/jack-barr3tt/donna/shared/sync"
	"github.com/jack-barr3tt/donna/shared/threads"
	"github.com/jack-barr3tt/donna/shared/tools"
)

// Pinger is the database ping used by GET /api/health.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Availability is a chat, summary or embedding probe used by GET /api/health.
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
	Authenticate(ctx context.Context, accessToken string) (uuid.UUID, error)
}

type robotAuth interface {
	ListRobots(ctx context.Context) ([]auth.Robot, error)
	CreateRobot(ctx context.Context, name string, endpoints []string, expiry string) (auth.CreatedRobot, error)
	RevokeRobot(ctx context.Context, id uuid.UUID) error
}

// Server implements the generated OpenAPI handlers.
type Server struct {
	threads         *threads.Service
	devices         deviceStore
	account         accountAuth
	robots          robotAuth
	sync            *syncsvc.Service
	attachments     *attachments.Service
	db              Pinger
	inference       Availability
	summary         Availability
	embedding       Availability
	runtime         *inference.Runtime
	usage           *store.Store
	plans           *plans.Service
	questions       *questions.Service
	tools           *tools.Catalogue
	registry        *registry.Client
	memory          *memory.Service
	followups       *followups.Service
	livePool        *pgxpool.Pool
	hub             *liveHub
	threadSummaries bool
}

// NewServer returns the API server. threads, devices, sync and attachments may be nil in health-only tests.
func NewServer(svc *threads.Service, devices deviceStore, syncSvc *syncsvc.Service, atts *attachments.Service) *Server {
	return &Server{threads: svc, devices: devices, sync: syncSvc, attachments: atts, threadSummaries: true}
}

// SetThreadSummaries controls whether thread JSON includes stored AI summaries.
func (s *Server) SetThreadSummaries(enabled bool) {
	s.threadSummaries = enabled
}

// SetDatabase sets the pool used by GET /api/health to report database reachability.
func (s *Server) SetDatabase(db Pinger) {
	s.db = db
}

// SetInference sets the chat, summary and embedding probes used by GET /api/health.
func (s *Server) SetInference(chat, summary, embedding Availability) {
	s.inference = chat
	s.summary = summary
	s.embedding = embedding
}

// SetInferenceRuntime sets the live settings used by GET/PUT /inference.
func (s *Server) SetInferenceRuntime(runtime *inference.Runtime) {
	s.runtime = runtime
}

// SetUsage sets the store used by GET /inference/usage and GET /tools/usage.
func (s *Server) SetUsage(usage *store.Store) {
	s.usage = usage
}

// SetPlans sets the store used by GET /threads/{id} to include agent turns, plans and tool calls.
func (s *Server) SetPlans(store *plans.Service) {
	s.plans = store
}

// SetQuestions sets the store used by GET /threads/{id} to include questions.
func (s *Server) SetQuestions(store *questions.Service) {
	s.questions = store
}

// SetTools sets the catalogue used by the /tools routes.
func (s *Server) SetTools(catalogue *tools.Catalogue) {
	s.tools = catalogue
}

// SetRegistry sets the mcp.tc catalogue client used by Settings.
func (s *Server) SetRegistry(client *registry.Client) {
	s.registry = client
}

// SetMemory sets the store used by the /memories routes.
func (s *Server) SetMemory(store *memory.Service) {
	s.memory = store
}

// SetFollowups sets the store used by GET /followups and thread detail.
func (s *Server) SetFollowups(store *followups.Service) {
	s.followups = store
}

// SetAuth sets the account login service used by the /auth routes.
func (s *Server) SetAuth(account accountAuth) {
	s.account = account
}

// SetRobots sets the robot store used by Settings.
func (s *Server) SetRobots(robots robotAuth) {
	s.robots = robots
}
