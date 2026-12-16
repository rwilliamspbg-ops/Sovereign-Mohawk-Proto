package token

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const currentSchemaVersion = 2

// int64 bounds for balance and total-supply arithmetic. They are local
// constants rather than math.MaxInt64/math.MinInt64 so the checked helpers
// below stay correct regardless of the platform int size.
const (
	maxInt64 = int64(1<<63 - 1)
	minInt64 = -maxInt64 - 1
)

// errLedgerOverflow is wrapped by every rejected balance/supply update so
// callers can test errors.Is for the overflow/underflow condition itself
// instead of string-matching a message.
var errLedgerOverflow = errors.New("token ledger: int64 overflow")

// errSelfTransfer is returned when a transfer would move funds from and to the
// same account. The ledger rejects such transfers instead of applying them, so
// a self-transfer can never silently change a balance (and therefore mint
// value) while totalSupply stays flat.
var errSelfTransfer = errors.New("token ledger: self-transfer")

// checkedAddInt64 returns a+b and whether the result is representable as an
// int64. It is pure so the boundary can be unit-tested without a ledger.
func checkedAddInt64(a, b int64) (int64, bool) {
	if b > 0 && a > maxInt64-b {
		return 0, false
	}
	if b < 0 && a < minInt64-b {
		return 0, false
	}
	return a + b, true
}

// checkedSubInt64 returns a-b and whether the result is representable as an
// int64. It is pure so the boundary can be unit-tested without a ledger.
func checkedSubInt64(a, b int64) (int64, bool) {
	if b > 0 && a < minInt64+b {
		return 0, false
	}
	if b < 0 && a > maxInt64+b {
		return 0, false
	}
	return a - b, true
}

// TxType enumerates supported utility coin operations.
type TxType string

const (
	TxMint     TxType = "mint"
	TxTransfer TxType = "transfer"
	TxBurn     TxType = "burn"
	TxMigrate  TxType = "migrate"
)

// Tx records a utility coin ledger event.
type Tx struct {
	Type        TxType    `json:"type"`
	From        string    `json:"from,omitempty"`
	To          string    `json:"to,omitempty"`
	Amount      float64   `json:"amount"`
	AmountUnits int64     `json:"amount_units,omitempty"`
	Memo        string    `json:"memo,omitempty"`
	Timestamp   time.Time `json:"timestamp"`
}

// Asset defines the precision and supply constraints for a utility asset.
type Asset struct {
	Symbol         string `json:"symbol"`
	Decimals       uint8  `json:"decimals"`
	MaxSupplyUnits int64  `json:"max_supply_units,omitempty"`
}

// Ledger is a concurrency-safe in-memory utility coin ledger.
type Ledger struct {
	schemaVersion       int
	asset               Asset
	minter              string
	pqcMigration        bool
	migrationETA        time.Time
	migrationEpoch      time.Time
	requireCryptoEpoch  bool
	lockLegacyTransfers bool
	mu                  sync.RWMutex
	balances            map[string]int64
	txns                []Tx
	totalSupply         int64
	statePath           string
	auditPath           string
	auditPrev           string
	idempotency         map[string]Tx
	nonces              map[string]uint64
	migrations          map[string]string

	// commitHook and stateWriteHook are test seams only. Production leaves
	// both nil, so the durable commit path below behaves exactly as coded
	// without them. commitHook(stage) observes the durable commit at
	// "after-audit" (audit fsynced, state not yet renamed) and
	// "after-commit" (state renamed and memory swapped); returning
	// errSimulatedCrash simulates a process death at that point so tests can
	// reload from disk and exercise recovery. stateWriteHook(stage, tmp, final)
	// observes the state replacement immediately before the rename.
	commitHook     func(stage string) error
	stateWriteHook func(stage, tmpPath, finalPath string) error
}

// errSimulatedCrash is returned only by the commitHook test seam to stand in
// for a process death between two durable steps. It is never produced in
// production and must not be treated as a settlement failure by callers.
var errSimulatedCrash = errors.New("token ledger: simulated crash")

// errStateRenameDone wraps a failure that happened after the state file was
// atomically renamed into place: the new state is the live on-disk state and
// the audit already contains the transaction, so the settlement is committed
// even though the directory fsync reported an error.
var errStateRenameDone = errors.New("token ledger: state renamed, directory fsync failed")

type persistentState struct {
	SchemaVersion    int                `json:"schema_version"`
	Symbol           string             `json:"symbol,omitempty"`
	Asset            Asset              `json:"asset,omitempty"`
	Minter           string             `json:"minter"`
	Balances         map[string]float64 `json:"balances,omitempty"`
	BalancesUnits    map[string]int64   `json:"balances_units,omitempty"`
	Txns             []Tx               `json:"txns"`
	TotalSupply      float64            `json:"total_supply,omitempty"`
	TotalSupplyUnits int64              `json:"total_supply_units,omitempty"`
	AuditPrev        string             `json:"audit_prev,omitempty"`
	Nonces           map[string]uint64  `json:"nonces,omitempty"`
	// Idempotency is the durable settlement index: idempotency key -> the
	// transaction that key committed. It is persisted (unlike the in-memory
	// Ledger.idempotency map) so a retry after a full restart/reload cannot
	// replay a transfer or mint that already committed.
	Idempotency         map[string]Tx     `json:"idempotency,omitempty"`
	PQCMigration        bool              `json:"pqc_migration"`
	MigrationETA        time.Time         `json:"migration_eta,omitempty"`
	MigrationEpoch      time.Time         `json:"migration_epoch,omitempty"`
	RequireCryptoEpoch  bool              `json:"require_crypto_epoch,omitempty"`
	LockLegacyTransfers bool              `json:"lock_legacy_transfers,omitempty"`
	AddressMap          map[string]string `json:"address_map,omitempty"`
}

type auditRecord struct {
	Hash        string  `json:"hash"`
	PrevHash    string  `json:"prev_hash,omitempty"`
	Type        TxType  `json:"type"`
	From        string  `json:"from,omitempty"`
	To          string  `json:"to,omitempty"`
	Amount      float64 `json:"amount"`
	AmountUnits int64   `json:"amount_units,omitempty"`
	Memo        string  `json:"memo,omitempty"`
	Timestamp   string  `json:"timestamp"`
}

// NewLedger creates a new utility coin ledger.
func NewLedger(symbol string, minter string) *Ledger {
	if strings.TrimSpace(minter) == "" {
		minter = "protocol"
	}
	return &Ledger{
		schemaVersion: currentSchemaVersion,
		asset:         defaultAsset(symbol),
		minter:        strings.TrimSpace(minter),
		pqcMigration:  false,
		balances:      map[string]int64{},
		txns:          make([]Tx, 0, 64),
		idempotency:   map[string]Tx{},
		nonces:        map[string]uint64{},
		migrations:    map[string]string{},
	}
}

// NewPersistentLedger creates a ledger backed by a state file and append-only audit log.
func NewPersistentLedger(symbol string, minter string, statePath string, auditPath string) (*Ledger, error) {
	ledger := NewLedger(symbol, minter)
	ledger.statePath = strings.TrimSpace(statePath)
	ledger.auditPath = strings.TrimSpace(auditPath)
	if ledger.statePath == "" {
		return ledger, nil
	}
	if err := ledger.loadState(); err != nil {
		return nil, err
	}
	return ledger, nil
}

// Symbol returns the utility coin ticker.
func (l *Ledger) Symbol() string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.asset.Symbol
}

// Asset returns the configured utility asset metadata.
func (l *Ledger) Asset() Asset {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.asset
}

// Minter returns the authorized minter identity.
func (l *Ledger) Minter() string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.minter
}

