package service

import (
	"context"

	"bolobhai/internal/domain"
)

// DeterministicPlanner implements domain.ViewPlanner (section 16.6).
// Every money view must come from DeterministicPlanner.
type DeterministicPlanner struct{}

func NewDeterministicPlanner() *DeterministicPlanner {
	return &DeterministicPlanner{}
}

func (p *DeterministicPlanner) Name() string { return "deterministic" }

func (p *DeterministicPlanner) Plan(_ context.Context, sess *domain.VoiceSession, draft *domain.Document, home *domain.HomeSummary, extra map[string]interface{}) (domain.View, error) {
	if extra != nil {
		if viewType, ok := extra["force_view"].(string); ok && viewType != "" {
			return domain.View{V: 1, Type: viewType, Data: extra["view_data"]}, nil
		}
	}

	switch sess.State {
	case domain.StateIDLE:
		return domain.View{V: 1, Type: "home", Data: home}, nil

	case domain.StateAWAITCustomer, domain.StateCOLLECTINGItems, domain.StateAWAITSlot, domain.StateAWAITSaveConfirm:
		if (draft == nil || len(draft.Lines) == 0) && sess.PendingAction == nil {
			return domain.View{V: 1, Type: "none", Data: nil}, nil
		}
		return domain.View{
			V:    1,
			Type: "draft_invoice",
			Data: map[string]interface{}{
				"draft":          draft,
				"highlight_line": sess.HighlightLine,
				"emphasize_save": sess.State == domain.StateAWAITSaveConfirm,
				"pending_action": sess.PendingAction,
			},
		}, nil

	case domain.StateAWAITChoice:
		return domain.View{V: 1, Type: "choice_list", Data: extra["choice_data"]}, nil

	case domain.StateAWAITPayment, domain.StateAWAITRateConfirm:
		return domain.View{V: 1, Type: "amount_confirm", Data: extra["confirm_data"]}, nil

	case domain.StateAWAITMasterConfirm:
		return domain.View{V: 1, Type: "master_confirm", Data: extra["master_data"]}, nil

	case domain.StateAWAITDestructiveConf:
		return domain.View{V: 1, Type: "destructive_confirm", Data: extra["destructive_data"]}, nil

	default:
		return domain.View{V: 1, Type: "home", Data: home}, nil
	}
}
