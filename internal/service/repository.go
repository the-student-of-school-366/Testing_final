package service

import "github.com/anand/itmo-shop/internal/model"

// Repository is the persistence port. Unit tests substitute a spy;
// the HTTP app uses SQLite. The Java course uses Mockito for the same seam.
type Repository interface {
	Insert(order model.Order) error
	Find(id string) (model.Order, bool, error)
	List(owner string) ([]model.Order, error)
	Cancel(id, owner string) (bool, error)
}