// EnablePQCMigration toggles the dual-signature migration period and optional ETA.
func (l *Ledger) EnablePQCMigration(enabled bool, eta time.Time) {
	l.ConfigurePQCMigration(enabled, eta, false)
}

// ConfigurePQCMigration toggles migration period controls and optional legacy transfer lock.
func (l *Ledger) ConfigurePQCMigration(enabled bool, eta time.Time, lockLegacyTransfers bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pqcMigration = enabled
	l.lockLegacyTransfers = lockLegacyTransfers
	if eta.IsZero() {
		l.migrationETA = time.Time{}
	} else {
		l.migrationETA = eta.UTC()
	}
}

// ConfigurePQCMigrationEpoch sets migration epoch controls used for cutover enforcement.
func (l *Ledger) ConfigurePQCMigrationEpoch(epoch time.Time, requireCryptoAfterEpoch bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if epoch.IsZero() {
		l.migrationEpoch = time.Time{}
	} else {
		l.migrationEpoch = epoch.UTC()
	}
	l.requireCryptoEpoch = requireCryptoAfterEpoch
}

// PQCMigrationStatus returns migration controls and migration count.
func (l *Ledger) PQCMigrationStatus() map[string]any {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return map[string]any{
		"enabled":               l.pqcMigration,
		"migration_eta":         l.migrationETA,
		"migration_epoch":       l.migrationEpoch,
		"epoch_active":          !l.migrationEpoch.IsZero() && !time.Now().UTC().Before(l.migrationEpoch),
		"require_crypto_epoch":  l.requireCryptoEpoch,
		"lock_legacy_transfers": l.lockLegacyTransfers,
		"mapped":                len(l.migrations),
	}
}

// Mint mints utility coins to the target account.
func (l *Ledger) Mint(actor string, to string, amount float64, memo string) (Tx, error) {
	return l.MintWithControls(actor, to, amount, memo, "", 0)
}

// MintWithControls mints coins with optional idempotency and nonce replay controls.
func (l *Ledger) MintWithControls(actor string, to string, amount float64, memo string, idempotencyKey string, nonce uint64) (Tx, error) {
	actor = strings.TrimSpace(actor)
	to = strings.TrimSpace(to)
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	l.mu.Lock()
	defer l.mu.Unlock()
	amountUnits, err := l.amountToUnitsLocked(amount)
	if err != nil {
		return Tx{}, err
	}
	if actor == "" {
		actor = l.minter
	}
	if actor != l.minter {
		return Tx{}, fmt.Errorf("actor %q is not authorized minter", actor)
	}
	if to == "" {
		return Tx{}, fmt.Errorf("to account is required")
	}
	if idempotencyKey != "" {
		if existing, ok := l.idempotency[idempotencyKey]; ok {
			return existing, nil
		}
	}
	if nonce > 0 {
		last := l.nonces[actor]
		if nonce <= last {
			return Tx{}, fmt.Errorf("replay detected for actor %q: nonce %d <= %d", actor, nonce, last)
		}
	}
	if l.asset.MaxSupplyUnits > 0 {
		remaining, ok := checkedSubInt64(l.asset.MaxSupplyUnits, l.totalSupply)
		if !ok || amountUnits > remaining {
			return Tx{}, fmt.Errorf("mint exceeds max supply for %s", l.asset.Symbol)
		}
	}
	// Compute both updates before mutating either one so a rejection cannot
	// leave the balance or supply half-applied. The pending maps/slices are
	// copies; the durable commit swaps them in only after the state rename
	// succeeds, so a failed commit leaves the in-memory ledger untouched.
	newBalance, ok := checkedAddInt64(l.balances[to], amountUnits)
	if !ok {
		return Tx{}, fmt.Errorf("mint to %q would overflow the int64 balance: %w", to, errLedgerOverflow)
	}
	newSupply, ok := checkedAddInt64(l.totalSupply, amountUnits)
	if !ok {
		return Tx{}, fmt.Errorf("mint would overflow the int64 total supply for %s: %w", l.asset.Symbol, errLedgerOverflow)
	}
	tx := Tx{
		Type:        TxMint,
		To:          to,
		Amount:      l.unitsToAmount(amountUnits),
		AmountUnits: amountUnits,
		Memo:        memo,
		Timestamp:   time.Now().UTC(),
	}
	newBalances := cloneInt64Map(l.balances)
	newBalances[to] = newBalance
	newNonces := cloneUint64Map(l.nonces)
	if nonce > 0 {
		newNonces[actor] = nonce
	}
	newIdempotency := cloneTxMap(l.idempotency)
	if idempotencyKey != "" {
		newIdempotency[idempotencyKey] = tx
	}
	if err := l.commitSettlementLocked(tx, newBalances, appendTxCopy(l.txns, tx), newIdempotency, newNonces, l.migrations, newSupply); err != nil {
		return Tx{}, err
	}
	return tx, nil
}

// Transfer moves utility coins between accounts.
func (l *Ledger) Transfer(from string, to string, amount float64, memo string) (Tx, error) {
	return l.TransferWithControls(from, to, amount, TransferOptions{Memo: memo})
}

// MigrateWithDualSignature moves funds from a legacy account to an ML-DSA account.
func (l *Ledger) MigrateWithDualSignature(legacyAccount string, pqcAccount string, amount float64, memo string, legacySigned bool, pqcSigned bool) (Tx, error) {
	return l.MigrateWithDualSignatureControls(legacyAccount, pqcAccount, amount, memo, legacySigned, pqcSigned, "", 0)
}

// MigrateWithDualSignatureCryptographic moves funds with cryptographic dual-signature verification.
func (l *Ledger) MigrateWithDualSignatureCryptographic(legacyAccount string, pqcAccount string, amount float64, memo string, signatures MigrationSignatureBundle, idempotencyKey string, nonce uint64) (Tx, error) {
	legacyAccount = strings.TrimSpace(legacyAccount)
	pqcAccount = strings.TrimSpace(pqcAccount)
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if legacyAccount == "" || pqcAccount == "" {
		return Tx{}, fmt.Errorf("legacy and pqc accounts are required")
	}
	// Convert and verify under the write lock: the digest binds the asset
	// symbol, so the amount and the symbol must be the ones the balances belong
	// to. Reading l.asset before the lock and installing a new asset in between
	// would sign one asset and apply the result to another.
	l.mu.Lock()
	defer l.mu.Unlock()
	amountUnits, err := l.amountToUnitsLocked(amount)
	if err != nil {
		return Tx{}, err
	}
	digest, err := MigrationSigningDigest(l.asset.Symbol, legacyAccount, pqcAccount, amountUnits, memo, idempotencyKey, nonce)
	if err != nil {
		return Tx{}, err
	}
	if err := verifyMigrationSignatureBundle(digest, signatures); err != nil {
		return Tx{}, err
	}
	return l.migrateWithDualSignatureUnitsLocked(legacyAccount, pqcAccount, amountUnits, memo, idempotencyKey, nonce, true)
}

// MigrateWithDualSignatureControls moves funds from a legacy account to a PQC account with replay/idempotency controls.
func (l *Ledger) MigrateWithDualSignatureControls(legacyAccount string, pqcAccount string, amount float64, memo string, legacySigned bool, pqcSigned bool, idempotencyKey string, nonce uint64) (Tx, error) {
	legacyAccount = strings.TrimSpace(legacyAccount)
	pqcAccount = strings.TrimSpace(pqcAccount)
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if legacyAccount == "" || pqcAccount == "" {
		return Tx{}, fmt.Errorf("legacy and pqc accounts are required")
	}
	if !legacySigned || !pqcSigned {
		return Tx{}, fmt.Errorf("dual-signature authorization required for migration")
	}
	return l.migrateWithDualSignatureAmount(legacyAccount, pqcAccount, amount, memo, idempotencyKey, nonce, false)
}

