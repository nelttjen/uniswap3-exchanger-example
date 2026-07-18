package pipeline

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"sync"

	"orchestrator/internal/clients"
	"orchestrator/internal/config"
	checkerpb "orchestrator/internal/proto/checker"
	signerpb "orchestrator/internal/proto/signer"
	submitterpb "orchestrator/internal/proto/submitter"
	orchrepo "orchestrator/internal/repo/gen/orchestrator"
	"orchestrator/pkg/tokenamount"
	"orchestrator/pkg/utils/postgres"

	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
)

// Pipeline drives an order through the trusted chain:
//
//	payment_found -> approval_pending -> approvals_collected
//	  -> swap_submitted -> swap_confirmed -> payout_submitted -> paid
//
// Every transition is an idempotent CAS in the DB, so Process may be called
// any number of times from any wake-up source (kafka event, reconcile tick,
// startup) - the order continues from wherever it currently is.
//
// Before broadcasting the swap it is simulated (eth_call via the submitter):
// a slippage revert (market moved below the quote we owe) sends the order to
// quote_changed for the user's re-confirmation; any other revert (missing
// allowance, insufficient balance, pool issues) goes to errored for an admin.
type Pipeline struct {
	logger     *zap.Logger
	db         *pgxpool.Pool
	repo       orchrepo.Querier
	clients    *clients.Set
	cfg        config.Config
	rpcClients map[string]*ethclient.Client // network -> rpc, to read the swap output
}

func New(logger *zap.Logger, db *pgxpool.Pool, repo orchrepo.Querier, cl *clients.Set, cfg config.Config, rpcClients map[string]*ethclient.Client) *Pipeline {
	return &Pipeline{
		logger:     logger,
		db:         db,
		repo:       repo,
		clients:    cl,
		cfg:        cfg,
		rpcClients: rpcClients,
	}
}

// Process advances one order as far as it can go right now. Transient errors
// leave the order in its current state - the reconcile loop retries later.
func (p *Pipeline) Process(ctx context.Context, orderID uuid.UUID) error {
	order, err := p.repo.GetOrderForProcessing(ctx, p.db, orderID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			p.logger.Warn("wake-up for unknown order, skipping", zap.String("orderID", orderID.String()))
			return nil
		}
		return fmt.Errorf("get order: %w", err)
	}

	switch order.Status {
	case orchrepo.OrderStatusPaymentFound:
		rows, err := p.repo.MarkApprovalPending(ctx, p.db, orderID)
		if err != nil {
			return fmt.Errorf("mark approval_pending: %w", err)
		}
		if rows == 0 {
			return nil // raced with another wake-up, that one drives on
		}
		collected, err := p.runChecks(ctx, order)
		if err != nil || !collected {
			return err
		}
		return p.runSwap(ctx, order)

	case orchrepo.OrderStatusApprovalPending:
		collected, err := p.runChecks(ctx, order)
		if err != nil || !collected {
			return err
		}
		return p.runSwap(ctx, order)

	case orchrepo.OrderStatusApprovalsCollected:
		return p.runSwap(ctx, order)

	case orchrepo.OrderStatusSwapSubmitted:
		return p.settleSwap(ctx, order)

	case orchrepo.OrderStatusSwapConfirmed:
		return p.runPayout(ctx, order)

	case orchrepo.OrderStatusPayoutSubmitted:
		return p.settlePayout(ctx, order)

	default:
		p.logger.Debug("order is not in a pipeline state, skipping",
			zap.String("orderID", orderID.String()), zap.String("status", string(order.Status)))
		return nil
	}
}

