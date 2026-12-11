package projectfork

import "testing"

func TestFerryTallyNeedsAReason(t *testing.T) {
	if err := (Tally{Source: 3, Written: 3}).Balanced(); err != nil {
		t.Fatal(err)
	}
	if err := (Tally{Source: 3, Written: 2, Skipped: 1}).Balanced(); err == nil {
		t.Fatal("a skip without a reason was accepted")
	}
	if err := (Tally{Source: 3, Written: 2, Skipped: 1, Reasons: []string{"same fingerprint"}}).Balanced(); err != nil {
		t.Fatal(err)
	}
	if err := (Tally{Source: 3, Written: 1, Failed: 1}).Balanced(); err == nil {
		t.Fatal("a count that does not add up was accepted")
	}
}

func TestFerryStampOnce(t *testing.T) {
	once := Stamp("hello")
	if !Marked(once) || Marked("hello") {
		t.Fatalf("%q", once)
	}
	if twice := Stamp(once); twice != once {
		t.Fatal("stamped twice")
	}
}

func TestProjectFerrySaysWhy(t *testing.T) {
	ok := ProjectFerry("claude", true)
	if !ok.Project || ok.Why != "" {
		t.Fatal(ok)
	}
	no := ProjectFerry("unknown", false)
	if no.Project || no.Why == "" {
		t.Fatal(no)
	}
}