// migrateWithDualSignatureAmount is the amount-taking entry point: it converts
// amount under the write lock and then runs the locked migration, so the units
// are derived from the same asset the balances belong to. Callers must not
// convert before acquiring the lock; a concurrent Restore can swap the asset.
func (l *Ledger) migrateWithDualSignatureAmount(legacyAccount string, pqcAccount string, amount float64, memo string, idempotencyKey string, nonce uint64, cryptographic bool) (Tx, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	amountUnits, err := l.amountToUnitsLocked(amount)
	if err != nil {
		return Tx{}, err
	}
	return l.migrateWithDualSignatureUnitsLocked(legacyAccount, pqcAccount, amountUnits, memo, idempotencyKey, nonce, cryptographic)
}

// migrateWithDualSignatureUnits keeps the amountUnits entry point: it takes the
// write lock and delegates to the locked implementation.
func (l *Ledger) migrateWithDualSignatureUnits(legacyAccount string, pqcAccount string, amountUnits int64, memo string, idempotencyKey string, nonce uint64, cryptographic bool) (Tx, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.migrateWithDualSignatureUnitsLocked(legacyAccount, pqcAccount, amountUnits, memo, idempotencyKey, nonce, cryptographic)
}

// migrateWithDualSignatureUnitsLocked performs a migration with an
// already-converted amount; the caller must hold l.mu in write mode.
func (l *Ledger) migrateWithDualSignatureUnitsLocked(legacyAccount string, pqcAccount string, amountUnits int64, memo string, idempotencyKey string, nonce uint64, cryptographic bool) (Tx, error) {
	if idempotencyKey != "" {
		if existing, ok := l.idempotency[idempotencyKey]; ok {
			return existing, nil
		}
	}
	if nonce > 0 {
		last := l.nonces[legacyAccount]
		if nonce <= last {
			return Tx{}, fmt.Errorf("replay detected for legacy account %q: nonce %d <= %d", legacyAccount, nonce, last)
		}
	}
	if !l.pqcMigration {
		return Tx{}, fmt.Errorf("pqc migration period is not enabled")
	}
	if l.requireCryptoEpoch && !cryptographic {
		if !l.migrationEpoch.IsZero() && !time.Now().UTC().Before(l.migrationEpoch) {
			return Tx{}, fmt.Errorf("post-epoch migration requires cryptographic dual signatures")
		}
	}
	if legacyAccount == pqcAccount {
		return Tx{}, fmt.Errorf("legacy and pqc accounts must differ")
	}
	if mapped, exists := l.migrations[legacyAccount]; exists && mapped != pqcAccount {
		return Tx{}, fmt.Errorf("legacy account %q already mapped to %q", legacyAccount, mapped)
	}
	newLegacyBalance, ok := checkedSubInt64(l.balances[legacyAccount], amountUnits)
	if !ok {
		return Tx{}, fmt.Errorf("migration from %q would underflow the int64 balance: %w", legacyAccount, errLedgerOverflow)
	}
	if newLegacyBalance < 0 {
		return Tx{}, fmt.Errorf("insufficient balance in %q", legacyAccount)
	}
	newPqcBalance, ok := checkedAddInt64(l.balances[pqcAccount], amountUnits)
	if !ok {
		return Tx{}, fmt.Errorf("migration to %q would overflow the int64 balance: %w", pqcAccount, errLedgerOverflow)
	}
	tx := Tx{
		Type:        TxMigrate,
		From:        legacyAccount,
		To:          pqcAccount,
		Amount:      l.unitsToAmount(amountUnits),
		AmountUnits: amountUnits,
		Memo:        memo,
		Timestamp:   time.Now().UTC(),
	}
	newBalances := cloneInt64Map(l.balances)
	newBalances[legacyAccount] = newLegacyBalance
	newBalances[pqcAccount] = newPqcBalance
	newMigrations := cloneStringMap(l.migrations)
	newMigrations[legacyAccount] = pqcAccount
	newNonces := cloneUint64Map(l.nonces)
	if nonce > 0 {
		newNonces[legacyAccount] = nonce
	}
	newIdempotency := cloneTxMap(l.idempotency)
	if idempotencyKey != "" {
		newIdempotency[idempotencyKey] = tx
	}
	if err := l.commitSettlementLocked(tx, newBalances, appendTxCopy(l.txns, tx), newIdempotency, newNonces, newMigrations, l.totalSupply); err != nil {
		return Tx{}, err
	}
	return tx, nil
}

// Burn removes utility coins from an account.
func (l *Ledger) Burn(from string, amount float64, memo string) (Tx, error) {
	return l.BurnWithControls(from, amount, memo, "", 0)
}

// TransferOptions holds optional parameters and controls for coin transfers.
type TransferOptions struct {
	Memo           string
	IdempotencyKey string
	Nonce          uint64
}

// TransferWithControls transfers coins with optional idempotency and nonce replay controls.
func (l *Ledger) TransferWithControls(from string, to string, amount float64, opts TransferOptions) (Tx, error) {
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	idempotencyKey := strings.TrimSpace(opts.IdempotencyKey)

	l.mu.Lock()
	defer l.mu.Unlock()
	amountUnits, err := l.amountToUnitsLocked(amount)
	if err != nil {
		return Tx{}, err
	}
	if from == "" || to == "" {
		return Tx{}, fmt.Errorf("from and to accounts are required")
	}
	if from == to {
		return Tx{}, fmt.Errorf("self-transfer from %q to %q is not allowed: %w", from, to, errSelfTransfer)
	}
	if idempotencyKey != "" {
		if existing, ok := l.idempotency[idempotencyKey]; ok {
			return existing, nil
		}
	}
	if opts.Nonce > 0 {
		last := l.nonces[from]
		if opts.Nonce <= last {
			return Tx{}, fmt.Errorf("replay detected for account %q: nonce %d <= %d", from, opts.Nonce, last)
		}
	}
	if l.lockLegacyTransfers {
		if mapped, ok := l.migrations[from]; ok && mapped != "" {
			return Tx{}, fmt.Errorf("legacy account %q is migration-locked; transfer from %q", from, mapped)
		}
	}
	newFromBalance, ok := checkedSubInt64(l.balances[from], amountUnits)
	if !ok {
		return Tx{}, fmt.Errorf("transfer from %q would underflow the int64 balance: %w", from, errLedgerOverflow)
	}
	if newFromBalance < 0 {
		return Tx{}, fmt.Errorf("insufficient balance in %q", from)
	}
	newToBalance, ok := checkedAddInt64(l.balances[to], amountUnits)
	if !ok {
		return Tx{}, fmt.Errorf("transfer to %q would overflow the int64 balance: %w", to, errLedgerOverflow)
	}
	tx := Tx{
		Type:        TxTransfer,
		From:        from,
		To:          to,
		Amount:      l.unitsToAmount(amountUnits),
		AmountUnits: amountUnits,
		Memo:        opts.Memo,
		Timestamp:   time.Now().UTC(),
	}
	newBalances := cloneInt64Map(l.balances)
	newBalances[from] = newFromBalance
	newBalances[to] = newToBalance
	newNonces := cloneUint64Map(l.nonces)
	if opts.Nonce > 0 {
		newNonces[from] = opts.Nonce
	}
	newIdempotency := cloneTxMap(l.idempotency)
	if idempotencyKey != "" {
		newIdempotency[idempotencyKey] = tx
	}
	if err := l.commitSettlementLocked(tx, newBalances, appendTxCopy(l.txns, tx), newIdempotency, newNonces, l.migrations, l.totalSupply); err != nil {
		return Tx{}, err
	}
	return tx, nil
}

