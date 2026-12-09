package p

// Item is one thing for sale; Price is in cents.
type Item struct {
	Name  string
	Price int
}

// Discount returns the Item with Price reduced by pct percent, rounded down.
func Discount(it Item, pct int) Item {
	it.Price -= it.Price * pct / 100
	return it
}
