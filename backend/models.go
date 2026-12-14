package main

type Card struct {
	ID            int64   `json:"id"`
	Title         string  `json:"title"`
	Subtitle      string  `json:"subtitle"`
	Balance       float64 `json:"balance"`
	Design        string  `json:"design"`
	MaskedNumber  string  `json:"maskedNumber"`
	IsActive      bool    `json:"isActive"`
	PaymentSystem string  `json:"paymentSystem"`
}

type Child struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Age      int     `json:"age"`
	Initials string  `json:"initials"`
	AgeGroup string  `json:"ageGroup"`
	Balance  float64 `json:"balance"`
}

type Transfer struct {
	ID        int64   `json:"id"`
	CardID    int64   `json:"cardId"`
	ChildID   string  `json:"childId"`
	ChildName string  `json:"childName"`
	Amount    float64 `json:"amount"`
	CreatedAt string  `json:"createdAt"`
}

type TransferInput struct {
	CardID  int64   `json:"cardId"`
	ChildID string  `json:"childId"`
	Amount  float64 `json:"amount"`
}

type TransferResult struct {
	ParentBalance float64 `json:"parentBalance"`
	ChildBalance  float64 `json:"childBalance"`
	Message       string  `json:"message"`
	TransferID    int64   `json:"transferId"`
}

type MoneyRequest struct {
	ID      string  `json:"id"`
	ChildID string  `json:"childId"`
	Amount  float64 `json:"amount"`
	Reason  string  `json:"reason"`
	Status  string  `json:"status"`
}

type StateResponse struct {
	ParentBalance float64  `json:"parentBalance"`
	ChildBalance  float64  `json:"childBalance"`
	Cards         []Card   `json:"cards"`
	Children      []Child  `json:"children"`
	Tasks         []string `json:"tasks"`
}