// BurnWithControls burns coins with optional idempotency and nonce replay controls.
func (l *Ledger) BurnWithControls(from string, amount float64, memo string, idempotencyKey string, nonce uint64) (Tx, error) {
	from = strings.TrimSpace(from)
	idempotencyKey = strings.TrimSpace(idempotencyKey)

	l.mu.Lock()
	defer l.mu.Unlock()
	amountUnits, err := l.amountToUnitsLocked(amount)
	if err != nil {
		return Tx{}, err
	}
	if from == "" {
		return Tx{}, fmt.Errorf("from account is required")
	}
	if idempotencyKey != "" {
		if existing, ok := l.idempotency[idempotencyKey]; ok {
			return existing, nil
		}
	}
	if nonce > 0 {
		last := l.nonces[from]
		if nonce <= last {
			return Tx{}, fmt.Errorf("replay detected for account %q: nonce %d <= %d", from, nonce, last)
		}
	}
	if l.lockLegacyTransfers {
		if mapped, ok := l.migrations[from]; ok && mapped != "" {
			return Tx{}, fmt.Errorf("legacy account %q is migration-locked; burn from %q", from, mapped)
		}
	}
	newFromBalance, ok := checkedSubInt64(l.balances[from], amountUnits)
	if !ok {
		return Tx{}, fmt.Errorf("burn from %q would underflow the int64 balance: %w", from, errLedgerOverflow)
	}
	if newFromBalance < 0 {
		return Tx{}, fmt.Errorf("insufficient balance in %q", from)
	}
	newSupply, ok := checkedSubInt64(l.totalSupply, amountUnits)
	if !ok {
		return Tx{}, fmt.Errorf("burn would underflow the int64 total supply for %s: %w", l.asset.Symbol, errLedgerOverflow)
	}
	if newSupply < 0 {
		return Tx{}, fmt.Errorf("burn would make total supply negative for %s (underflow): %w", l.asset.Symbol, errLedgerOverflow)
	}
	tx := Tx{
		Type:        TxBurn,
		From:        from,
		Amount:      l.unitsToAmount(amountUnits),
		AmountUnits: amountUnits,
		Memo:        memo,
		Timestamp:   time.Now().UTC(),
	}
	newBalances := cloneInt64Map(l.balances)
	newBalances[from] = newFromBalance
	newNonces := cloneUint64Map(l.nonces)
	if nonce > 0 {
		newNonces[from] = nonce
	}
	newIdempotency := cloneTxMap(l.idempotency)
	if idempotencyKey != "" {
		newIdempotency[idempotencyKey] = tx
	}
	if err := l.commitSettlementLocked(tx, newBalances, appendTxCopy(l.txns, tx), newIdempotency, newNonces, l.migrations, newSupply); err != nil {
		return Tx{}, err
	}
	return tx, nil
}

// Balance returns account utility coin balance.
func (l *Ledger) Balance(account string) float64 {
	account = strings.TrimSpace(account)
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.unitsToAmount(l.balances[account])
}

// BalanceUnits returns the raw base-unit balance for an account.
func (l *Ledger) BalanceUnits(account string) int64 {
	account = strings.TrimSpace(account)
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.balances[account]
}

// Snapshot returns ledger metadata and balances copy.
func (l *Ledger) Snapshot() map[string]any {
	l.mu.RLock()
	defer l.mu.RUnlock()
	balances := make(map[string]float64, len(l.balances))
	balancesUnits := make(map[string]int64, len(l.balances))
	for account, amountUnits := range l.balances {
		balances[account] = l.unitsToAmount(amountUnits)
		balancesUnits[account] = amountUnits
	}
	return map[string]any{
		"schema_version":     l.schemaVersion,
		"symbol":             l.asset.Symbol,
		"asset":              l.asset,
		"decimals":           l.asset.Decimals,
		"unit_scale":         unitScale(l.asset.Decimals),
		"minter":             l.minter,
		"total_supply":       l.unitsToAmount(l.totalSupply),
		"total_supply_units": l.totalSupply,
		"balances":           balances,
		"balances_units":     balancesUnits,
		"tx_count":           len(l.txns),
		"audit_prev":         l.auditPrev,
	}
}

// SetAssetPolicy updates the ledger asset policy.
func (l *Ledger) SetAssetPolicy(asset Asset) error {
	normalized := normalizeAsset(asset)
	if normalized.Symbol == "" {
		return fmt.Errorf("asset symbol is required")
	}
	if normalized.MaxSupplyUnits < 0 {
		// A negative cap is not a cap: the write paths treat a non-positive cap
		// as unbounded, so installing one would silently remove the ceiling.
		// Reject it so the policy can only be unset (zero) or explicitly capped.
		return fmt.Errorf("asset max supply must be zero for unbounded or a positive value for a cap, got %d", normalized.MaxSupplyUnits)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.totalSupply > 0 && !strings.EqualFold(normalized.Symbol, l.asset.Symbol) {
		return fmt.Errorf("cannot change asset symbol with non-zero supply")
	}
	if normalized.MaxSupplyUnits > 0 && normalized.MaxSupplyUnits < l.totalSupply {
		return fmt.Errorf("max supply below current total supply")
	}
	if strings.TrimSpace(l.statePath) == "" {
		l.asset = normalized
		return nil
	}
	// Serialize the pending policy with the current balances/supply and replace
	// the state file atomically; only then is the in-memory asset switched, so
	// a failed write leaves both the file and memory on the old policy.
	state := l.buildStateWithLocked(normalized, l.balances, l.txns, l.idempotency, l.nonces, l.migrations, l.totalSupply, l.auditPrev)
	if err := l.writeStateAtomicLocked(state, nil); err != nil {
		if errors.Is(err, errStateRenameDone) {
			l.asset = normalized
		}
		return err
	}
	l.asset = normalized
	return nil
}

// AmountToUnits converts a decimal amount into integer base units.
func (l *Ledger) AmountToUnits(amount float64) (int64, error) {
	l.mu.RLock()
	asset := l.asset
	l.mu.RUnlock()
	return amountToUnitsForAsset(amount, asset)
}

// UnitsToAmount converts integer base units into a decimal amount.
func (l *Ledger) UnitsToAmount(amountUnits int64) float64 {
	l.mu.RLock()
	asset := l.asset
	l.mu.RUnlock()
	return unitsToAmountForAsset(amountUnits, asset)
}

// Backup copies the current state file to the provided path.
func (l *Ledger) Backup(backupPath string) error {
	l.mu.RLock()
	if strings.TrimSpace(l.statePath) == "" {
		l.mu.RUnlock()
		return fmt.Errorf("backup unavailable: persistent state is not configured")
	}
	state := l.buildStateLocked()
	l.mu.RUnlock()
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal backup state: %w", err)
	}
	if err := writeFileAtomic(backupPath, data, 0o600, nil); err != nil {
		return fmt.Errorf("write backup: %w", err)
	}
	return nil
}

