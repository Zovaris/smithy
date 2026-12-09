package p

import "fmt"

// Describe prints an Item as "name: dollars.cents".
func Describe(it Item) string {
	return fmt.Sprintf("%s: %d.%02d", it.Name, it.Price/100, it.Price%100)
}

// Cheapest returns the Item with the lowest Price, and false for an empty cart.
func Cheapest(c *Cart) (Item, bool) {
	if len(c.Items) == 0 {
		return Item{}, false
	}
	best := c.Items[0]
	for _, it := range c.Items[1:] {
		if it.Price < best.Price {
			best = it
		}
	}
	return best, true
}
