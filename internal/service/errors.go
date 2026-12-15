package service

// ValidationError is a rejected user input. HTTP layer maps it to 400 VALIDATION.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// Problem is an HTTP-level failure with a stable code.
type Problem struct {
	Status  int
	Code    string
	Message string
}

func (p *Problem) Error() string { return p.Message }

const (
	msgTitle        = "Название: от 1 до 80 символов после удаления пробелов по краям"
	msgQuantity     = "Количество: целое число от 1 до 5"
	msgQuantityNeed = "Количество обязательно"
	msgJSON         = "Ожидается JSON: title — строка, quantity — целое число"
	msgNotFound     = "Заказ не найден"
	msgForbidden    = "Нет доступа к заказу"
	msgCancelled    = "Заказ уже отменён"
)
