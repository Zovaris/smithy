package p

import "testing"

func TestCart(t *testing.T) {
	t.Parallel()
	var c Cart
	c.Add(Product{Name: "pen", Cents: 250})
	c.Add(Discount(Product{Name: "book", Cents: 1000}, 10))
	if got := c.Total(); got != 1150 {
		t.Fatalf("Total = %d", got)
	}
	best, ok := Cheapest(&c)
	if !ok || best.Name != "pen" {
		t.Fatalf("Cheapest = %+v %v", best, ok)
	}
	if got := Describe(best); got != "pen: 2.50" {
		t.Fatalf("Describe = %q", got)
	}
	if _, ok := Cheapest(&Cart{}); ok {
		t.Fatal("empty cart has a cheapest")
	}
}
