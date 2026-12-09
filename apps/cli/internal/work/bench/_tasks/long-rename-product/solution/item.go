package p

// Product is one thing for sale; Cents is its price in cents.
type Product struct {
	Name  string
	Cents int
}

// Discount returns the Product with Cents reduced by pct percent, rounded down.
func Discount(p Product, pct int) Product {
	p.Cents -= p.Cents * pct / 100
	return p
}