// Restore replaces ledger state with a backup file and persists it. The
// backup is validated and normalized before anything is written; the new state
// is then replaced atomically and the audit log is rebuilt from it before the
// in-memory ledger is swapped, so a failed restore leaves the live ledger
// untouched and a restored state always has a matching audit chain.
func (l *Ledger) Restore(backupPath string) error {
	data, err := os.ReadFile(backupPath)
	if err != nil {
		return fmt.Errorf("read backup: %w", err)
	}
	var state persistentState
	if err := json.Unmarshal(data, &state); err != nil {
		return fmt.Errorf("parse backup state: %w", err)
	}
	// Snapshot the minter under the read lock: installStateLocked replaces it
	// under the write lock, so reading it here without one would race with a
	// concurrent Restore.
	l.mu.RLock()
	minter := l.minter
	l.mu.RUnlock()
	normalized, err := normalizePersistentState(state, minter)
	if err != nil {
		return fmt.Errorf("restore state: %w", err)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.minter != minter {
		// A concurrent Restore replaced the minter while this backup was being
		// parsed and normalized; redo it against the current minter so the
		// empty-Minter fallback cannot bind the restored state to a stale
		// identity.
		normalized, err = normalizePersistentState(state, l.minter)
		if err != nil {
			return fmt.Errorf("restore state: %w", err)
		}
	}
	previous := l.buildStateLocked()
	if err := l.writeStateAtomicLocked(normalized, nil); err != nil {
		return fmt.Errorf("write restored state: %w", err)
	}
	if err := l.reconcileAuditLocked(normalized); err != nil {
		// Roll the state and audit back to the pre-restore snapshot so a failed
		// restore cannot leave the ledger pointing at state the audit rejects.
		rollbackState := l.writeStateAtomicLocked(previous, nil)
		rollbackAudit := l.reconcileAuditLocked(previous)
		return fmt.Errorf("reconcile restored audit: %w (rollback: state=%v audit=%v)", err, rollbackState, rollbackAudit)
	}
	l.installStateLocked(normalized)
	return nil
}

func (l *Ledger) loadState() error {
	if strings.TrimSpace(l.statePath) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(l.statePath), 0o755); err != nil {
		return fmt.Errorf("ensure state dir: %w", err)
	}
	if strings.TrimSpace(l.auditPath) != "" {
		if err := os.MkdirAll(filepath.Dir(l.auditPath), 0o755); err != nil {
			return fmt.Errorf("ensure audit dir: %w", err)
		}
	}
	raw, err := os.ReadFile(l.statePath)
	if err != nil {
		if os.IsNotExist(err) {
			if strings.TrimSpace(l.auditPath) != "" {
				read, err := readAuditRecords(l.auditPath)
				if err != nil {
					return fmt.Errorf("read audit log while state is missing: %w", err)
				}
				if len(read.records) > 0 {
					return fmt.Errorf("state file %s is missing but audit log %s contains %d records; refusing to start an empty ledger over a non-empty audit", l.statePath, l.auditPath, len(read.records))
				}
			}
			return l.saveStateLocked()
		}
		return fmt.Errorf("read state: %w", err)
	}
	var state persistentState
	if err := json.Unmarshal(raw, &state); err != nil {
		return fmt.Errorf("parse state: %w", err)
	}
	needsMigration := state.SchemaVersion != currentSchemaVersion || state.BalancesUnits == nil || (state.TotalSupplyUnits == 0 && state.TotalSupply > 0) || strings.TrimSpace(state.Asset.Symbol) == ""
	normalized, err := normalizePersistentState(state, l.minter)
	if err != nil {
		return fmt.Errorf("load state: %w", err)
	}
	// The audit is derived from the committed state; repair it before serving
	// traffic so a crash between the audit append and the state rename cannot
	// leave a checkpoint the audit does not contain (or an uncommitted tail).
	if err := l.reconcileAuditLocked(normalized); err != nil {
		return fmt.Errorf("reconcile audit: %w", err)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.installStateLocked(normalized)
	if needsMigration {
		return l.saveStateLocked()
	}
	return nil
}

// normalizePersistentState validates and normalizes a state document without
// touching the ledger. It resolves float balances to integer units, normalizes
// the asset/schema/minter, fills nil maps, fixes transaction amount/unit
// consistency, and enforces the ledger invariants (non-negative balances, an
// exact sum equal to total supply, and the max-supply policy). It returns a
// value the caller can install or persist; a non-nil error means the state is
// rejected and nothing was mutated. Pure: it reads its arguments and does not
// touch a ledger or any lock.
func normalizePersistentState(state persistentState, fallbackMinter string) (persistentState, error) {
	if state.SchemaVersion <= 0 {
		state.SchemaVersion = 1
	}
	asset := normalizeAsset(state.Asset)
	if asset.Symbol == "" {
		asset = defaultAsset(state.Symbol)
	}
	minter := fallbackMinter
	if strings.TrimSpace(state.Minter) != "" {
		minter = strings.TrimSpace(state.Minter)
	}
	balances, totalSupply, err := resolveStateUnits(state, asset)
	if err != nil {
		return persistentState{}, err
	}
	if err := validateLedgerState(asset, balances, totalSupply); err != nil {
		return persistentState{}, err
	}
	txns := make([]Tx, len(state.Txns))
	copy(txns, state.Txns)
	for index := range txns {
		if txns[index].AmountUnits == 0 && txns[index].Amount > 0 {
			if units, err := amountToUnitsForAsset(txns[index].Amount, asset); err == nil {
				txns[index].AmountUnits = units
			}
		}
		txns[index].Amount = unitsToAmountForAsset(txns[index].AmountUnits, asset)
	}
	if state.Nonces == nil {
		state.Nonces = map[string]uint64{}
	}
	if state.AddressMap == nil {
		state.AddressMap = map[string]string{}
	}
	state.SchemaVersion = currentSchemaVersion
	state.Asset = asset
	state.Symbol = asset.Symbol
	state.Minter = minter
	state.BalancesUnits = balances
	state.TotalSupplyUnits = totalSupply
	state.Balances = amountBalancesForUnits(balances, asset)
	state.Idempotency = cloneIdempotencyLocked(state.Idempotency)
	state.Txns = txns
	return state, nil
}

// installStateLocked replaces the ledger's in-memory state with an already
// normalized state. The caller must hold l.mu in write mode. The durable
// settlement index is restored unchanged: a reload must not forget keys whose
// transactions already committed. cloneIdempotencyLocked never returns nil, so
// a state file without the key (written by older builds) still leaves a usable
// empty index.
func (l *Ledger) installStateLocked(state persistentState) {
	l.schemaVersion = state.SchemaVersion
	l.asset = state.Asset
	l.minter = state.Minter
	l.balances = state.BalancesUnits
	l.txns = state.Txns
	l.totalSupply = state.TotalSupplyUnits
	l.auditPrev = strings.TrimSpace(state.AuditPrev)
	l.pqcMigration = state.PQCMigration
	l.migrationETA = state.MigrationETA.UTC()
	l.migrationEpoch = state.MigrationEpoch.UTC()
	l.requireCryptoEpoch = state.RequireCryptoEpoch
	l.lockLegacyTransfers = state.LockLegacyTransfers
	l.nonces = state.Nonces
	l.migrations = state.AddressMap
	l.idempotency = cloneIdempotencyLocked(state.Idempotency)
}

// resolveStateUnits converts a persisted state's balance and total-supply
// fields into integer units, applying the same legacy-format migration as
// applyStateLocked: a missing balances_units map is derived from the float
// balances, and a missing total_supply_units from the float total supply.
// It returns an error instead of silently dropping an account when a value
// cannot be represented in integer units, because dropping balance entries
// would break conservation. Pure: it reads its arguments and does not touch a
// ledger or any lock.
func resolveStateUnits(state persistentState, asset Asset) (map[string]int64, int64, error) {
	balances := state.BalancesUnits
	if balances == nil {
		balances = make(map[string]int64, len(state.Balances))
		for account, amount := range state.Balances {
			if amount == 0 {
				// A zero balance is representable as zero units even when the
				// asset has more decimals than the amount has digits.
				balances[account] = 0
				continue
			}
			amountUnits, err := amountToUnitsForAsset(amount, asset)
			if err != nil {
				return nil, 0, fmt.Errorf("balance for account %q cannot be represented in %s units: %w", account, asset.Symbol, err)
			}
			balances[account] = amountUnits
		}
	}
	totalSupply := state.TotalSupplyUnits
	if totalSupply == 0 && state.TotalSupply > 0 {
		amountUnits, err := amountToUnitsForAsset(state.TotalSupply, asset)
		if err != nil {
			return nil, 0, fmt.Errorf("total supply %v cannot be represented in %s units: %w", state.TotalSupply, asset.Symbol, err)
		}
		totalSupply = amountUnits
	}
	return balances, totalSupply, nil
}

// validateLedgerState checks the invariants a loaded ledger must satisfy: every
// balance is non-negative, the balances sum exactly to totalSupply with checked
// arithmetic (so a wrapped total cannot slip through), the asset's max-supply
// policy is not negative (a negative cap would silently disable the cap), and
// the asset's max-supply policy is not already exceeded. Pure: it does not
// modify the ledger. The caller holds the write lock and applies the result
// only after a nil return.
func validateLedgerState(asset Asset, balances map[string]int64, totalSupply int64) error {
	var sum int64
	for account, amount := range balances {
		if amount < 0 {
			return fmt.Errorf("state violates ledger invariants: balance for account %q is negative (%d)", account, amount)
		}
		if amount > maxInt64-sum {
			return fmt.Errorf("state violates ledger invariants: balance for account %q overflows the int64 total when summed (balance %d, running total %d)", account, amount, sum)
		}
		sum += amount
	}
	if sum != totalSupply {
		return fmt.Errorf("state violates ledger invariants: sum of balances is %d but total_supply is %d", sum, totalSupply)
	}
	if asset.MaxSupplyUnits < 0 {
		return fmt.Errorf("state violates ledger invariants: negative max supply %d for %s (max supply must be zero for unbounded or a positive value for a cap)", asset.MaxSupplyUnits, asset.Symbol)
	}
	if asset.MaxSupplyUnits > 0 && totalSupply > asset.MaxSupplyUnits {
		return fmt.Errorf("state violates ledger invariants: total supply %d exceeds max supply %d for %s", totalSupply, asset.MaxSupplyUnits, asset.Symbol)
	}
	return nil
}

func (l *Ledger) saveStateLocked() error {
	if strings.TrimSpace(l.statePath) == "" {
		return nil
	}
	return l.writeStateAtomicLocked(l.buildStateLocked(), nil)
}

// writeStateAtomicLocked marshals state and replaces the state file atomically
// (temp + fsync + rename + directory fsync). hook is a test seam and is nil in
// production.
func (l *Ledger) writeStateAtomicLocked(state persistentState, hook func(stage, tmpPath, finalPath string) error) error {
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}
	if err := writeFileAtomic(l.statePath, raw, 0o600, hook); err != nil {
		if errors.Is(err, errStateRenameDone) {
			return err
		}
		return fmt.Errorf("write state: %w", err)
	}
	return nil
}

