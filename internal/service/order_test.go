package service

import (
	"errors"
	"testing"

	"github.com/anand/itmo-shop/internal/model"
)

func TestUT01_oneItemPrice(t *testing.T) {
	got, err := TotalRub(1)
	if err != nil {
		t.Fatalf("quantity 1: %v", err)
	}
	if got != 1000 {
		t.Fatalf("quantity 1 price = %d, want 1000", got)
	}
}

func TestUT02_discountBoundary(t *testing.T) {
	// One scenario, two sides of the discount boundary. Tag: unit, smoke.
	cases := []struct {
		quantity int
		want     int
	}{
		{quantity: 2, want: 2000},
		{quantity: 3, want: 2700},
	}
	for _, tc := range cases {
		got, err := TotalRub(tc.quantity)
		if err != nil {
			t.Fatalf("quantity %d: %v", tc.quantity, err)
		}
		if got != tc.want {
			t.Fatalf("quantity %d price = %d, want %d", tc.quantity, got, tc.want)
		}
	}
}

// spyRepo records every repository call. It stands in for Mockito.verifyNoInteractions.
type spyRepo struct {
	calls int
}

func (s *spyRepo) Insert(model.Order) error {
	s.calls++
	return nil
}
func (s *spyRepo) Find(string) (model.Order, bool, error) {
	s.calls++
	return model.Order{}, false, nil
}
func (s *spyRepo) List(string) ([]model.Order, error) {
	s.calls++
	return nil, nil
}
func (s *spyRepo) Cancel(string, string) (bool, error) {
	s.calls++
	return false, nil
}

func TestUT03_invalidQuantityDoesNotWrite(t *testing.T) {
	qty := 0
	spy := &spyRepo{}
	_, err := New(spy).Create("alice", "Книга", &qty)
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("error = %v, want ValidationError", err)
	}
	if validation.Error() != msgQuantity {
		t.Fatalf("message = %q", validation.Error())
	}
	if spy.calls != 0 {
		t.Fatalf("repository calls = %d, want 0", spy.calls)
	}
}

func TestExtra_quantityProperty(t *testing.T) {
	for q := 1; q <= 5; q++ {
		factor := 100
		if q >= 3 {
			factor = 90
		}
		want := q * 1000 * factor / 100
		got, err := TotalRub(q)
		if err != nil || got != want {
			t.Fatalf("q=%d got=%d err=%v want=%d", q, got, err, want)
		}
	}
	for _, q := range []int{-1, 0, 6, 7} {
		if _, err := TotalRub(q); err == nil {
			t.Fatalf("quantity %d was accepted", q)
		}
	}
}
