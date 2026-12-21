package remote

import (
	"context"
	"errors"

	"github.com/mudler/LocalAI/pkg/addons/contract"
)

// ChatSecrets returns the secrets the host holds for the chat of the call in
// ctx, as NAME=value entries for a command. The host answers for the live
// call only and never returns secrets to a call that is not from a chat.
//
// A refusal that means the chat cannot have secrets here (the owner has not
// granted chat.secrets to this add-on, or there is no live request, as for a
// background job) returns none: the command runs as it did before secrets
// existed, and a missing credential cannot leak. Any other failure is
// returned, so the call is refused rather than run without its credentials.
func (s *Store) ChatSecrets(ctx context.Context) ([]string, error) {
	id, err := operation(ctx)
	if err != nil {
		return nil, err
	}
	var out struct {
		Env []string `json:"env"`
	}
	if err := s.do(ctx, id, "chat.secrets", map[string]any{}, &out); err != nil {
		var refused *contract.HostError
		if errors.As(err, &refused) {
			switch refused.Code {
			case contract.HostUnknownOp, contract.HostNoLiveOperation, contract.HostScope:
				return nil, nil
			}
		}
		return nil, err
	}
	return out.Env, nil
}