// cloneIdempotencyLocked returns a defensive copy of the in-memory
// idempotency index. The caller must hold l.mu (read or write).
//
// The result is never nil: callers assign into l.idempotency, so a nil map
// would panic on the first new settlement. State files written before the
// index was persisted carry no "idempotency" key and load as nil.
func cloneIdempotencyLocked(src map[string]Tx) map[string]Tx {
	dst := make(map[string]Tx, len(src))
	for key, tx := range src {
		dst[key] = tx
	}
	return dst
}

// cloneInt64Map returns a copy of src with capacity for one more key.
func cloneInt64Map(src map[string]int64) map[string]int64 {
	dst := make(map[string]int64, len(src)+1)
	for account, amount := range src {
		dst[account] = amount
	}
	return dst
}

func cloneTxMap(src map[string]Tx) map[string]Tx {
	dst := make(map[string]Tx, len(src)+1)
	for key, tx := range src {
		dst[key] = tx
	}
	return dst
}

func cloneUint64Map(src map[string]uint64) map[string]uint64 {
	dst := make(map[string]uint64, len(src)+1)
	for account, nonce := range src {
		dst[account] = nonce
	}
	return dst
}

func cloneStringMap(src map[string]string) map[string]string {
	dst := make(map[string]string, len(src)+1)
	for account, target := range src {
		dst[account] = target
	}
	return dst
}

// appendTxCopy returns a copy of txns with tx appended, so a failed commit
// cannot mutate the ledger's existing transaction slice.
func appendTxCopy(txns []Tx, tx Tx) []Tx {
	dst := make([]Tx, len(txns)+1)
	copy(dst, txns)
	dst[len(txns)] = tx
	return dst
}

// commitSettlementLocked durably commits one settlement and swaps the pending
// in-memory view into place only after the state rename succeeds. The audit
// append is fsynced before the state rename; the rename is the commit point.
// If the rename fails, the audit tail written for this settlement is truncated
// and the in-memory state is left exactly as it was. A process death between
// the audit fsync and the rename leaves an uncommitted audit tail that the next
// load reconciles away from the committed state.
func (l *Ledger) commitSettlementLocked(tx Tx, balances map[string]int64, txns []Tx, idempotency map[string]Tx, nonces map[string]uint64, migrations map[string]string, totalSupply int64) error {
	if strings.TrimSpace(l.statePath) == "" {
		// No durable state: the ledger is in-memory only, so there is nothing
		// to crash and no audit/state pair to keep consistent.
		l.commitMemoryLocked(balances, txns, idempotency, nonces, migrations, totalSupply, l.auditPrev)
		return nil
	}
	auditSize := int64(0)
	if strings.TrimSpace(l.auditPath) != "" {
		if info, err := os.Stat(l.auditPath); err == nil {
			auditSize = info.Size()
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("stat audit log: %w", err)
		}
	}
	newAuditPrev, err := l.appendAuditLocked(tx)
	if err != nil {
		return err
	}
	if l.commitHook != nil {
		if err := l.commitHook("after-audit"); err != nil {
			if errors.Is(err, errSimulatedCrash) {
				// Test seam: the process is considered dead here. Leave the
				// audit tail and the prior state on disk; the next load
				// reconciles the audit to the committed state.
				return err
			}
			if rbErr := l.truncateAuditLocked(auditSize); rbErr != nil {
				return fmt.Errorf("commit settlement: %v (audit rollback failed: %v)", err, rbErr)
			}
			return err
		}
	}
	state := l.buildStateWithLocked(l.asset, balances, txns, idempotency, nonces, migrations, totalSupply, newAuditPrev)
	if err := l.writeStateAtomicLocked(state, l.stateWriteHook); err != nil {
		if errors.Is(err, errStateRenameDone) {
			// The rename already replaced the state file; the new state and the
			// audit agree. Commit memory and surface the durability warning; a
			// retry returns the original tx through the idempotency key.
			l.commitMemoryLocked(balances, txns, idempotency, nonces, migrations, totalSupply, newAuditPrev)
			return err
		}
		if rbErr := l.truncateAuditLocked(auditSize); rbErr != nil {
			return fmt.Errorf("commit settlement: %v (audit rollback failed: %v)", err, rbErr)
		}
		return err
	}
	l.commitMemoryLocked(balances, txns, idempotency, nonces, migrations, totalSupply, newAuditPrev)
	if l.commitHook != nil {
		if err := l.commitHook("after-commit"); err != nil {
			// The state and audit are committed and memory matches them; a
			// retry returns the original tx through the idempotency key.
			return err
		}
	}
	return nil
}

