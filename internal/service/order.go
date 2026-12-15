package service

import (
	"crypto/rand"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/anand/itmo-shop/internal/model"
)

// Service applies order rules: title, quantity 1..5 and the 10% discount from 3 items.
type Service struct {
	repo Repository
}

func New(repo Repository) *Service {
	return &Service{repo: repo}
}

// TotalRub is the order price in whole rubles. Quantity outside 1..5 is rejected.
// From 3 items the whole order is discounted by 10%. Division is integer, as in the contract.
func TotalRub(quantity int) (int, error) {
	if quantity < 1 || quantity > 5 {
		return 0, &ValidationError{Message: msgQuantity}
	}
	factor := 100
	if quantity >= 3 {
		factor = 90
	}
	return quantity * 1000 * factor / 100, nil
}

// Create stores a NEW order for owner. Quantity nil is rejected before any write.
func (s *Service) Create(owner, title string, quantity *int) (model.Order, error) {
	normalized := strings.TrimSpace(title)
	if normalized == "" || utf8.RuneCountInString(normalized) > 80 {
		return model.Order{}, &ValidationError{Message: msgTitle}
	}
	if quantity == nil {
		return model.Order{}, &ValidationError{Message: msgQuantityNeed}
	}
	total, err := TotalRub(*quantity)
	if err != nil {
		return model.Order{}, err
	}
	id, err := newID()
	if err != nil {
		return model.Order{}, err
	}
	order := model.Order{
		ID:       id,
		Owner:    owner,
		Title:    normalized,
		Quantity: *quantity,
		TotalRub: total,
		Status:   "NEW",
	}
	if err := s.repo.Insert(order); err != nil {
		return model.Order{}, err
	}
	return order, nil
}

// Read returns the order when owner matches. A foreign id is 403 and does not include the row.
func (s *Service) Read(owner, id string) (model.Order, error) {
	order, ok, err := s.repo.Find(id)
	if err != nil {
		return model.Order{}, err
	}
	if !ok {
		return model.Order{}, &Problem{Status: 404, Code: "NOT_FOUND", Message: msgNotFound}
	}
	if order.Owner != owner {
		return model.Order{}, &Problem{Status: 403, Code: "FORBIDDEN", Message: msgForbidden}
	}
	return order, nil
}

// Cancel moves the caller's NEW order to CANCELLED. A second cancel is 409.
func (s *Service) Cancel(owner, id string) (model.Order, error) {
	if _, err := s.Read(owner, id); err != nil {
		return model.Order{}, err
	}
	updated, err := s.repo.Cancel(id, owner)
	if err != nil {
		return model.Order{}, err
	}
	if !updated {
		return model.Order{}, &Problem{Status: 409, Code: "ALREADY_CANCELLED", Message: msgCancelled}
	}
	return s.Read(owner, id)
}

func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("order id: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}
