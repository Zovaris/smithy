package p

// Cart holds the Products a customer wants.
type Cart struct{ Items []Product }

// Add puts a Product in the cart.
func (c *Cart) Add(p Product) { c.Items = append(c.Items, p) }

// Total is the sum of every Product Cents.
func (c *Cart) Total() int {
	t := 0
	for _, p := range c.Items {
		t += p.Cents
	}
	return t
}