func (l *Ledger) commitMemoryLocked(balances map[string]int64, txns []Tx, idempotency map[string]Tx, nonces map[string]uint64, migrations map[string]string, totalSupply int64, auditPrev string) {
	l.balances = balances
	l.txns = txns
	l.idempotency = idempotency
	l.nonces = nonces
	l.migrations = migrations
	l.totalSupply = totalSupply
	l.auditPrev = auditPrev
}

// buildStateLocked snapshots the ledger into the persistent state document.
// It is the single serialization point for the state file and backups so a
// field the state reader depends on cannot be omitted from one writer only. The
// caller must hold l.mu (Lock for saveStateLocked, RLock for Backup).
func (l *Ledger) buildStateLocked() persistentState {
	return l.buildStateWithLocked(l.asset, l.balances, l.txns, l.idempotency, l.nonces, l.migrations, l.totalSupply, l.auditPrev)
}

// buildStateWithLocked snapshots the supplied (possibly pending) state into
// the persistent state document. It is the single serialization point for the
// state file and backups. The caller must hold l.mu and must not mutate the
// supplied maps/slices afterwards; the commit path passes copies that are
// swapped into the ledger only after the state rename succeeds.
func (l *Ledger) buildStateWithLocked(asset Asset, balances map[string]int64, txns []Tx, idempotency map[string]Tx, nonces map[string]uint64, migrations map[string]string, totalSupply int64, auditPrev string) persistentState {
	return persistentState{
		SchemaVersion:       currentSchemaVersion,
		Symbol:              asset.Symbol,
		Asset:               asset,
		Minter:              l.minter,
		Balances:            amountBalancesForUnits(balances, asset),
		BalancesUnits:       cloneInt64Map(balances),
		Txns:                txns,
		TotalSupply:         unitsToAmountForUnits(totalSupply, asset),
		TotalSupplyUnits:    totalSupply,
		AuditPrev:           auditPrev,
		Nonces:              nonces,
		Idempotency:         cloneTxMap(idempotency),
		PQCMigration:        l.pqcMigration,
		MigrationETA:        l.migrationETA,
		MigrationEpoch:      l.migrationEpoch,
		RequireCryptoEpoch:  l.requireCryptoEpoch,
		LockLegacyTransfers: l.lockLegacyTransfers,
		AddressMap:          migrations,
	}
}

func amountBalancesForUnits(balances map[string]int64, asset Asset) map[string]float64 {
	out := make(map[string]float64, len(balances))
	for account, units := range balances {
		out[account] = unitsToAmountForUnits(units, asset)
	}
	return out
}

func unitsToAmountForUnits(units int64, asset Asset) float64 {
	return float64(units) / float64(unitScale(asset.Decimals))
}

// amountToUnits converts amount using a snapshot of the ledger's current
// asset taken under the read lock, so it is safe to call concurrently with
// Restore. The snapshot is not pinned to whatever the caller reads later under
// the write lock: code that applies the units to balances must use
// amountToUnitsLocked while holding the write lock (all commit paths do).
func (l *Ledger) amountToUnits(amount float64) (int64, error) {
	l.mu.RLock()
	asset := l.asset
	l.mu.RUnlock()
	return amountToUnitsForAsset(amount, asset)
}

// amountToUnitsLocked converts amount with the ledger's current asset. The
// caller must hold l.mu in write mode. Conversion and balance checks must
// observe one asset: Restore swaps l.asset under the same write lock, so a
// units conversion taken before the lock can be paired with balances installed
// by a concurrent Restore (different decimals would move the wrong number of
// base units, and the asset fields would be read without synchronization).
func (l *Ledger) amountToUnitsLocked(amount float64) (int64, error) {
	return amountToUnitsForAsset(amount, l.asset)
}

func (l *Ledger) unitsToAmount(amountUnits int64) float64 {
	return unitsToAmountForAsset(amountUnits, l.asset)
}

// unitsToAmountLocked converts base units to an amount with the ledger's
// current asset; the caller must hold l.mu in write mode.
func (l *Ledger) unitsToAmountLocked(amountUnits int64) float64 {
	return unitsToAmountForAsset(amountUnits, l.asset)
}

// auditRecordFor builds the hash-chained audit record for tx and returns the
// record and the new chain head. The hash covers the previous head and the
// canonical JSON of the tx, matching the on-chain audit format.
func auditRecordFor(prev string, tx Tx) (auditRecord, string, error) {
	canonical, err := json.Marshal(tx)
	if err != nil {
		return auditRecord{}, "", fmt.Errorf("marshal tx for audit: %w", err)
	}
	sum := sha256.Sum256(append([]byte(prev), canonical...))
	hash := hex.EncodeToString(sum[:])
	rec := auditRecord{
		Hash:        hash,
		PrevHash:    prev,
		Type:        tx.Type,
		From:        tx.From,
		To:          tx.To,
		Amount:      tx.Amount,
		AmountUnits: tx.AmountUnits,
		Memo:        tx.Memo,
		Timestamp:   tx.Timestamp.UTC().Format(time.RFC3339Nano),
	}
	return rec, hash, nil
}

// appendAuditLocked appends tx to the audit log, fsyncs it, and returns the new
// chain head. It does not update l.auditPrev: the commit path assigns the head
// only after the state rename succeeds, so an audit append that is not
// followed by a committed state remains recoverable as an uncommitted tail.
func (l *Ledger) appendAuditLocked(tx Tx) (string, error) {
	if strings.TrimSpace(l.auditPath) == "" {
		return l.auditPrev, nil
	}
	rec, hash, err := auditRecordFor(l.auditPrev, tx)
	if err != nil {
		return "", err
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return "", fmt.Errorf("marshal audit record: %w", err)
	}
	f, err := os.OpenFile(l.auditPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return "", fmt.Errorf("open audit log: %w", err)
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		f.Close()
		return "", fmt.Errorf("append audit log: %w", err)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return "", fmt.Errorf("sync audit log: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("close audit log: %w", err)
	}
	return hash, nil
}

type auditRead struct {
	records []auditRecord
	end     int64 // byte offset just past the last newline-terminated record
	partial bool  // trailing fragment without a newline
}

// readAuditRecords parses the audit log line by line. It returns the valid
// records and the byte offset just past the last newline-terminated record. A
// trailing fragment without a newline (possible if a process died mid-write)
// is reported as partial and left for the caller to truncate; a malformed
// record before the tail is a hard error.
func readAuditRecords(path string) (auditRead, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return auditRead{}, nil
		}
		return auditRead{}, fmt.Errorf("read audit log: %w", err)
	}
	var out auditRead
	for len(data) > 0 {
		nl := bytes.IndexByte(data, '\n')
		if nl < 0 {
			out.partial = true
			break
		}
		var rec auditRecord
		if err := json.Unmarshal(data[:nl], &rec); err != nil {
			return auditRead{}, fmt.Errorf("parse audit record at offset %d: %w", out.end, err)
		}
		out.records = append(out.records, rec)
		out.end += int64(nl + 1)
		data = data[nl+1:]
	}
	return out, nil
}

// rebuildAuditRecords recomputes the hash-chained audit records for txns from
// an empty chain head. It is the canonical audit derivation used to repair a
// log that diverged from the committed state.
func rebuildAuditRecords(txns []Tx) ([]auditRecord, error) {
	records := make([]auditRecord, 0, len(txns))
	prev := ""
	for _, tx := range txns {
		rec, hash, err := auditRecordFor(prev, tx)
		if err != nil {
			return nil, err
		}
		records = append(records, rec)
		prev = hash
	}
	return records, nil
}

func auditRecordsEqual(a, b []auditRecord) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func auditRecordsArePrefix(prefix, full []auditRecord) bool {
	if len(prefix) > len(full) {
		return false
	}
	for i := range prefix {
		if prefix[i] != full[i] {
			return false
		}
	}
	return true
}

