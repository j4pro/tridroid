package thumbs

import "testing"

func TestThumbs_LRUEvicts(t *testing.T) {
	c := NewCache(2)
	c.Put("a", []byte("A"))
	c.Put("b", []byte("B"))
	if _, ok := c.Get("a"); !ok { // a becomes most recent
		t.Fatal("a missing")
	}
	c.Put("c", []byte("C")) // evicts b
	if _, ok := c.Get("b"); ok {
		t.Fatal("b should be evicted")
	}
	if v, ok := c.Get("a"); !ok || string(v) != "A" {
		t.Fatal("a evicted")
	}
	if c.Len() != 2 {
		t.Fatalf("len %d", c.Len())
	}
}

func TestThumbs_NegativeEntries(t *testing.T) {
	c := NewCache(4)
	c.Put("none", nil)
	v, ok := c.Get("none")
	if !ok || v != nil {
		t.Fatal("negative entry should be cached as nil")
	}
}

func TestKey(t *testing.T) {
	if Key("d", 1, "/a b") == Key("d", 2, "/a b") {
		t.Fatal("storage must be part of key")
	}
}
