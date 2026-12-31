package api

import (
	"context"
	"errors"

	"it-platform/backend/internal/modules"

	"github.com/danielgtaylor/huma/v2"
)

type GPUOutput struct {
	Body struct {
		Supported bool    `json:"supported"`
		On        bool    `json:"on"`
		Active    bool    `json:"active"`   // running on the card now
		Changing  bool    `json:"changing"` // being set up
		State     string  `json:"state"`    // none, no_toolkit, ready
		Name      string  `json:"name"`
		MemoryGB  float64 `json:"memory_gb"`
	}
}

type SetGPUInput struct {
	SessionToken string `cookie:"itp_session"`
	ID           string `path:"id"`
	Body         struct {
		On bool `json:"on"`
	}
}

// registerModuleGPU lets the administrator give a module the graphics card.
func registerModuleGPU(api huma.API, s *Server) {
	huma.Register(api, huma.Operation{
		OperationID: "get-module-gpu",
		Method:      "GET",
		Path:        "/api/modules/{id}/gpu",
		Summary:     "Whether a module can use the graphics card, and what the server has",
	}, func(ctx context.Context, in *ModuleIDInput) (*GPUOutput, error) {
		if _, err := s.requireAuth(ctx, in.SessionToken); err != nil {
			return nil, err
		}
		st, err := s.Modules.GPUStatus(ctx, in.ID)
		if err != nil {
			return nil, internalError("look for a graphics card", err)
		}
		out := &GPUOutput{}
		out.Body.Supported, out.Body.On = st.Supported, st.On
		out.Body.Active, out.Body.Changing = st.Active, st.Changing
		out.Body.State, out.Body.Name, out.Body.MemoryGB = st.Card.State, st.Card.Name, st.Card.MemoryGB
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "set-module-gpu",
		Method:      "PUT",
		Path:        "/api/modules/{id}/gpu",
		Summary:     "Run a module on the graphics card, or stop doing so",
	}, func(ctx context.Context, in *SetGPUInput) (*ModuleActionOutput, error) {
		if _, err := s.requireAuth(ctx, in.SessionToken); err != nil {
			return nil, err
		}
		err := s.Modules.SetGPU(ctx, in.ID, in.Body.On)
		var refused *modules.GPUError
		switch {
		case errors.As(err, &refused) && refused.Invalid:
			return nil, huma.Error400BadRequest(refused.Message)
		case errors.As(err, &refused):
			return nil, huma.Error409Conflict(refused.Message)
		case err != nil:
			return nil, internalError("switch the graphics card", err)
		}
		out := &ModuleActionOutput{}
		out.Body.Success = true
		return out, nil
	})
}