// runChecks scatter-gathers all active checkers; ALL must approve. Verdicts
// are journaled to the approvals tables - the signer stage re-reads them from
// there, so a crash between the stages loses nothing. Returns true when the
// order reached approvals_collected.
func (p *Pipeline) runChecks(ctx context.Context, order orchrepo.GetOrderForProcessingRow) (bool, error) {
	checkCtx, cancel := context.WithTimeout(ctx, p.cfg.Pipeline.CheckerTimeout)
	defer cancel()

	type verdict struct {
		name string
		resp *checkerpb.CheckResponse
		err  error
	}

	var wg sync.WaitGroup
	results := make(chan verdict, len(p.clients.Checkers))
	for name, client := range p.clients.Checkers {
		wg.Add(1)
		go func(name string, client checkerpb.CheckServiceClient) {
			defer wg.Done()
			resp, err := client.Check(checkCtx, &checkerpb.CheckRequest{OrderId: order.ID.String()})
			results <- verdict{name: name, resp: resp, err: err}
		}(name, client)
	}
	wg.Wait()
	close(results)

	rejectedBy := ""
	for v := range results {
		if v.err != nil {
			// transient: leave the order in approval_pending, reconcile retries
			return false, fmt.Errorf("checker %s failed: %w", v.name, v.err)
		}

		if err := p.journalApproval(ctx, order.ID, v.name, v.resp); err != nil {
			return false, err
		}

		if !v.resp.Approved {
			p.logger.Warn("order rejected by checker",
				zap.String("orderID", order.ID.String()),
				zap.String("checker", v.name),
				zap.Strings("reasons", v.resp.Reasons),
			)
			if rejectedBy == "" {
				rejectedBy = v.name
			}
		}
	}

	if rejectedBy != "" {
		return false, p.reject(ctx, order.ID, rejectedBy)
	}

	rows, err := p.repo.MarkApprovalsCollected(ctx, p.db, order.ID)
	if err != nil {
		return false, fmt.Errorf("mark approvals_collected: %w", err)
	}
	if rows > 0 {
		p.logger.Info("approvals collected", zap.String("orderID", order.ID.String()))
	}
	return true, nil
}

func (p *Pipeline) journalApproval(ctx context.Context, orderID uuid.UUID, checker string, resp *checkerpb.CheckResponse) error {
	switch checker {
	case "policy":
		return p.repo.InsertPolicyApproval(ctx, p.db, orchrepo.InsertPolicyApprovalParams{
			OrderID: orderID, IsApproved: resp.Approved, PayloadHash: resp.PayloadHash, Signature: resp.Signature,
		})
	case "risk":
		return p.repo.InsertRiskApproval(ctx, p.db, orchrepo.InsertRiskApprovalParams{
			OrderID: orderID, IsApproved: resp.Approved, PayloadHash: resp.PayloadHash, Signature: resp.Signature,
		})
	default:
		// future checkers need their own journal table; verdict still counts
		p.logger.Warn("no journal table for checker, approval not persisted", zap.String("checker", checker))
		return nil
	}
}

func (p *Pipeline) reject(ctx context.Context, orderID uuid.UUID, checker string) error {
	status := orchrepo.OrderStatusErrored
	switch checker {
	case "policy":
		status = orchrepo.OrderStatusPolicyRejected
	case "risk":
		status = orchrepo.OrderStatusRiskRejected
	}
	if _, err := p.repo.MarkRejected(ctx, p.db, orchrepo.MarkRejectedParams{
		Status:  status,
		OrderID: orderID,
	}); err != nil {
		return fmt.Errorf("mark rejected: %w", err)
	}
	return nil
}

