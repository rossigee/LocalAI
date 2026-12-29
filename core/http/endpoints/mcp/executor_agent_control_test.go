package mcp

import (
	"context"
	"time"

	"github.com/mudler/LocalAI/core/config"
	mcpRemote "github.com/mudler/LocalAI/core/services/mcp"
	"github.com/mudler/LocalAI/pkg/functions"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type recordingAgentControl struct {
	toolReply      mcpRemote.MCPToolResponse
	discoveryReply mcpRemote.MCPDiscoveryResponse
	discoveries    int
	toolDeadline   time.Time
	discDeadline   time.Time
	toolReq        mcpRemote.MCPToolRequest
	discReq        mcpRemote.MCPDiscoveryRequest
}

func (r *recordingAgentControl) ExecuteMCPTool(ctx context.Context, req mcpRemote.MCPToolRequest) (*mcpRemote.MCPToolResponse, error) {
	r.toolReq = req
	r.toolDeadline, _ = ctx.Deadline()
	reply := r.toolReply
	return &reply, nil
}

func (r *recordingAgentControl) DiscoverMCPTools(ctx context.Context, req mcpRemote.MCPDiscoveryRequest) (*mcpRemote.MCPDiscoveryResponse, error) {
	r.discReq = req
	r.discoveries++
	r.discDeadline, _ = ctx.Deadline()
	reply := r.discoveryReply
	return &reply, nil
}

// The distributed mode switch is interface nil-ness: a nil AgentControl must
// keep MCP sessions local, exactly as a nil messaging client did before.
var _ = Describe("MCP routing through AgentControl", func() {
	var (
		remote config.MCPGenericConfig[config.MCPRemoteServers]
		stdio  config.MCPGenericConfig[config.MCPSTDIOServers]
	)

	It("keeps sessions local when no agent control is wired", func() {
		exec := NewToolExecutor(context.Background(), nil, "agent-control-nil", remote, stdio, nil)
		Expect(exec).To(BeAssignableToTypeOf(&LocalToolExecutor{}))
	})

	It("routes to agent workers when agent control is wired", func() {
		ac := &recordingAgentControl{discoveryReply: mcpRemote.MCPDiscoveryResponse{
			Tools: []mcpRemote.MCPToolDef{{ToolName: "weather", Function: functions.Function{Name: "weather"}}},
		}}
		exec := NewToolExecutor(context.Background(), ac, "agent-control-set", remote, stdio, nil)
		Expect(exec).To(BeAssignableToTypeOf(&DistributedToolExecutor{}))
		Expect(ac.discoveries).To(Equal(1))
		Expect(exec.IsTool("weather")).To(BeTrue())
	})

	Describe("with a selection of servers", func() {
		var ac *recordingAgentControl

		BeforeEach(func() {
			ac = &recordingAgentControl{}
			remote.Servers = config.MCPRemoteServers{
				"issues": {URL: "http://issues.example"}, "logs": {URL: "http://logs.example"}, "admin": {URL: "http://admin.example"},
			}
			stdio.Servers = config.MCPSTDIOServers{"files": {Command: "files"}, "shell": {Command: "shell"}}
		})

		It("sends the worker only the selected servers, to discover and to run", func() {
			exec := NewToolExecutor(context.Background(), ac, "m", remote, stdio, []string{"logs", "files", "unknown"})
			Expect(ac.discReq.RemoteServers.Servers).To(HaveLen(1))
			Expect(ac.discReq.RemoteServers.Servers).To(HaveKey("logs"))
			Expect(ac.discReq.StdioServers.Servers).To(HaveLen(1))
			Expect(ac.discReq.StdioServers.Servers).To(HaveKey("files"))

			_, err := exec.ExecuteTool(context.Background(), "delete_everything", "{}")
			Expect(err).ToNot(HaveOccurred())
			Expect(ac.toolReq.RemoteServers.Servers).To(HaveLen(1))
			Expect(ac.toolReq.RemoteServers.Servers).To(HaveKey("logs"))
			Expect(ac.toolReq.StdioServers.Servers).To(HaveLen(1))
			Expect(ac.toolReq.StdioServers.Servers).To(HaveKey("files"))
			Expect(ac.toolReq.ModelName).To(Equal(ac.discReq.ModelName))
			Expect(remote.Servers).To(HaveLen(3), "the model's own configuration is not changed")
		})

		It("sends no server when none of the selected ones exists", func() {
			NewToolExecutor(context.Background(), ac, "m", remote, stdio, []string{"unknown"})
			Expect(ac.discReq.RemoteServers.Servers).To(BeEmpty())
			Expect(ac.discReq.StdioServers.Servers).To(BeEmpty())
		})

		It("closes the sessions of every selection with the model", func() {
			for _, name := range []string{"closing", "closing#logs", "closing2"} {
				_, err := NamedSessionsFromMCPConfig(name, config.MCPGenericConfig[config.MCPRemoteServers]{},
					config.MCPGenericConfig[config.MCPSTDIOServers]{}, nil)
				Expect(err).ToNot(HaveOccurred())
			}
			DeferCleanup(func() { CloseMCPSessions("closing2") })
			CloseMCPSessions("closing")
			namedCache.mu.Lock()
			defer namedCache.mu.Unlock()
			Expect(namedCache.models).ToNot(HaveKey("closing"))
			Expect(namedCache.models).ToNot(HaveKey("closing#logs"))
			Expect(namedCache.models).To(HaveKey("closing2"))
		})

		It("names the worker's sessions by the selection, whatever its order", func() {
			name := func(servers ...string) string {
				NewToolExecutor(context.Background(), ac, "m", remote, stdio, servers)
				return ac.discReq.ModelName
			}
			Expect(name("logs", "issues")).To(Equal(name("issues", "logs", "logs")))
			Expect(name("logs")).ToNot(Equal(name("issues")))
			Expect(name()).To(Equal("m"))
			Expect(ac.discReq.RemoteServers.Servers).To(HaveLen(3), "no selection means every server")
		})
	})

	It("keeps the worker's tool error text and bounds the call by the tool budget", func() {
		ac := &recordingAgentControl{toolReply: mcpRemote.MCPToolResponse{Error: "tool 'x' not found"}}
		start := time.Now()
		_, err := ExecuteMCPToolCallRemote(context.Background(), ac, "m", remote, stdio, "x", "{}")
		Expect(err).To(MatchError("remote MCP tool error: tool 'x' not found"))
		Expect(ac.toolDeadline).ToNot(BeZero())
		Expect(ac.toolDeadline.Sub(start)).To(BeNumerically("~", config.DefaultMCPToolTimeout, time.Second))
	})

	It("keeps the worker's discovery error text and bounds the call by the discovery budget", func() {
		ac := &recordingAgentControl{discoveryReply: mcpRemote.MCPDiscoveryResponse{Error: "no MCP servers"}}
		start := time.Now()
		_, err := DiscoverMCPToolsRemote(context.Background(), ac, "m", remote, stdio)
		Expect(err).To(MatchError("remote MCP discovery error: no MCP servers"))
		Expect(ac.discDeadline).ToNot(BeZero())
		Expect(ac.discDeadline.Sub(start)).To(BeNumerically("~", config.DefaultMCPDiscoveryTimeout, time.Second))
	})
})
