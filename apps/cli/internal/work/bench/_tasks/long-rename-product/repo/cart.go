package p

// Cart holds the Items a customer wants.
type Cart struct{ Items []Item }

// Add puts an Item in the cart.
func (c *Cart) Add(it Item) { c.Items = append(c.Items, it) }

// Total is the sum of every Item Price.
func (c *Cart) Total() int {
	t := 0
	for _, it := range c.Items {
		t += it.Price
	}
	return t
}
