package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const defaultChildID = "child-1"

var (
	errInvalid  = errors.New("проверьте введённые данные")
	errNotFound = errors.New("запись не найдена")
	errNoFunds  = errors.New("недостаточно средств на карте родителя")
	errInactive = errors.New("карта родителя заблокирована")
	errResolved = errors.New("запрос уже обработан")
)

type familyStore struct{ db *sql.DB }
type scanner interface{ Scan(...any) error }

func listRows[T any](rows *sql.Rows, read func(scanner) (T, error)) ([]T, error) {
	defer rows.Close()
	items := make([]T, 0)
	for rows.Next() {
		item, err := read(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

const cardColumns = "id, title, subtitle, balance_cents, design, masked_number, is_active, payment_system"

func scanCard(row scanner) (Card, error) {
	var c Card
	var cents int64
	err := row.Scan(&c.ID, &c.Title, &c.Subtitle, &cents, &c.Design, &c.MaskedNumber, &c.IsActive, &c.PaymentSystem)
	c.Balance = byn(cents)
	return c, err
}

func scanChild(row scanner) (Child, error) {
	var c Child
	var cents int64
	err := row.Scan(&c.ID, &c.Name, &c.Age, &c.Initials, &c.AgeGroup, &cents)
	c.Balance = byn(cents)
	return c, err
}

func byn(cents int64) float64 { return float64(cents) / 100 }

func toCents(amount float64) (int64, error) {
	if !(amount > 0 && amount <= 1_000_000_000) {
		return 0, errInvalid
	}
	cents := int64(math.Round(amount * 100))
	if byn(cents) != amount {
		return 0, errInvalid
	}
	return cents, nil
}

func (s familyStore) state(ctx context.Context) (StateResponse, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return StateResponse{}, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, "SELECT "+cardColumns+" FROM cards ORDER BY id")
	if err != nil {
		return StateResponse{}, err
	}
	cards, err := listRows(rows, scanCard)
	if err != nil {
		return StateResponse{}, err
	}
	rows, err = tx.QueryContext(ctx, "SELECT id, name, age, initials, age_group, balance_cents FROM children WHERE archived = 0 ORDER BY rowid")
	if err != nil {
		return StateResponse{}, err
	}
	children, err := listRows(rows, scanChild)
	if err != nil {
		return StateResponse{}, err
	}
	result := StateResponse{Cards: cards, Children: children, Tasks: []string{}}
	for _, card := range cards {
		result.ParentBalance += card.Balance
	}
	if len(children) > 0 {
		result.ChildBalance = children[0].Balance
	}
	return result, tx.Commit()
}

func randomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (s familyStore) addChild(ctx context.Context, profile Child) (Child, error) {
	profile.Name = strings.Join(strings.Fields(profile.Name), " ")
	if profile.Name == "" || utf8.RuneCountInString(profile.Name) > 100 || profile.Age < 7 || profile.Age > 17 {
		return Child{}, errInvalid
	}
	initials := make([]rune, 0, 2)
	for _, word := range strings.Fields(profile.Name) {
		r, _ := utf8.DecodeRuneInString(word)
		initials = append(initials, unicode.ToUpper(r))
		if len(initials) == 2 {
			break
		}
	}
	if supplied := strings.TrimSpace(profile.Initials); supplied != "" && utf8.RuneCountInString(supplied) <= 2 {
		profile.Initials = supplied
	} else {
		profile.Initials = string(initials)
	}
	profile.AgeGroup = "7-13"
	if profile.Age >= 14 {
		profile.AgeGroup = "14-17"
	}
	id, err := randomHex(12)
	if err != nil {
		return Child{}, err
	}
	profile.ID, profile.Balance = "child-"+id, 0
	_, err = s.db.ExecContext(ctx, "INSERT INTO children (id, name, age, initials, age_group) VALUES (?, ?, ?, ?, ?)",
		profile.ID, profile.Name, profile.Age, profile.Initials, profile.AgeGroup)
	return profile, err
}

func (s familyStore) archiveChild(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, "UPDATE children SET archived = 1 WHERE id = ?", id)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return errNotFound
	}
	return err
}

func (s familyStore) addCard(ctx context.Context, design string) (Card, error) {
	switch design {
	case "":
		design = "default"
	case "default", "emerald", "sunset", "sky", "glass", "silver":
	default:
		return Card{}, errInvalid
	}
	const insert = "INSERT INTO cards (id, title, subtitle, design, masked_number) " +
		"SELECT COALESCE(MAX(id), 0)+1, 'Карта ' || (COALESCE(MAX(id), 0)+1), 'Учебная карта', ?, '**** **** **** 1111' FROM cards RETURNING " + cardColumns
	return scanCard(s.db.QueryRowContext(ctx, insert, design))
}

func withDefaultChild(id string) string {
	if id == "" {
		return defaultChildID
	}
	return id
}