func writeAuditRecordsAtomic(path string, records []auditRecord) error {
	var buf bytes.Buffer
	for _, rec := range records {
		line, err := json.Marshal(rec)
		if err != nil {
			return fmt.Errorf("marshal audit record: %w", err)
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	if err := writeFileAtomic(path, buf.Bytes(), 0o600, nil); err != nil {
		return fmt.Errorf("rewrite audit log: %w", err)
	}
	return nil
}

// truncateAuditLocked shortens the audit log to size and fsyncs it.
func (l *Ledger) truncateAuditLocked(size int64) error {
	if strings.TrimSpace(l.auditPath) == "" {
		return nil
	}
	f, err := os.OpenFile(l.auditPath, os.O_RDWR, 0o600)
	if err != nil {
		if os.IsNotExist(err) && size == 0 {
			return nil
		}
		return fmt.Errorf("open audit log: %w", err)
	}
	defer f.Close()
	if err := f.Truncate(size); err != nil {
		return fmt.Errorf("truncate audit log: %w", err)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("sync audit log after truncate: %w", err)
	}
	return nil
}

// reconcileAuditLocked makes the append-only audit log match the committed
// state. The state is authoritative: rebuilt from its txns it must hash to the
// state's audit checkpoint. If the log is a strict prefix, the missing tail is
// appended (the state committed a tx whose audit append did not land); if it
// has extra or divergent records, they are uncommitted or foreign and the log
// is rewritten from the state, which drops a crash tail or a rolled-back
// history. A matching log is left untouched.
func (l *Ledger) reconcileAuditLocked(state persistentState) error {
	if strings.TrimSpace(l.auditPath) == "" {
		return nil
	}
	rebuilt, err := rebuildAuditRecords(state.Txns)
	if err != nil {
		return fmt.Errorf("rebuild audit from state: %w", err)
	}
	if len(rebuilt) == 0 {
		if strings.TrimSpace(state.AuditPrev) != "" {
			return fmt.Errorf("state declares audit checkpoint %s but has no transactions", state.AuditPrev)
		}
	} else if strings.TrimSpace(state.AuditPrev) != "" && rebuilt[len(rebuilt)-1].Hash != state.AuditPrev {
		return fmt.Errorf("state audit checkpoint %s does not match the hash of its %d transactions (last %s)", state.AuditPrev, len(rebuilt), rebuilt[len(rebuilt)-1].Hash)
	}
	// A legacy state with transactions but no audit checkpoint has no
	// verifiable head; the state is authoritative, so the chain is rebuilt
	// from its transactions rather than rejected.
	read, err := readAuditRecords(l.auditPath)
	if err != nil {
		return err
	}
	if read.partial {
		// Drop an incomplete trailing line; the valid prefix is retained and
		// the rebuild below re-appends any transaction the state committed
		// whose line was torn.
		if err := l.truncateAuditLocked(read.end); err != nil {
			return err
		}
	}
	if auditRecordsEqual(read.records, rebuilt) {
		return nil
	}
	if auditRecordsArePrefix(read.records, rebuilt) {
		prev := ""
		if len(read.records) > 0 {
			prev = read.records[len(read.records)-1].Hash
		}
		for _, rec := range rebuilt[len(read.records):] {
			if rec.PrevHash != prev {
				return fmt.Errorf("audit rebuild chain mismatch at record %d", len(read.records))
			}
			line, err := json.Marshal(rec)
			if err != nil {
				return fmt.Errorf("marshal audit record: %w", err)
			}
			f, err := os.OpenFile(l.auditPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
			if err != nil {
				return fmt.Errorf("open audit log: %w", err)
			}
			if _, err := f.Write(append(line, '\n')); err != nil {
				f.Close()
				return fmt.Errorf("append audit log: %w", err)
			}
			if err := f.Sync(); err != nil {
				f.Close()
				return fmt.Errorf("sync audit log: %w", err)
			}
			if err := f.Close(); err != nil {
				return fmt.Errorf("close audit log: %w", err)
			}
			prev = rec.Hash
		}
		return nil
	}
	// Extra or divergent records: the state wins, so rewrite the log from it.
	return writeAuditRecordsAtomic(l.auditPath, rebuilt)
}

// writeFileAtomic replaces path with data atomically: the bytes are written to
// a temp file in the same directory, fsynced, renamed over path, and the
// directory is fsynced so the rename is durable. A concurrent reader sees
// either the complete old file or the complete new file, never a partial or
// torn write. beforeRename, when non-nil, is a test seam invoked after the
// temp is fsynced and before the rename.
func writeFileAtomic(path string, data []byte, perm os.FileMode, beforeRename func(stage, tmpPath, finalPath string) error) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("ensure state dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp state file: %w", err)
	}
	tmpPath := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			tmp.Close()
			os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(perm); err != nil {
		return fmt.Errorf("chmod temp state file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("write temp state file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("fsync temp state file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp state file: %w", err)
	}
	if beforeRename != nil {
		if err := beforeRename("before-rename", tmpPath, path); err != nil {
			return fmt.Errorf("state pre-rename hook: %w", err)
		}
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("rename state into place: %w", err)
	}
	committed = true
	if err := syncDirectory(dir); err != nil {
		return fmt.Errorf("%w: %v", errStateRenameDone, err)
	}
	return nil
}

// syncDirectory fsyncs a directory so a rename is durable. Windows does not
// expose a portable directory fsync (opening a directory and syncing it fails
// with access denied), so the directory sync is skipped there; the rename is
// atomic and the volume journal orders the metadata on NTFS.
func syncDirectory(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	dirFile, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("open state dir: %w", err)
	}
	defer dirFile.Close()
	if err := dirFile.Sync(); err != nil {
		return fmt.Errorf("fsync state dir: %w", err)
	}
	return nil
}

func defaultAsset(symbol string) Asset {
	asset := normalizeAsset(Asset{Symbol: symbol, Decimals: 6})
	if asset.Symbol == "" {
		asset.Symbol = "MHC"
	}
	return asset
}

func normalizeAsset(asset Asset) Asset {
	asset.Symbol = strings.ToUpper(strings.TrimSpace(asset.Symbol))
	if asset.Decimals == 0 {
		asset.Decimals = 6
	}
	return asset
}

func amountToUnitsForAsset(amount float64, asset Asset) (int64, error) {
	asset = normalizeAsset(asset)
	if math.IsNaN(amount) || math.IsInf(amount, 0) {
		return 0, fmt.Errorf("amount must be finite")
	}
	if amount <= 0 {
		return 0, fmt.Errorf("amount must be > 0")
	}
	formatted := strconv.FormatFloat(amount, 'f', int(asset.Decimals), 64)
	parts := strings.SplitN(formatted, ".", 2)
	whole := parts[0]
	fraction := ""
	if len(parts) == 2 {
		fraction = parts[1]
	}
	if int(asset.Decimals) > 0 {
		fraction = fraction + strings.Repeat("0", int(asset.Decimals)-len(fraction))
	}
	combined := whole + fraction
	amountUnits, err := strconv.ParseInt(combined, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("amount exceeds supported range")
	}
	if amountUnits <= 0 {
		return 0, fmt.Errorf("amount must be > 0")
	}
	return amountUnits, nil
}

func unitsToAmountForAsset(amountUnits int64, asset Asset) float64 {
	asset = normalizeAsset(asset)
	return float64(amountUnits) / float64(unitScale(asset.Decimals))
}

func unitScale(decimals uint8) int64 {
	scale := int64(1)
	for range decimals {
		scale *= 10
	}
	return scale
}
