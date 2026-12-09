package p

import "fmt"

// Describe prints a Product as "name: dollars.cents".
func Describe(p Product) string {
	return fmt.Sprintf("%s: %d.%02d", p.Name, p.Cents/100, p.Cents%100)
}

// Cheapest returns the Product with the lowest Cents, and false for an empty cart.
func Cheapest(c *Cart) (Product, bool) {
	if len(c.Items) == 0 {
		return Product{}, false
	}
	best := c.Items[0]
	for _, p := range c.Items[1:] {
		if p.Cents < best.Cents {
			best = p
		}
	}
	return best, true
}
