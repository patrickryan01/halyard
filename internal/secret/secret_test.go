package secret

import "testing"

func TestWhereAndSurvivesANewStore(t *testing.T) {
	dir := t.TempDir()
	s := &Store{Dir: dir, NoKeyring: true}
	if s.Where("a1") != "none" {
		t.Fatal("a secret that was never saved is reported as kept")
	}
	if err := s.Put("a1", []byte("tok")); err != nil {
		t.Fatal(err)
	}
	if s.Where("a1") != "file" {
		t.Fatalf("where: %s", s.Where("a1"))
	}
	// a later run of the program, like the one after an upgrade, opens the same folder and finds it
	s2 := &Store{Dir: dir, NoKeyring: true}
	b, err := s2.Get("a1")
	if err != nil || string(b) != "tok" {
		t.Fatalf("%q %v", b, err)
	}
}
