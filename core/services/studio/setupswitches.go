package studio

import (
	"context"

	"github.com/mudler/xlog"

	"github.com/mudler/LocalAI/core/services/studio/wellknown"
)

// A new chat in the composer starts from the default setup of the person
// (LocalAI/setups.json): its model, its tool switches and its effort. A chat
// created through the API with no saved agent, no project and no origin starts
// from the same switches, so a client that sends none gets the chat the
// composer would make. The model stays the request's: the API always names one,
// and a setup's model is a composer convenience.

// defaultSetupSwitches returns the switches of the default setup of user, or
// none when there is no default setup or it names no setup. A list that does
// not clean is dropped (see cleanSetup), and a setups file that cannot be read
// is no setup either: a preference must never stop a chat from starting.
func (s *Service) defaultSetupSwitches(ctx context.Context, user string) Switches {
	if s.d.Files == nil || !s.d.Files.Available() {
		return Switches{}
	}
	doc, err := s.WellKnown().Read(ctx, principal(user), wellknown.Setups, "")
	if err != nil {
		xlog.Warn("studio: could not read the default setup", "error", err)
		return Switches{}
	}
	return s.cleanSetup(setupTools(doc.Data))
}

// cleanSetup cleans each list of a setup on its own: a list that no longer
// fits (an add-on, skill or tool group that is gone) is dropped and the others
// stay, as the composer shows the setup it can.
func (s *Service) cleanSetup(setup Switches) Switches {
	var out Switches
	if v, err := s.cleanGroups(setup.BuiltinsOff, false); err == nil {
		out.BuiltinsOff = v
	}
	if v, err := s.cleanGroups(setup.BuiltinsOn, true); err == nil {
		out.BuiltinsOn = v
	}
	if v, err := cleanAddonSwitches(setup.AddonsOff); err == nil {
		out.AddonsOff = v
	}
	if v, err := cleanMcpSwitches(setup.McpOff); err == nil {
		out.McpOff = v
	}
	if v, err := cleanSkillSwitches(setup.SkillsOff); err == nil {
		out.SkillsOff = v
	}
	return out
}

// setupTools returns the switches a setups document's default setup names. It
// is as tolerant as the composer's reader: a missing default, one that names no
// setup, and values of the wrong type are skipped.
func setupTools(data map[string]any) Switches {
	id, _ := data["default"].(string)
	if id == "" {
		return Switches{}
	}
	list, _ := data["setups"].([]any)
	for _, raw := range list {
		setup, _ := raw.(map[string]any)
		if got, _ := setup["id"].(string); got != id {
			continue
		}
		tools, _ := setup["tools"].(map[string]any)
		return Switches{
			BuiltinsOff: stringsOf(tools["builtins_off"]),
			BuiltinsOn:  stringsOf(tools["builtins_on"]),
			AddonsOff:   stringsOf(tools["addons_off"]),
			McpOff:      stringsOf(tools["mcp_off"]),
			SkillsOff:   stringsOf(tools["skills_off"]),
		}
	}
	return Switches{}
}

// stringsOf returns the non-empty strings of a decoded JSON array.
func stringsOf(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, raw := range list {
		if str, ok := raw.(string); ok && str != "" {
			out = append(out, str)
		}
	}
	return out
}

// withSetup returns the switches a new plain chat starts with: the request's
// lists, with the setup's filling the ones the request left empty. A list the
// request set wins whole, as the composer sends the lists it shows.
func withSetup(setup, in Switches) Switches {
	in.BuiltinsOff = firstOf(in.BuiltinsOff, setup.BuiltinsOff)
	in.BuiltinsOn = firstOf(in.BuiltinsOn, setup.BuiltinsOn)
	in.AddonsOff = firstOf(in.AddonsOff, setup.AddonsOff)
	in.McpOff = firstOf(in.McpOff, setup.McpOff)
	in.SkillsOff = firstOf(in.SkillsOff, setup.SkillsOff)
	return in
}

func firstOf(have, fallback []string) []string {
	if len(have) > 0 {
		return have
	}
	return fallback
}