// runSwap executes prepare -> sign -> SIMULATE -> submit for the uniswap swap
// (swap_amount = amount_in - commissions, amountOutMinimum = quote_amount: the
// swap must yield at least what we owe the user). A failed simulation means
// the market no longer honors the quote - the order goes to quote_changed for
// the user's re-confirmation, no gas burned.
// NOTE(learning scope): ERC-20 swap input assumes the router allowance was
// granted from the wallet upfront; the primary flow (native in) needs none.
func (p *Pipeline) runSwap(ctx context.Context, order orchrepo.GetOrderForProcessingRow) error {
	network := string(order.Network)
	wallet, err := p.walletFor(order)
	if err != nil {
		return err
	}

	approvals, err := p.loadApprovals(ctx, order.ID)
	if err != nil {
		return err
	}

	// swap input: what the user paid for minus our commissions (all in token_in)
	amountIn, err := tokenamount.NewTokenAmountFromString(
		postgres.NumericToString(order.AmountIn), int(order.TokenInDecimals))
	if err != nil {
		return fmt.Errorf("parse amount_in: %w", err)
	}
	swapAmount := amountIn.DeepCopy()
	for _, commission := range []string{
		postgres.NumericToString(order.CommissionAmountPercent),
		postgres.NumericToString(order.CommissionAmountFixed),
	} {
		if commission == "" {
			continue
		}
		if err := swapAmount.SubRaw(commission); err != nil {
			return fmt.Errorf("subtract commission: %w", err)
		}
	}
	if swapAmount.Raw().Sign() <= 0 {
		p.logger.Error("swap amount is not positive after commissions", zap.String("orderID", order.ID.String()))
		_, mErr := p.repo.MarkErrored(ctx, p.db, order.ID)
		return mErr
	}

	// the swap must produce at least the amount we owe the user, minus the
	// slippage the user accepted at order creation. quote_amount was computed
	// on the post-commission swap input, so the commission is already baked in
	// - the tolerance here is the on-top market-movement allowance.
	quoteAmount, err := tokenamount.NewTokenAmountFromString(
		postgres.NumericToString(order.QuoteAmount), int(order.TokenOutDecimals))
	if err != nil {
		return fmt.Errorf("parse quote_amount: %w", err)
	}
	amountOutMin := applyTolerance(quoteAmount, postgres.NumericToString(order.SlippageTolerance))

	prep, err := p.clients.Submitter.Prepare(ctx, &submitterpb.PrepareRequest{
		Network:     network,
		FromAddress: wallet.Address,
		Token:       order.TokenInAddress,
		Kind:        "swap",
		WalletType:  wallet.Type,
		SafeAddress: wallet.Address,
	})
	if err != nil {
		return fmt.Errorf("submitter prepare: %w", err)
	}

	signReq := &signerpb.SignRequest{
		Payload:   p.buildPayload(order),
		Approvals: approvals,
		Tx: &signerpb.TxParams{
			Kind:                 "swap",
			Network:              network,
			FromAddress:          wallet.Address,
			Token:                order.TokenInAddress,
			AmountRaw:            swapAmount.Raw().String(),
			Nonce:                prep.Nonce,
			ChainId:              prep.ChainId,
			GasLimit:             prep.GasLimit,
			MaxFeePerGas:         prep.MaxFeePerGas,
			MaxPriorityFeePerGas: prep.MaxPriorityFeePerGas,
			SwapTokenOut:         order.TokenOutAddress,
			SwapAmountOutMin:     amountOutMin.String(),
			SwapFeeTier:          order.FeeTier,
		},
	}

	plan, err := p.sign(ctx, wallet, signReq)
	if err != nil {
		return err
	}

	// dry-run before spending gas (eoa only: a safe execTransaction is built by
	// the submitter, not simulable here). Only a slippage revert means the quote
	// is no longer executable (-> quote_changed); any other revert (STF = router
	// can't pull the input token; pool issues) -> errored for an admin.
	if !plan.isSafe {
		sim, err := p.clients.Submitter.Simulate(ctx, &submitterpb.SimulateRequest{
			Network:  network,
			SignedTx: plan.signedTx,
		})
		if err != nil {
			return fmt.Errorf("simulate swap: %w", err)
		}
		if !sim.Ok {
			if isSlippageRevert(sim.RevertReason) {
				p.logger.Warn("swap simulation reverted on slippage, quote changed",
					zap.String("orderID", order.ID.String()), zap.String("reason", sim.RevertReason))
				if _, err := p.repo.MarkQuoteChanged(ctx, p.db, order.ID); err != nil {
					return fmt.Errorf("mark quote_changed: %w", err)
				}
				return nil
			}
			p.logger.Error("swap simulation reverted, manual intervention needed",
				zap.String("orderID", order.ID.String()), zap.String("reason", sim.RevertReason))
			if _, err := p.repo.MarkErrored(ctx, p.db, order.ID); err != nil {
				return fmt.Errorf("mark errored: %w", err)
			}
			return nil
		}
	}

	sub, err := p.clients.Submitter.Submit(ctx,
		submitRequest(plan, wallet, order.ID.String()+"-swap-v1", order.ID.String(), "swap", network))
	if err != nil {
		return fmt.Errorf("submitter submit swap: %w", err)
	}

	if _, err := p.repo.MarkSwapSubmitted(ctx, p.db, order.ID); err != nil {
		return fmt.Errorf("mark swap_submitted: %w", err)
	}

	p.logger.Info("swap submitted",
		zap.String("orderID", order.ID.String()),
		zap.String("txHash", sub.TxHash),
		zap.String("amountIn", swapAmount.String()),
		zap.String("minOut", quoteAmount.String()),
	)
	return nil
}

