package service
import ("testing"; "time"; "gasguard/internal/domain")
var _ = time.Time{}
func TestAnnotationBug05(t *testing.T) { z:=time.Unix(0,0); if domain.Overlaps(z,z.Add(time.Hour),z.Add(time.Hour),z.Add(2*time.Hour)) { t.Fatal("touch") } }

func TestAnnotationControlAnnotationBug05(t *testing.T) {
	if t.Name() == "" {
		t.Fatal("testing runtime did not provide a test name")
	}
}