func (s familyStore) transfer(ctx context.Context, input TransferInput) (TransferResult, error) {
	cents, err := toCents(input.Amount)
	if err != nil || input.CardID < 0 {
		return TransferResult{}, errInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return TransferResult{}, err
	}
	defer tx.Rollback()
	result, err := moveFunds(ctx, tx, input.CardID, withDefaultChild(input.ChildID), cents)
	if err != nil {
		return TransferResult{}, err
	}
	return result, tx.Commit()
}

func moveFunds(ctx context.Context, tx *sql.Tx, cardID int64, childID string, cents int64) (TransferResult, error) {
	if cardID == 0 {
		cardID = 1
	}
	var parent, child int64
	var active bool
	err := tx.QueryRowContext(ctx, "SELECT balance_cents, is_active FROM cards WHERE id = ?", cardID).Scan(&parent, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return TransferResult{}, errNotFound
	}
	if err != nil {
		return TransferResult{}, err
	}
	if !active {
		return TransferResult{}, errInactive
	}
	if parent < cents {
		return TransferResult{}, errNoFunds
	}
	err = tx.QueryRowContext(ctx, "SELECT balance_cents FROM children WHERE id = ? AND archived = 0", childID).Scan(&child)
	if errors.Is(err, sql.ErrNoRows) {
		return TransferResult{}, errNotFound
	}
	if err != nil {
		return TransferResult{}, err
	}
	parent -= cents
	child += cents
	if _, err := tx.ExecContext(ctx, "UPDATE cards SET balance_cents = ? WHERE id = ?", parent, cardID); err != nil {
		return TransferResult{}, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE children SET balance_cents = ? WHERE id = ?", child, childID); err != nil {
		return TransferResult{}, err
	}
	var id int64
	err = tx.QueryRowContext(ctx, "INSERT INTO transfers (card_id, child_id, amount_cents) VALUES (?, ?, ?) RETURNING id",
		cardID, childID, cents).Scan(&id)
	return TransferResult{ParentBalance: byn(parent), ChildBalance: byn(child), Message: "Перевод выполнен успешно", TransferID: id}, err
}

func (s familyStore) history(ctx context.Context, childID string) ([]Transfer, error) {
	const query = "SELECT t.id, t.card_id, t.child_id, c.name, t.amount_cents, t.created_at " +
		"FROM transfers t JOIN children c ON c.id = t.child_id WHERE ? = '' OR t.child_id = ? ORDER BY t.id DESC LIMIT 100"
	rows, err := s.db.QueryContext(ctx, query, childID, childID)
	if err != nil {
		return nil, err
	}
	return listRows(rows, func(row scanner) (Transfer, error) {
		var entry Transfer
		var cents int64
		err := row.Scan(&entry.ID, &entry.CardID, &entry.ChildID, &entry.ChildName, &cents, &entry.CreatedAt)
		entry.Amount = byn(cents)
		return entry, err
	})
}

func (s familyStore) createRequest(ctx context.Context, req MoneyRequest) (MoneyRequest, error) {
	cents, err := toCents(req.Amount)
	req.Reason = strings.TrimSpace(req.Reason)
	if err != nil || utf8.RuneCountInString(req.Reason) > 500 {
		return MoneyRequest{}, errInvalid
	}
	req.ChildID, req.Status = withDefaultChild(req.ChildID), "pending"
	var id int64
	const insert = "INSERT INTO money_requests (child_id, amount_cents, reason) SELECT id, ?, ? FROM children WHERE id = ? AND archived = 0 RETURNING id"
	err = s.db.QueryRowContext(ctx, insert, cents, req.Reason, req.ChildID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return MoneyRequest{}, errNotFound
	}
	req.ID = strconv.FormatInt(id, 10)
	return req, err
}

func (s familyStore) approveRequest(ctx context.Context, id string, cardID int64) (MoneyRequest, error) {
	if cardID < 0 {
		return MoneyRequest{}, errInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return MoneyRequest{}, err
	}
	defer tx.Rollback()

	const selectRequest = "SELECT id, child_id, amount_cents, reason, status FROM money_requests "
	var req MoneyRequest
	var cents, rowID int64
	var row *sql.Row
	if id == "" {
		row = tx.QueryRowContext(ctx, selectRequest+"WHERE status = 'pending' ORDER BY id DESC LIMIT 1")
	} else {
		rowID, err = strconv.ParseInt(id, 10, 64)
		if err != nil || rowID <= 0 {
			return MoneyRequest{}, errInvalid
		}
		row = tx.QueryRowContext(ctx, selectRequest+"WHERE id = ?", rowID)
	}
	err = row.Scan(&rowID, &req.ChildID, &cents, &req.Reason, &req.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return MoneyRequest{}, errNotFound
	}
	if err != nil {
		return MoneyRequest{}, err
	}
	if req.Status != "pending" {
		return MoneyRequest{}, errResolved
	}
	if _, err := moveFunds(ctx, tx, cardID, req.ChildID, cents); err != nil {
		return MoneyRequest{}, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE money_requests SET status = 'approved' WHERE id = ?", rowID); err != nil {
		return MoneyRequest{}, err
	}
	req.ID, req.Amount, req.Status = strconv.FormatInt(rowID, 10), byn(cents), "approved"
	return req, tx.Commit()
}
