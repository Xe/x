package entrypoint

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMainGoodConfig(t *testing.T) {
	files, err := os.ReadDir("./testdata/good")
	if err != nil {
		t.Fatal(err)
	}

	for _, st := range files {
		t.Run(st.Name(), func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			cfg := loadConfig(t, filepath.Join("testdata", "good", st.Name()))

			done := make(chan error, 1)
			go func() {
				done <- Main(ctx, Options{
					ConfigFname: filepath.Join("testdata", "good", st.Name()),
				})
			}()

			wait := 5 * time.Millisecond

			for i := range make([]struct{}, 10) {
				if i != 0 {
					time.Sleep(wait)
					wait = wait * 2
				}

				t.Logf("try %d (wait=%s)", i+1, wait)

				resp, err := http.Get("http://localhost" + cfg.Bind.Metrics + "/readyz")
				if err != nil {
					continue
				}

				resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					continue
				}

				cancel()
				if err := <-done; err != nil {
					t.Fatalf("shutdown: %v", err)
				}
				return
			}

			cancel()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			t.Fatal("router initialization did not work")
		})
	}
}

func TestMainBadConfig(t *testing.T) {
	files, err := os.ReadDir("./testdata/bad")
	if err != nil {
		t.Fatal(err)
	}

	for _, st := range files {
		t.Run(st.Name(), func(t *testing.T) {
			if err := Main(t.Context(), Options{
				ConfigFname: filepath.Join("testdata", "bad", st.Name()),
			}); err == nil {
				t.Error("wanted an error but got none")
			} else {
				t.Log(err)
			}
		})
	}
}