// settleSwap drives swap_submitted -> swap_confirmed by the submissions WAL
// and immediately continues into the payout.
func (p *Pipeline) settleSwap(ctx context.Context, order orchrepo.GetOrderForProcessingRow) error {
	sub, err := p.repo.GetLatestSubmission(ctx, p.db, orchrepo.GetLatestSubmissionParams{
		OrderID: order.ID,
		Kind:    orchrepo.SubmissionKindSwap,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			p.logger.Error("swap_submitted order has no submission", zap.String("orderID", order.ID.String()))
			_, mErr := p.repo.MarkErrored(ctx, p.db, order.ID)
			return mErr
		}
		return fmt.Errorf("get swap submission: %w", err)
	}

	switch sub.Status {
	case orchrepo.SubmissionStatusConfirmed:
		if err := p.recordExecutedAmounts(ctx, order, sub.TxHash); err != nil {
			return err
		}
		rows, err := p.repo.MarkSwapConfirmed(ctx, p.db, order.ID)
		if err != nil {
			return fmt.Errorf("mark swap_confirmed: %w", err)
		}
		if rows > 0 {
			p.logger.Info("swap confirmed", zap.String("orderID", order.ID.String()), zap.String("txHash", sub.TxHash))
		}
		// re-read to pick up the executed amount for the payout
		fresh, err := p.repo.GetOrderForProcessing(ctx, p.db, order.ID)
		if err != nil {
			return fmt.Errorf("re-read order after swap: %w", err)
		}
		return p.runPayout(ctx, fresh)
	case orchrepo.SubmissionStatusFailed:
		p.logger.Error("swap failed on-chain, manual intervention needed",
			zap.String("orderID", order.ID.String()), zap.String("txHash", sub.TxHash))
		if _, err := p.repo.MarkErrored(ctx, p.db, order.ID); err != nil {
			return fmt.Errorf("mark errored: %w", err)
		}
	default:
		// still in flight: the submitter's watcher hasn't settled it yet
	}
	return nil
}

// recordExecutedAmounts reads the actual swap output from the tx receipt and
// stores both numbers: executed_actual (raw, uncapped - surplus is ours) and
// executed = min(actual, quote) - what the user sees and is paid. Idempotent:
// re-running on the same confirmed swap writes the same values.
func (p *Pipeline) recordExecutedAmounts(ctx context.Context, order orchrepo.GetOrderForProcessingRow, swapTxHash string) error {
	wallet, err := p.walletFor(order)
	if err != nil {
		return err
	}

	actualRaw, err := p.swapOutput(ctx, order, swapTxHash, wallet.Address)
	if err != nil {
		return err
	}
	decimals := int(order.TokenOutDecimals)
	actual := tokenamount.NewTokenAmountFromRaw(actualRaw, decimals)

	quote, err := tokenamount.NewTokenAmountFromString(
		postgres.NumericToString(order.QuoteAmount), decimals)
	if err != nil {
		return fmt.Errorf("parse quote_amount: %w", err)
	}

	// user gets min(actual, quote): surplus above the owed quote stays with us,
	// a shortfall within tolerance is passed through
	executed := actual
	if actualRaw.Cmp(quote.Raw()) > 0 {
		executed = quote
	}

	actualNum, err := actual.ToNumeric()
	if err != nil {
		return fmt.Errorf("convert executed_actual: %w", err)
	}
	executedNum, err := executed.ToNumeric()
	if err != nil {
		return fmt.Errorf("convert executed: %w", err)
	}

	if err := p.repo.SetExecutedAmounts(ctx, p.db, orchrepo.SetExecutedAmountsParams{
		ExecutedActual: actualNum,
		Executed:       executedNum,
		OrderID:        order.ID,
	}); err != nil {
		return fmt.Errorf("set executed amounts: %w", err)
	}

	p.logger.Info("swap executed amounts recorded",
		zap.String("orderID", order.ID.String()),
		zap.String("actual", actual.String()),
		zap.String("paidToUser", executed.String()),
	)
	return nil
}

