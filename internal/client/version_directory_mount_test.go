package client

import "testing"

func TestSupportsApplicationDirectoryMount(t *testing.T) {
	t.Parallel()
	allowed := []string{
		"4.4.0",
		"v4.4.0",
		"4.4",
		"4.7.13",
		"4.8.0-rc.1",
		"v4.8.0-rc.2",
		"4.7.13.20261229.1",
		"v4.7.13.20261229.1",
	}
	refused := []string{
		"",
		"   ",
		"4.3.0",
		"4.1.2",
		"v4.2.0-test",
		"4.4.0-rc.1",
		"v4.4-rc.1",
		"latest",
		"4.7.13.20261229.0",
	}
	if (&Client{CoolifyVersion: "4.4.0"}).SupportsApplicationDirectoryMount() != true {
		t.Fatal("sanity")
	}
	var nilClient *Client
	if nilClient.SupportsApplicationDirectoryMount() {
		t.Fatal("nil client was allowed")
	}
	for _, ver := range allowed {
		c := &Client{CoolifyVersion: ver}
		if !c.SupportsApplicationDirectoryMount() {
			t.Errorf("SupportsApplicationDirectoryMount(%q) = false, want true", ver)
		}
	}
	for _, ver := range refused {
		c := &Client{CoolifyVersion: ver}
		if c.SupportsApplicationDirectoryMount() {
			t.Errorf("SupportsApplicationDirectoryMount(%q) = true, want false", ver)
		}
	}
}