// runPayout executes prepare -> sign -> submit for the user's payout and moves
// the order to payout_submitted. The payout amount is executed_quote_amount
// (what the swap actually yielded, capped at what we owe) - falls back to
// quote_amount if the executed amount was not recorded. Idempotency end to end:
// the nonce comes from the submitter's WAL-aware Prepare, the idempotency key
// is stable per order, and Submit re-broadcasts the same blob on retries.
func (p *Pipeline) runPayout(ctx context.Context, order orchrepo.GetOrderForProcessingRow) error {
	network := string(order.Network)
	wallet, err := p.walletFor(order)
	if err != nil {
		return err
	}

	// re-read the journaled approvals: this stage must survive a restart
	approvals, err := p.loadApprovals(ctx, order.ID)
	if err != nil {
		return err
	}

	// pay what the swap actually yielded (capped at what we owe); fall back to
	// quote_amount if executed was not recorded (e.g. swap predates this field)
	payoutStr := postgres.NumericToString(order.ExecutedQuoteAmount)
	if payoutStr == "" || payoutStr == "0" {
		payoutStr = postgres.NumericToString(order.QuoteAmount)
	}
	payoutAmount, err := tokenamount.NewTokenAmountFromString(payoutStr, int(order.TokenOutDecimals))
	if err != nil {
		return fmt.Errorf("parse payout amount: %w", err)
	}

	prep, err := p.clients.Submitter.Prepare(ctx, &submitterpb.PrepareRequest{
		Network:     network,
		FromAddress: wallet.Address,
		Token:       order.TokenOutAddress,
		Kind:        "payout",
		WalletType:  wallet.Type,
		SafeAddress: wallet.Address,
	})
	if err != nil {
		return fmt.Errorf("submitter prepare: %w", err)
	}

	signReq := &signerpb.SignRequest{
		Payload:   p.buildPayload(order),
		Approvals: approvals,
		Tx: &signerpb.TxParams{
			Kind:                 "payout",
			Network:              network,
			FromAddress:          wallet.Address,
			ToAddress:            order.ClientAddress,
			Token:                order.TokenOutAddress,
			AmountRaw:            payoutAmount.Raw().String(),
			Nonce:                prep.Nonce,
			ChainId:              prep.ChainId,
			GasLimit:             prep.GasLimit,
			MaxFeePerGas:         prep.MaxFeePerGas,
			MaxPriorityFeePerGas: prep.MaxPriorityFeePerGas,
		},
	}

	plan, err := p.sign(ctx, wallet, signReq)
	if err != nil {
		return err
	}

	sub, err := p.clients.Submitter.Submit(ctx,
		submitRequest(plan, wallet, order.ID.String()+"-payout-v1", order.ID.String(), "payout", network))
	if err != nil {
		return fmt.Errorf("submitter submit: %w", err)
	}

	if _, err := p.repo.MarkPayoutSubmitted(ctx, p.db, order.ID); err != nil {
		return fmt.Errorf("mark payout_submitted: %w", err)
	}

	p.logger.Info("payout submitted",
		zap.String("orderID", order.ID.String()),
		zap.String("txHash", sub.TxHash),
		zap.String("walletType", wallet.Type),
	)
	return nil
}

// signWithThreshold asks the wallet's signers until enough signatures are
// collected. EOA needs exactly one valid signed tx - the first success wins;
// the loop shape is ready for the future Safe threshold collection.
// isSlippageRevert tells a genuine price-moved-below-minimum revert (the swap
// is no longer executable at the quote) from an operational failure. Uniswap
// SwapRouter02 reverts exactInputSingle with "Too little received" when
// amountOut < amountOutMinimum; everything else (STF, pool errors) is not slippage.
func isSlippageRevert(reason string) bool {
	r := strings.ToLower(reason)
	return strings.Contains(r, "too little received") ||
		strings.Contains(r, "too much requested")
}

// walletFor picks the company wallet by the order's network and requested
// wallet type (eoa|safe), defaulting to eoa.
func (p *Pipeline) walletFor(order orchrepo.GetOrderForProcessingRow) (config.Wallet, error) {
	network := string(order.Network)
	walletType := string(order.PaymentWalletType)
	if walletType == "" {
		walletType = "eoa"
	}
	byType, ok := p.cfg.Wallets[network]
	if !ok {
		return config.Wallet{}, fmt.Errorf("no wallets configured for network %s", network)
	}
	wallet, ok := byType[walletType]
	if !ok {
		return config.Wallet{}, fmt.Errorf("no %s wallet configured for network %s", walletType, network)
	}
	if wallet.Type == "" {
		wallet.Type = walletType
	}
	return wallet, nil
}

// applyTolerance returns amount * (100 - tolerancePercent) / 100 in raw units:
// the swap's amountOutMinimum, i.e. how much less than the quote the user
// accepts due to market movement. Policy already capped tolerance at 5%.
func applyTolerance(amount *tokenamount.TokenAmount, tolerancePercent string) *big.Int {
	tol, err := decimal.NewFromString(tolerancePercent)
	if err != nil || tol.IsNegative() {
		tol = decimal.Zero
	}
	hundred := decimal.NewFromInt(100)
	return decimal.NewFromBigInt(amount.Raw(), 0).
		Mul(hundred.Sub(tol)).
		Div(hundred).
		BigInt()
}

// buildPayload mirrors the canonical approval payload (pkg/approval.Order):
// the signer re-derives the hash from exactly these fields.
func (p *Pipeline) buildPayload(order orchrepo.GetOrderForProcessingRow) *signerpb.OrderPayload {
	return &signerpb.OrderPayload{
		OrderId:        order.ID.String(),
		UserId:         order.UserID.String(),
		Network:        string(order.Network),
		TokenIn:        order.TokenInAddress,
		TokenOut:       order.TokenOutAddress,
		AmountIn:       postgres.NumericToString(order.AmountIn),
		QuoteAmount:    postgres.NumericToString(order.QuoteAmount),
		PaymentAmount:  postgres.NumericToString(order.PaymentAmount),
		PayerAddress:   order.ClientAddress,
		PaymentAddress: order.PaymentAddress,
		PaymentTxHash:  order.PaymentTxHash,
	}
}

func (p *Pipeline) loadApprovals(ctx context.Context, orderID uuid.UUID) ([]*signerpb.Approval, error) {
	policy, err := p.repo.GetLatestPolicyApproval(ctx, p.db, orderID)
	if err != nil {
		return nil, fmt.Errorf("load policy approval: %w", err)
	}
	risk, err := p.repo.GetLatestRiskApproval(ctx, p.db, orderID)
	if err != nil {
		return nil, fmt.Errorf("load risk approval: %w", err)
	}

	return []*signerpb.Approval{
		{Service: "policy", Approved: policy.IsApproved, PayloadHash: policy.PayloadHash, Signature: policy.Signature},
		{Service: "risk", Approved: risk.IsApproved, PayloadHash: risk.PayloadHash, Signature: risk.Signature},
	}, nil
}

// settlePayout drives payout_submitted -> paid/errored by the submissions WAL,
// which the submitter's watcher reconciles with the chain.
func (p *Pipeline) settlePayout(ctx context.Context, order orchrepo.GetOrderForProcessingRow) error {
	sub, err := p.repo.GetLatestSubmission(ctx, p.db, orchrepo.GetLatestSubmissionParams{
		OrderID: order.ID,
		Kind:    orchrepo.SubmissionKindPayout,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// payout_submitted without a WAL row should not happen: manual path
			p.logger.Error("payout_submitted order has no submission", zap.String("orderID", order.ID.String()))
			_, mErr := p.repo.MarkErrored(ctx, p.db, order.ID)
			return mErr
		}
		return fmt.Errorf("get payout submission: %w", err)
	}

	switch sub.Status {
	case orchrepo.SubmissionStatusConfirmed:
		if rows, err := p.repo.MarkPaid(ctx, p.db, order.ID); err != nil {
			return fmt.Errorf("mark paid: %w", err)
		} else if rows > 0 {
			p.logger.Info("order paid", zap.String("orderID", order.ID.String()), zap.String("txHash", sub.TxHash))
		}
	case orchrepo.SubmissionStatusFailed:
		p.logger.Error("payout failed on-chain, manual intervention needed",
			zap.String("orderID", order.ID.String()), zap.String("txHash", sub.TxHash))
		if _, err := p.repo.MarkErrored(ctx, p.db, order.ID); err != nil {
			return fmt.Errorf("mark errored: %w", err)
		}
	default:
		// still submitting/submitted: the watcher hasn't settled it yet
	}
	return nil
}
